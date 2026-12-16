# url-shortener

A URL-shortening microservice written in Go, backed by PostgreSQL and deployed to Fly.io.

## API

| Method | Path | Description |
|---|---|---|
| `POST` | `/api/v1/shorten` | Body `{"target_url":"https://..."}` → `{"code","short_url","target_url"}` |
| `GET` | `/{code}` | 302 redirect to the target, or 404 |
| `GET` | `/healthz` | Liveness |
| `GET` | `/readyz` | Readiness (checks the database) |
| `GET` | `/swagger/index.html` | OpenAPI UI |

Notes:
- Target URLs must be `http`/`https` with a host, no embedded credentials, and at most 2048 characters.
- Shortening the same URL twice returns the same code.
- Errors come back as `{"error": "..."}` with status 400, 404, 413 or 500.

```sh
curl -s -XPOST localhost:8080/api/v1/shorten \
  -H 'Content-Type: application/json' \
  -d '{"target_url":"https://go.dev/doc/"}'
# {"code":"aB3dE9x","short_url":"http://localhost:8080/aB3dE9x","target_url":"https://go.dev/doc/"}

curl -i localhost:8080/aB3dE9x   # HTTP/1.1 302 Found, Location: https://go.dev/doc/
```

## Run locally

Requirements: Go 1.26+ and Docker.

```sh
cp .env.example .env
docker compose up --build        # Postgres + app on http://localhost:8080
```

Or run only the database in Docker and the app with Go:

```sh
docker compose up -d db
set -a; . ./.env; set +a         # load env vars (bash)
go run ./cmd/server
```

Migrations are embedded and run on startup. Run them by hand with `go run ./cmd/server migrate`.

## Configuration

| Variable | Required | Default | Purpose |
|---|---|---|---|
| `DATABASE_URL` | yes | – | Postgres connection string |
| `BASE_URL` | no | `http://localhost:$PORT` | Public origin used in `short_url` |
| `PORT` | no | `8080` | Listen port |
| `LOG_LEVEL` | no | `info` | `debug`, `info`, `warn`, `error` |
| `REDIRECT_STATUS` | no | `302` | `302` or `301` |
| `MIGRATE_ON_START` | no | `true` | Run migrations at startup |

## Tests and lint

```sh
make test     # go test -race -cover ./...
make lint     # golangci-lint
```

Postgres integration tests run only when `TEST_DATABASE_URL` points at a throwaway database (they truncate the `urls` table):

```sh
docker run -d --rm -p 55432:5432 -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=test postgres:16-alpine
TEST_DATABASE_URL=postgres://postgres:postgres@localhost:55432/test?sslmode=disable make test
```

After changing handler annotations, regenerate the Swagger docs with `make docs`.

## Deploy (Fly.io)

CI (`.github/workflows/ci.yml`) runs lint, tests against Postgres and a Docker build on every PR. Pushes to `main` also deploy to Fly.io.

One-time setup:

```sh
fly auth login
fly apps create url-shortener-dgt               # or your own name; update fly.toml `app` and BASE_URL
fly mpg create                                  # Fly Managed Postgres (or use Neon etc.)
fly secrets set DATABASE_URL='postgres://...'   # connection string from the step above
fly tokens create deploy                        # add as the FLY_API_TOKEN GitHub repo secret
```

After that, every merge to `main` deploys automatically:
- The `release_command` runs migrations before the new version takes traffic.
- The app is served at `https://<app>.fly.dev`.
- If `FLY_API_TOKEN` isn't set, the deploy job is skipped with a warning.

## Project layout

See [AGENTS.md](AGENTS.md).
