# Personal Dashboard • Go backend

A local, single-user REST API for habits, calendar history, daily entertainment and personalized news. PostgreSQL stores the profile, activity, cached articles and feedback. You can try the entire recommendation workflow offline with 18 synthetic stories.

[API reference](docs/api.md) · [PostgreSQL setup](docs/postgres.md) · [Six-step offline demo](docs/recommendations.md) · [Acceptance checklist](docs/acceptance.md)

## Start locally

Use Go 1.26.12 or newer, PostgreSQL 16 with client tools, and PowerShell 7.1+. Run from the repository root. The first dependency download requires internet access. For a new PostgreSQL server or a version 6 upgrade, read the [database guide](docs/postgres.md) first.

With PostgreSQL running, create the application role and database once. Choose a local password at the prompt.

```powershell
createuser -U postgres --pwprompt dashboard
createdb -U postgres --owner=dashboard dashboard
go install github.com/pressly/goose/v3/cmd/goose@v3.24.3
$env:Path += ";$(go env GOPATH)\bin"
go mod download
```

Enter the full connection URL at the masked prompt. Its local form is `postgres://dashboard:ENCODED_PASSWORD@127.0.0.1:5432/dashboard?sslmode=disable`. URL-encode the password. Use disabled TLS only for local development. The executable reads environment variables directly. [The example file](.env.example) is a reference and is not loaded automatically.

```powershell
$env:DATABASE_URL = Read-Host 'Development database URL' -MaskInput
$env:GOOSE_DRIVER = 'postgres'
$env:GOOSE_DBSTRING = $env:DATABASE_URL
goose -dir migrations up
goose -dir migrations status
$env:NEWS_MODE = 'fixture'
$env:CORS_ALLOWED_ORIGINS = 'http://localhost:4200'
go run ./cmd/api
```

All seven migrations should be applied. The API exits on a missing database or schema. In another terminal, check readiness and inspect the first page.

```powershell
$api = 'http://127.0.0.1:8080'
Invoke-RestMethod "$api/health" | ConvertTo-Json
Invoke-RestMethod "$api/api/v1/news?limit=3" | ConvertTo-Json -Depth 8
```

Expect HTTP 200 and `{"data":{"status":"ok"}}` from health. News can briefly return 202 during the first refresh. Stop with Ctrl+C. To retrieve real news, set `$env:NEWS_MODE = 'live'` in the server shell and restart.

## Angular development

Configure the future client to call **http://127.0.0.1:8080/api/v1**. Health is at **/health** outside that prefix. Set the browser origin in the server shell before starting Go. The two common development hostnames are different origins. Include only the ones you use.

```powershell
$env:CORS_ALLOWED_ORIGINS = 'http://localhost:4200,http://127.0.0.1:4200'
```

Use exact scheme, host and port, with no path, wildcard or trailing slash. Restart the backend after changes. Send JSON with Content-Type application/json and omit credentials. Use an empty body for draws, rolls, deletes and reset. The [API guide](docs/api.md) includes a preflight check, error handling and retry rules.

## How the backend works

A single process in `cmd/api` owns an HTTP server, a pgx connection pool and a cancellable news refresh worker. Go's ServeMux routes requests to domain handlers. Business rules stay in Go and repositories issue parameterized SQL. Goose migrations run separately. See [technical decisions](docs/decisions.md).

| Module | Responsibility |
|---|---|
| profile | Atomically replace birth date and interests. Calculate age and zodiac sign on read. |
| habits | One completion per habit and calendar date. Archive habits without losing history. |
| entertainment | Deterministic daily content. Independent Tarot and dice POSTs persist each result. |
| news | Normalize RSS and Atom, deduplicate URLs and cache up to 30 days of active news. |
| recommendations | Rank before pagination, explain scores and persist votes, bounded weights and history. |

The [default feeds](config/news_sources.json) are BBC World, BBC Technology and NASA. Refreshes run at startup and every 15 minutes after completion. See [source configuration and failure modes](docs/news.md).

Recommendation score = explicit interest (+30) + twice the learned category weight (−10 through +10) + freshness (0 through 20) + direct feedback (+40 or −60). Reset clears active votes and learned weights in the selected mode. Explicit interests and historical feedback remain. Fixture and live votes are isolated. The profile is shared within a database. See the [algorithm and reproducible demonstration](docs/recommendations.md).

## Configuration

| Variable | Default or rule |
|---|---|
| DATABASE_URL | Required PostgreSQL URL |
| HTTP_ADDR | 127.0.0.1:8080 |
| APP_TIMEZONE | UTC. Use an IANA location such as America/New_York |
| CORS_ALLOWED_ORIGINS | Empty by default, comma-separated exact origins |
| DB_MAX_CONNECTIONS / DB_TIMEOUT | 10 / 3s. DB timeout must be shorter than the HTTP write timeout |
| HTTP_READ_TIMEOUT / HTTP_WRITE_TIMEOUT / SHUTDOWN_TIMEOUT | 10s / 15s / 10s |
| NEWS_MODE / NEWS_SOURCES_FILE | live / config/news_sources.json |
| NEWS_REFRESH_INTERVAL / NEWS_REQUEST_TIMEOUT | 15m / 5s |

## Verify the release

```powershell
gofmt -l .
go mod verify
go vet ./...
go build ./...
go test -count=1 -v ./...
```

No output from gofmt means formatting is clean. Without database variables six PostgreSQL tests and one demonstration skip. For full coverage, follow [test database setup](docs/postgres.md) and [demo setup](docs/recommendations.md). Set TEST_DATABASE_URL to an empty database ending in `_test` and DEMO_DATABASE_URL to a separate, fresh database ending in `_demo`. Migrate both. For the combined run, skip the standalone demo command. Use a **new migrated demo database on each pass** because the demo leaves its results available. Never point tests or Goose at a database containing personal data.

For race detection, install a supported C compiler. On Windows the release used LLVM-MinGW Clang on PATH.

```powershell
$env:CGO_ENABLED = '1'
$env:CC = 'clang'
go test -race -count=1 -v ./...
```

### Dependency vulnerability checks

Use internet access for the Go vulnerability database. Install the pinned scanner separately from the application. The source scan checks reachable calls. Run the module scan from the package containing the executable. Record the database timestamp because findings can change.

```powershell
go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
$env:Path += ";$(go env GOPATH)\bin"
govulncheck -version
govulncheck ./...
Push-Location cmd/api
try { govulncheck -scan module } finally { Pop-Location }
```

If GOBIN is set, use that directory on PATH instead. Review nonzero exit codes and reported advisories before releasing.

## Scope and limitations

This backend has no authentication. Keep it on loopback. Browser origin restrictions do not secure access from arbitrary network clients. News availability depends on publishers. Recommendations use category-level heuristics and sort the eligible cache in memory. History can grow indefinitely. Entertainment is fictional. Angular and containerization are separate work.

[Original brief](docs/original-request.md) · [AI collaboration record and omissions](docs/ai-history.md) · [Verification evidence](docs/acceptance.md)
