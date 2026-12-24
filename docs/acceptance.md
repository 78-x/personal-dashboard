# Backend acceptance and release verification

[Original assignment](original-request.md) · [API](api.md) · [Database setup](postgres.md) · [Offline demo](recommendations.md)

**Stage 8 result** — All 14 functional scenarios passed in Stage 7. Final verification used Go 1.26.12 on Windows amd64, isolated PostgreSQL 16.4 and Goose 3.24.3. Standard and race runs each passed 28 tests without skips from a clean source copy. The C compiler was LLVM-MinGW Clang 20.1.7. Live checks ran separately.

The first clean-copy invocation referenced the wrong temporary password path in the verification shell. After correcting the shell path, both suites passed. The cancellation case ended with no remaining test rows or nonzero weights in the test database. The separate demo databases intentionally retain their results.

Final checks included gofmt, go vet, go mod verify, go mod tidy -diff, package and executable builds, and both govulncheck scans. Scanner 1.11.0 reported no findings with the database dated 2026-12-16. The compiled API returned health 200, profile preflight 204, 18 synthetic articles in fixture mode and 57 live articles with all three providers ready. The preflight was sent with curl. Angular itself was outside scope.

## Definition of done and functional requirements

| §10 | Requirement | Implementation and verification |
|---|---|---|
| 1 | §4.1 Single profile, birthday and interests | Pass. GET/PUT profile and GET categories. TestPostgresProfile verified atomic replacement and rollback. Invalid, future, duplicate and unknown inputs covered. TestAge and TestZodiacBoundaries covered dynamic calendar calculations, leap days and all 12 transitions. |
| 2 | §4.2 Create, edit and complete habits by date | Pass. TestPostgresHabits verified validation, 12 concurrent completions, a rejected duplicate SQL insert, undo, independent dates, local midnight, DST and timezone changes. |
| 3 | §4.2 History, date selection and deletion | Pass. TestRange, TestNames and PostgreSQL covered 366-day inclusive limit, archive, 404/409 and retained dates. Compiled API retrieved an archived completion after restart. |
| 4 | Persist across restarts | Pass. Restarted both processes. Read back profile interests, archived completion, both draws, learned weight and winning article. Daily content also matched. |
| 5 | §4.4 Real configurable feeds, normalized fields and attribution | Pass. Live API returned 28 BBC World, 19 BBC Technology and 10 NASA articles. TestFeeds, TestNormalization and TestPostgresNews cover RSS/Atom, canonical URLs, deduplication, stable IDs/categories, cache and fixtures. |
| 6 | §4.5 Deterministic personalized ranking | Pass. TestScores, TestFreshness and TestOfflineDemo cover bounded freshness, interests, direct votes, category effects, explanations, descending date/ID ties, latest order and ranking before pagination. |
| 7 | Change interests and observe ranking | Pass. The offline demonstration promoted science from the bottom to the top. The compiled API updated interests and returned the selected category after reset. |
| 8 | Submit, replace and remove feedback | Pass. TestPostgresConcurrentFeedback verified one event for 24 identical requests, changed and removed votes, saturation at ±10, concurrent reset and mode isolation. |
| 9 | Inspect and reset learning | Pass. Parameters, event history, reset and preservation of interests verified. Protected rows survive expiry. TestPostgresNews checked that cleanup skips locked rows and historical detail remains available outside active lists. |
| 10 | §4.3 Daily affirmation and horoscope | Pass. TestDate and TestDaily cover selected dates, defaults, all signs and missing profile. Compiled API checked missing profile and deterministic replay. Local text only, labeled entertainment. |
| 11 | §4.3 Tarot and dice | Pass. TestDrawBoundaries and TestPostgresEntertainment cover 22 cards, faces 1–6, explicit POST only, independent repeats, labels, saved history and cursor pagination. |
| 12 | §4.4 Failure handling | Pass. Local servers simulated timeout, invalid XML and outage. PostgreSQL tests covered loading, empty, partial, stale and unavailable states. Stopping PostgreSQL returned 503 from health and news. Health recovered to 200. |
| 13 | §8 Automated tests and static checks | Pass. gofmt reported no files. go vet, go build, compiled API, go mod verify, ordinary and race tests passed. Local fixtures require no external publishers. |
| 14 | §7 Local setup and migrations | Pass. Created a fresh database with a non-superuser owner. All seven migrations applied, health returned 200 and profile creation returned 201. Separately tested complete migration rollback, reapplication and a populated version 6 upgrade. |

