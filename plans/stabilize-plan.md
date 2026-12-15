# Plan: Put url-shortener in working condition (Postgres + Fly.io)

## Context
`davidgturner/url-shortener` is a single-file Go service (`main.go`). It uses MongoDB with a hardcoded `localhost` URI, has no tests and no indexes, and its Swagger wiring is broken. Its `.github/workflows/deploy.yml` cannot run (see bugs). Open issues: **#2** "Stabilize, Test, and Deploy" covers most of this work. **#1** "gRPC – protocol buffers" is out of scope here.

Decisions made: **Postgres** replaces Mongo. **Fly.io** is the host, with the default URL `https://<app>.fly.dev` because there is no custom domain yet. `BASE_URL` stays configurable for a domain later.

## 1. AGENTS.md (+ thin CLAUDE.md)
Create `AGENTS.md` at the repo root. It should cover:
- Purpose and architecture
- Directory layout
- Commands: `make run`, `make test`, `make lint`, `make migrate`, `docker compose up`
- Environment variables: `DATABASE_URL`, `PORT`, `BASE_URL`, `LOG_LEVEL`
- Conventions: stdlib `net/http` routing, `slog`, errors wrapped with `%w`, no `math/rand` for codes
- Testing rules: unit tests use the in-memory store; integration tests need `DATABASE_URL`
- How migrations work
- Deploy flow
- Do / don't rules: don't edit generated `docs/`, regenerate it with `swag init`

`CLAUDE.md` contains a single line: `@AGENTS.md`.

## 2. GitHub issues
Keep #2 as the umbrella issue and add a task-list comment that links the new issues. Leave #1 open, labeled `enhancement` / `later`. Create these issues with `gh issue create`, labeled and referencing #2:
1. Add AGENTS.md and contributor docs
2. Migrate datastore from MongoDB to Postgres, with migrations and indexes
3. Restructure into packages and fix core bugs (validation, code generation, errors, config)
4. Fix Swagger/OpenAPI generation and serving
5. Unit and integration test suite (single `make test`)
6. Linting (golangci-lint) and CI workflow
7. Containerize and deploy to Fly.io via GitHub Actions
8. Rewrite README (local setup, env vars, tests, deploy)

Each PR closes its own issue. The final PR closes #2.

## 3–4. Datastore: Postgres schema and indexes
Use the `pgx/v5` driver (`pgxpool`). Embed migrations in the binary with `pressly/goose/v3` and `embed`, and run them on startup. A `migrate` subcommand is also available.

`migrations/0001_create_urls.sql`:
```sql
CREATE TABLE urls (
  code        varchar(16) PRIMARY KEY,          -- redirect lookup: PK btree, single-row index scan
  target_url  text        NOT NULL CHECK (length(target_url) <= 2048),
  url_hash    bytea       NOT NULL,             -- sha256(normalized target_url)
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX urls_url_hash_key ON urls (url_hash);  -- dedupe: same long URL → same code
```
Index rationale:
- The hot path is `GET /{code}`, which is a primary-key lookup.
- Dedupe uses a unique index on a fixed 32-byte hash. A raw `text` column would not work: long URLs can exceed the btree row limit, and the hash keeps the index small.
- No other indexes, because no query needs them. A `created_at` index can come later if expiry or analytics arrive.

Insert logic (atomic, no race):
`INSERT ... ON CONFLICT (url_hash) DO UPDATE SET url_hash = EXCLUDED.url_hash RETURNING code`
- If the URL already exists, this returns the existing code.
- If the generated code hits a PK conflict, retry up to N times.

## 5. Bugs and gaps to fix (found in `main.go`, `go.mod`, workflow)
- **go.mod**: every dependency is marked `// indirect`. It pulls junk (the `http-swagger/example/go-chi` example, swagger v1 and v2 together). Go is 1.20. Fix: `go mod tidy` and bump to Go 1.24+.
- **Config**: Mongo URI, port and `http://localhost:8080/` in `short_url` are all hardcoded. Move them to env vars with validation.
- **No URL validation**: an empty or garbage `target_url` gets stored, so the service becomes an open redirect to anything. Fix:
  - require `http`/`https`, a host, and ≤2048 chars
  - reject URLs whose host is our own `BASE_URL` host (no loops)
  - use a typed request struct with `DisallowUnknownFields` and `http.MaxBytesReader`
- **Code generation**: `math/rand` is reseeded on every call and collisions are never handled (a duplicate key returns 500). Switch to `crypto/rand` base62 with 7 chars and a collision retry.
- **Error handling**:
  - Every DB error on redirect currently becomes a 404, which hides outages. Return 404 only for not-found and 500 otherwise.
  - Return JSON error bodies that don't leak `err.Error()`.
- **Redirect status**: 303 is used. Change it to 302 (or 301, configurable).
- **Server lifecycle**:
  - The `ListenAndServe` error is ignored.
  - There are no read, write or idle timeouts.
  - There is no graceful shutdown and the DB connection is never closed.
  - Every DB call uses `context.Background()` with no timeout.
