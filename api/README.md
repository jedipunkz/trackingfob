# trackingfob api

Go module with two binaries that share one PostgreSQL database
(see `docs/design.md` section 4 and `docs/api.md`):

| Binary | Role |
|---|---|
| `trackingfob-server` | HTTP API under `/api/v1`. Applies database migrations at startup. |
| `trackingfob-fetcher` | Feed fetch worker, daily retention batch (03:00 JST) and recommendation discovery (04:00 JST + per-user offset, and queued manual runs). Also applies migrations at startup. |

Both binaries are in the same container image (`Dockerfile`). The image
entrypoint is `trackingfob-server`; run the fetcher by overriding the
entrypoint with `/usr/local/bin/trackingfob-fetcher`.

## Subcommands

### trackingfob-server

| Command | Description |
|---|---|
| *(none)* / `serve` | Serve the API on `LISTEN_ADDR`. |
| `admin create --email <email>` | Create an administrator. The password is read from stdin (no echo on a terminal; one line otherwise) and must be 12–128 characters. Works on an empty database (migrations are applied first). Example: `docker compose exec api trackingfob-server admin create --email you@example.com` |
| `openapi` | Print the OpenAPI 3.1 document to stdout. Needs no configuration. |
| `version` | Print the version. |

### trackingfob-fetcher

| Command | Description |
|---|---|
| *(none)* / `run` | Run the worker until SIGINT/SIGTERM. |
| `retention` | Run the retention batch once and exit. |
| `version` | Print the version. |

Both binaries shut down gracefully on SIGINT/SIGTERM (the server drains
requests for up to 10 s; the fetcher lets in-flight fetches and discovery runs
finish for up to 2 minutes). Logs are JSON (`log/slog`) on stdout. Passwords,
tokens, invite codes and query strings are never logged.

## Environment variables

Secrets are never passed in environment variables: `*_FILE` variables point
to files (Docker secrets).

### Shared by both binaries

| Name | Default | Meaning |
|---|---|---|
| `DB_PASSWORD_FILE` | *(required)* | File containing the PostgreSQL password (e.g. `/run/secrets/db_password`). |
| `DB_HOST` | `postgres` | PostgreSQL host. |
| `DB_PORT` | `5432` | PostgreSQL port. |
| `DB_USER` | `trackingfob` | PostgreSQL user. |
| `DB_NAME` | `trackingfob` | Database name. |
| `DB_SSLMODE` | `disable` | libpq `sslmode`. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `RETENTION_DAYS` | `180` | Entries older than this are deleted daily and not ingested (starred entries are kept). |
| `RETENTION_MAX_PER_FEED` | `2000` | Newest entries kept per feed (starred entries are kept). |
| `ALLOW_PRIVATE_NETWORKS` | `false` | **Local testing only.** Disables the SSRF protection of the outbound HTTP client so that feeds on loopback/private addresses can be fetched. Never enable in production. |

### trackingfob-server