## Cross-cutting acceptance

| Assignment | Result and evidence |
|---|---|
| §§1–3, 11 Scope and process | Reviewed. Incremental approved Go modular monolith with net/http, JSON, pgxpool, SQL and standard testing. No frontend, Docker, authentication, external AI or additional infrastructure. Decisions and verification recorded by stage. |
| §5 Separation and integrity | Reviewed. Domain packages separate handlers, calculations, SQL and feed parsing. Bound parameters, foreign keys, uniqueness, indexes, DATE and TIMESTAMPTZ. Profile, archive, feedback, reset and source writes use transactions. |
| §5 Operations | Pass. TestLoad, TestHealth, TestShutdown, TestShutdownDrainsActiveRequest and TestRefreshCancellation cover configuration, readiness, deadlines, draining and worker cancellation. JSON logs observed. Process restart checks used forced stops separately. |
| §6 HTTP contract | Pass. TestHTTPContract plus seven real OPTIONS requests verified origin, headers and route methods. JSON 400/403/404/405, validation 422 and outage 503 paths covered. Filtering, pagination, feedback, health and examples are in the API guide. No Angular browser test. |
| §7 Test safety and configuration | Pass. Separate development, test and demo databases. A negative control targeting the development database was rejected. Runtime configuration comes from environment variables and operator-owned files. Secrets were kept outside the repository. |
| §9 Documentation and history | Delivered with disclosed omissions. README, example configuration, ignore rules, migrations, tests, fixtures, endpoint examples, algorithm, setup, technical decisions and sanitized discussion excerpts exist. See the [history limitations](ai-history.md). The source ZIP excludes Git metadata, compiler binaries, local databases and test logs. |

## Boundaries

- The unauthenticated single-user service should stay on loopback. CORS is a browser policy. It does not authenticate clients.
- Rankings are computed in memory over the eligible cache. Historical feedback can grow indefinitely. The 30-day cutoff applies to active recommendations. An expired protected article can still be retrieved by ID.
- A cleanup transaction that deletes an expired, unprotected article before feedback obtains the lock can yield 404. Once feedback owns the row, cleanup skips it. Restrictive foreign keys protect committed history.
- Legacy habit timestamps contain no original timezone. Follow the [migration notes](postgres.md) before upgrading. Live article counts and external availability vary.
- Race detection covers executed paths. No load benchmark, external security audit or frontend/container verification was performed.

## Stage 7 follow-up

Source inspection confirmed migration 7, the creation-day queries, database identity and session-lock guards, scoped profile cleanup, SKIP LOCKED retention, historical detail lookup, method-aware preflights, JSON route errors, query and body checks, and profile NUL rejection. Three additional cases failed before the fixes.

- TestWriteGuard exercises state-changing methods before handler invocation. CrossOriginProtection checks Fetch Metadata and configured trusted origins. Explicit Origin must also match the request scheme and host or the allowlist. Nine rejected POSTs against the compiled API left draw and reset histories empty. The trusted Angular-origin control returned 201. Clients sending neither Origin nor Sec-Fetch-Site remain supported. This is not authentication.
- TestPostgresNews verifies that expired sources require usable cached rows for stale status. Otherwise the source is unavailable. A selected source with no fallback returns 503. Future cache outliers are excluded from lists and availability, and a corrected publication time repairs an existing row without changing its ID.
- TestFutureFeed rejects RSS and Atom publication times more than 15 minutes ahead of the ingestion clock. The exact boundary is accepted. Invalid items count as skipped. A feed containing only rejected items reports no_valid_items.

After updating the Go minimum to 1.26.12, pgx to 5.9.2 and x/net to 0.64.0 with corresponding indirect updates, govulncheck 1.11.0 reported no findings in either source or module mode (Go database snapshot 2026-12-16). The initial source scan reported 36 reachable advisories. Both final suites passed all 28 tests with no skips. Formatting, vet, build and module verification passed.
