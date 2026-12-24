# PostgreSQL setup and reproducibility

Use a supported PostgreSQL 16 installation with server and command-line tools on PATH, Go 1.26.12 or later and PowerShell 7.1+. The verification run used PostgreSQL 16.4 and Goose 3.24.3. Use a current patch release for development.

## Start and check the server

If your installer started a server, skip cluster initialization. For a new standalone instance, run these commands as a regular local account from the repository root. Choose an unused data directory outside the repository and an available port. The commands assume 5432.

```powershell
$cluster = Join-Path $env:LOCALAPPDATA 'dashboard-dev-pg'
initdb -D $cluster -U postgres -A scram-sha-256 -W --locale=C -E UTF8
pg_ctl -D $cluster -l "$cluster/server.log" -o "-h 127.0.0.1 -p 5432" -w start
```

```powershell
$env:PGHOST='127.0.0.1'
$env:PGPORT='5432'
pg_isready
psql -U postgres -d postgres -c 'select version()'
```

Check for accepting connections and a version row. If either fails, check port, log and authentication before continuing. Use the [README](../README.md) to create the application role, development database, install Goose and migrate. URL format is postgres://dashboard:ENCODED_PASSWORD@127.0.0.1:5432/dashboard?sslmode=disable. Replace the placeholder interactively. Never add credentials to Git.

## Calendar migration 7

New habits store their original local creation date alongside the timestamp. Later APP_TIMEZONE changes only affect which day is today. For a populated upgrade, set the Goose session timezone to the previous application timezone before applying migration 7. The original timezone cannot be inferred from a timestamp alone. The migration uses the earlier of the resulting creation day and the first recorded completion to preserve all existing completions.

For example, with the documented URL already containing ?sslmode=disable and an original New York timezone, use the following in the development shell. For a URL without a query start the parameter with ? instead of &.

```powershell
$env:GOOSE_DBSTRING = $env:DATABASE_URL + '&timezone=America%2FNew_York'
goose -dir migrations up
$env:GOOSE_DBSTRING = $env:DATABASE_URL
```

## Dedicated integration database

Run once from a shell with the same PGHOST, PGPORT and tool PATH. Use a separate empty database with no other writers. The test refuses an existing profile, habit or draw and removes test draws, completions, habits, interests and profile at completion. Never use the development database here.

```powershell
createdb -U postgres --owner=dashboard dashboard_test
$env:TEST_DATABASE_URL = Read-Host 'URL ending in /dashboard_test?sslmode=disable' -MaskInput
$env:GOOSE_DRIVER='postgres'
$env:GOOSE_DBSTRING=$env:TEST_DATABASE_URL
goose -dir migrations up
goose -dir migrations status
psql -U dashboard -d dashboard_test -c 'SELECT count(*) FROM dashboard.categories'
go test -count=1 -v ./...
```

Expect migrations 1 through 7 applied, seven categories and PASS for TestPostgresHealth, TestPostgresProfile, TestPostgresHabits, TestPostgresEntertainment, TestPostgresNews and TestPostgresConcurrentFeedback. Run [the demo](recommendations.md) in its own fresh database. Check that none skipped. To exercise rollback on this empty test database, run Goose down once then up again. Rolling back version 7 discards the stored creation day. Rolling back version 6 drops feedback history and weights. Keep news tables empty before automated tests and use a separate database for live checks. Close the test shell to avoid reusing its migration target.

## Restart check

On a fresh disposable instance use the [API examples](api.md) to save a synthetic profile, stop the API with Ctrl+C, restart the database and start the API again with the same URL. For the standalone cluster use `pg_ctl -D $cluster -m fast -w restart`. GET should return the same birth date and sorted interests. Age uses the current local date. Stop your standalone instance with `pg_ctl -D $cluster -m fast -w stop`.

The recorded run used an isolated portable cluster on loopback port 55469, separate application, test and demo databases and a temporary role password. Goose status and an authenticated query verified availability. No permanent server was installed. The commands above use separate named databases for normal development.

## Integration safeguards

The actual PostgreSQL database name must end in _test for TEST_DATABASE_URL and _demo for DEMO_DATABASE_URL. Neither can have the same name as DATABASE_URL. A test session lock coordinates test packages through cleanup. Other clients do not take that lock. Always use disposable databases with no application writers. The guard applies to Go tests, not to Goose.

For a complete run set both URLs to separately migrated databases. Use a fresh demo database for each pass because the demonstration leaves inspectable data. The Stage 7 race run used LLVM-MinGW Clang 20.1.7 on PATH with CGO_ENABLED=1 and CC=clang.