| Name | Default | Meaning |
|---|---|---|
| `JWT_SIGNING_KEY_FILE` | *(required for serve)* | Ed25519 private key (PKCS#8 PEM) that signs access tokens. Create with `openssl genpkey -algorithm ed25519 -out secrets/jwt_signing_key.pem`. |
| `JWT_VERIFY_KEY_FILES` | *(empty)* | Comma-separated extra Ed25519 keys (public or private PEM) accepted for verification only. During key rotation keep the old key here for 15 minutes. |
| `LISTEN_ADDR` | `:8080` | Listen address. |
| `TRUSTED_PROXY_CIDRS` | *(empty: trust nobody)* | Comma-separated CIDRs or addresses of reverse proxies (caddy). The rightmost `X-Forwarded-For` entry is used as the client IP only when the TCP peer is inside one of these ranges; otherwise the header is ignored. |
| `CORS_ALLOWED_ORIGINS` | *(empty: no CORS)* | Comma-separated origins allowed by CORS, e.g. `chrome-extension://<extension id>`. |

### trackingfob-fetcher

| Name | Default | Meaning |
|---|---|---|
| `FETCH_CONCURRENCY` | `32` | Concurrent feed fetches in total. |
| `FETCH_PER_HOST_CONCURRENCY` | `2` | Concurrent fetches per host. |
| `FETCH_POLL_INTERVAL` | `15s` | How often due feeds are polled (Go duration, at least `1s`). |
| `DISCOVERY_HN_DAILY_LIMIT` | `50` | Hacker News Search API calls per JST day, all users together. |
| `DISCOVERY_MASTODON_DAILY_LIMIT` | `25` | Mastodon tag RSS calls per JST day per instance, all users together. |
| `DISCOVERY_HATENA_DAILY_LIMIT` | `25` | Hatena Bookmark search RSS calls per JST day, all users together. |
| `DISCOVERY_EXCLUDED_DOMAINS` | *(built-in list)* | Comma-separated domains never recommended (`name.*` matches any suffix, e.g. `amazon.*`). Replaces the built-in list in `internal/discovery/sitekey.go`. |
| `DISCOVERY_PLATFORM_HOSTS` | *(built-in list)* | Comma-separated multi-author hosts whose site key includes the first path segment (`note.com/<user>`). Replaces the built-in list (`note.com`, `zenn.dev`, `qiita.com`, `medium.com`, ...). |

## Behaviour notes

- Outbound requests (feeds, autodiscovery, recommendations) go through
  `internal/safehttp`: connect-time IP checks (private, loopback, link-local,
  CGNAT, metadata, multicast, unspecified; IPv4 and IPv6), at most 5 redirects,
  10 MiB body limit, 10 s connect / 30 s total timeouts, no proxy, User-Agent
  `trackingfob/<version> (+https://github.com/jedipunkz/trackingfob)`.
- `GET /sync` returns `server_time` 30 seconds in the past so that rows
  committed by in-flight transactions are not missed; clients may receive a
  few entries/states twice and must upsert them.
- The fetcher enqueues each user's scheduled discovery run once per JST day
  after 04:00 + offset; if it starts later in the day it catches up
  immediately. `POST /recommendations/refresh` returns 429 when any run for
  the user was requested in the last hour or is still pending.

## Development

Code generation:

```sh
go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
sqlc generate                      # db/queries/*.sql -> internal/db (committed)
go run ./cmd/server openapi > ../openapi/openapi.json
```

Migrations live in `db/migrations` (goose, embedded in both binaries).

## Tests

```sh
gofmt -l .
go vet ./...
golangci-lint run ./...            # config: .golangci.yml
go test -race ./...                # unit tests; integration tests are skipped
```

Integration tests need PostgreSQL 19 and `TEST_DATABASE_URL`. Each test
creates and drops its own database:

```sh
docker run -d --rm --name tf-pg -p 127.0.0.1:55432:5432 -e POSTGRES_PASSWORD=test postgres:19
TEST_DATABASE_URL='postgres://postgres:test@127.0.0.1:55432/postgres?sslmode=disable' go test -race ./...
docker stop tf-pg
```

`cmd/server` has a test that fails when `../openapi/openapi.json` is stale.

### Running locally against a test feed

```sh
openssl genpkey -algorithm ed25519 -out /tmp/jwt.pem
printf 'test\n' > /tmp/db_password
export DB_HOST=127.0.0.1 DB_PORT=55432 DB_USER=postgres DB_NAME=postgres \
       DB_PASSWORD_FILE=/tmp/db_password JWT_SIGNING_KEY_FILE=/tmp/jwt.pem \
       ALLOW_PRIVATE_NETWORKS=true   # only to fetch feeds served on 127.0.0.1
echo 'a-long-password' | go run ./cmd/server admin create --email admin@example.com
go run ./cmd/server &
go run ./cmd/fetcher &
```