- **Swagger**:
  - The handler points at `/api/shorten` instead of `doc.json`.
  - The `docs` import is commented out.
  - The generated `docs/` has empty `paths`.
  - `swagger.yml` is hand-written and its `basePath` is wrong.
  - Fix: add swag annotations, regenerate `docs/`, serve `/swagger/`, and delete `swagger.yml`.
- **Route conflict risk**: `/{id}` sits next to `/swagger/` and `/api/...`. Use Go 1.22 `ServeMux` patterns (`POST /api/v1/shorten`, `GET /{code}`, `GET /healthz`) and drop `gorilla/mux`. Reserve codes such as `api`, `swagger` and `healthz`.
- **Missing pieces**: no `/healthz` (liveness) or `/readyz` (DB ping), no request logging middleware, no tests.
- **README**: truncated and contradictory (Mongo install steps, an empty Linode section).
- **.gitignore**: missing the `url-shortener` binary, `.env`, and `coverage.out`.
- **deploy.yml is broken**:
  - It runs Go 1.17, but go.mod needs 1.20.
  - It uses `actions/*@v2`.
  - `linode/setup-linode@v1` does not exist.
  - One step has both `uses` and `run`.
  - `go get` in CI is useless.
  - Fix: replace the whole workflow.

### Target layout
```
cmd/server/main.go           // wiring, config, graceful shutdown
internal/config/             // env parsing
internal/shortener/          // Validate(url), NewCode(), Service (uses Store interface)
internal/store/              // Store interface; postgres.go; memory.go (tests)
internal/httpapi/            // handlers, middleware, swag annotations
migrations/                  // embedded goose SQL
docs/                        // swag-generated
Dockerfile, fly.toml, docker-compose.yml, Makefile, .golangci.yml
```

## 6. Lint, build, test, CI/CD
- **Tests**:
  - Table-driven unit tests: validation, code alphabet and length, collision retry, and dedupe in the service against the memory store.
  - `httptest` handler tests: 200, 400, 404, 302, 413 and 500 paths.
  - Postgres integration tests run only when `DATABASE_URL` is set, using the CI service container.
  - Single command: `make test` (`go test -race -cover ./...`).
- **Lint**: `.golangci.yml` (v2) with `govet`, `staticcheck`, `errcheck`, `gosec`, `revive`, `gofumpt`/`goimports`.
- **`.github/workflows/ci.yml`** (PR + push):
  - Steps: `setup-go@v5` (go-version-file), golangci-lint-action, `make test` with a `postgres:16` service, `go build`, `docker build`.
  - It also checks that `swag init` output is unchanged (git diff).
- **`.github/workflows/deploy.yml`** (push to `main`, `needs: ci` via `workflow_run`, or a single workflow with a deploy job that depends on test):
  - `superfly/flyctl-actions/setup-flyctl` + `flyctl deploy --remote-only`
  - Secret: `FLY_API_TOKEN`
  - Concurrency group to avoid overlapping deploys
- **Dockerfile**: multi-stage build (`golang:1.24` → `gcr.io/distroless/static`), `CGO_ENABLED=0`, non-root.
- **fly.toml**:
  - `internal_port=8080`, `force_https`, HTTP check on `/healthz`
  - `min_machines_running=1` (avoids cold-start redirects)
  - `[env] BASE_URL="https://<app>.fly.dev"`
- **Database on Fly**: Fly Managed Postgres (`fly mpg create` / attach), or Neon free tier. `DATABASE_URL` is set via `fly secrets set`. Migrations run on startup; `release_command = "/server migrate"` is an option.
- **Local dev**: `docker-compose.yml` (app + postgres:16) and `.env.example`.
- **Extras**: `dependabot.yml` for gomod and actions.

## Execution order (one PR per issue)
1. AGENTS.md + issues
2. go.mod tidy + package restructure + bug fixes with memory store + unit tests
3. Postgres store + migrations + integration tests
4. Swagger
5. Lint + CI
6. Docker + Fly deploy
7. README

## Verification
- `make lint && make test` pass locally. CI is green on the PR.
- `docker compose up` brings up the service, then:
  - `curl -XPOST localhost:8080/api/v1/shorten -d '{"target_url":"https://go.dev"}'` returns `short_url`
  - `curl -i localhost:8080/<code>` returns 302 with `Location: https://go.dev`
  - Posting the same URL again returns the same code
  - Bad input returns 400, an unknown code returns 404
  - `/swagger/index.html` renders the real endpoints
- `psql`: `\d urls` shows the PK and `urls_url_hash_key`. `EXPLAIN SELECT ... WHERE code=$1` shows an Index Scan.
- After merging to `main`, the deploy workflow succeeds. Repeat the same curl checks against `https://<app>.fly.dev`, and `fly status` / `/readyz` are healthy.

## Needed from user at execution time
- A Fly account and app name
- A `FLY_API_TOKEN` repo secret
- A choice of Fly Managed Postgres or Neon
