-- Short URL mappings.
-- Redirect lookups (GET /{code}) use the primary key index.
-- Dedupe uses a unique index on sha256(normalized target_url): a fixed 32-byte
-- key keeps the index small and avoids btree row-size limits on long URLs.
CREATE TABLE urls (
    code        varchar(16) PRIMARY KEY,
    target_url  text        NOT NULL CHECK (length(target_url) <= 2048),
    url_hash    bytea       NOT NULL CHECK (length(url_hash) = 32),
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX urls_url_hash_key ON urls (url_hash);
