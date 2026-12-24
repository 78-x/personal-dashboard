# Decisions

## Stage 1

One Go process owns one pgx pool. The startup and readiness queries require the dashboard schema. Goose runs separately to keep startup free of schema changes. RESTRICT protects populated schemas from unintended rollback. Future tables should use qualified names. Schema presence only verifies the foundation migration.

## Approved direction for later stages

- GET /api/v1/entertainment/daily?date=YYYY-MM-DD accepts a selected calendar date. Omission uses today in APP_TIMEZONE. Return the effective date and reject invalid dates.
- Freshness is min(20, max(0, 20 − floor(ageHours / 6))). Future articles receive at most 20. Evaluate all scores at one instant.
- After a successful refresh, remove articles published more than 30 days ago only if neither active feedback nor historical events reference them. Exclude older articles from the default feed even when retained. Keep category weights and event history across cleanup. Referenced storage can grow over time.
- Return numerical score components and readable reasons generated from the same inputs, for example “Technology matches your interests. Your past feedback added 6 points. This article was published 12 hours ago.”
- These contracts are planned. No feature routes exist in Stage 1.

## Stage 2

Readiness now checks all three profile tables. The singleton row serializes writes. A transaction replaces its interests and verifies the number of matched slugs before committing. Reads use one statement for a consistent snapshot. An empty array clears interests. Duplicate or unknown slugs reject the whole request.

Birth dates are calendar dates. The application compares year, month and day in APP_TIMEZONE. Leap-day birthdays advance on March 1 in common years. Zodiac signs follow fixed Western calendar cutoffs. Neither calculated field is stored.

## Stage 3

A completion is a single row keyed by habit ID and DATE. A targeted conflict handler makes repeated inserts safe. Deleting just that key makes undo equally repeatable. Each edit, completion and archive locks the same parent row for the transaction. The first archive prevents later changes and leaves the history intact.

APP_TIMEZONE determines today and the creation-day boundary. Selected dates are stored as civil dates and never shifted through UTC. History uses inclusive calendar days independent of daylight saving transitions. Keep APP_TIMEZONE stable because changing it can change the local creation day derived from a timestamp.

Verification used PostgreSQL 16.4, Goose up/down/up and 11 passing tests including 12 simultaneous completion writes and a direct duplicate rejection (23505). A compiled API restart with a PostgreSQL restart preserved archived history. Race detection was unavailable because cgo was disabled.

## Stage 4

Versioned local arrays and FNV-1a select daily content without storing it. The key uses the calendar date for affirmations and adds the current profile sign for horoscopes. Keep the arrays and order stable within a version. Dataset changes can alter earlier readings. Different dates can share content.

Only POST handlers call crypto/rand.Int. Each event uses one PostgreSQL INSERT RETURNING. History retains the original result text even if the deck changes. The migration constrains die values and event kinds. No new dependencies were added.

PostgreSQL 16.4 verification included migration up/down/up, 15 passing tests, a missing-profile check, and identical daily and history responses across API and database restarts. The race detector required unavailable cgo support.

## Review before Stage 5

- Profile test cleanup deletes all profile rows after checking for an empty database. Use a dedicated disposable integration database without concurrent writers.
- APP_TIMEZONE changes can move the habit creation boundary while DATE completions stay fixed. Keep the zone stable until there is an explicit timezone migration policy.
- Validation and JSON errors repeat across handlers. CORS paths and readiness checks are manually maintained. The modules still have clear ownership. No broad refactor was included.

## Stage 5

[News design and verification](news.md) covers independent provider ingestion, cache ownership and the future feedback retention contract. gofeed is confined to the parser package. No recommendation logic runs in this stage.

## Stage 6

[Recommendation rules, concurrency and demo](recommendations.md) describe the stable sort, single-snapshot inputs and per-mode transaction lock. No new dependency was added. All 23 tests passed together against separate test and demo databases. A compiled API check confirmed persistence over PostgreSQL and API restarts.

## Stage 7 integration fixes

The [acceptance checklist](acceptance.md) supersedes earlier test limitations. Migration 7 fixes historical habit creation dates. A guard verifies the connected database before test mutations, serializes integration packages per database and scopes profile cleanup to the test-created row. Route matching now determines preflight methods and returns JSON on method/path errors. Malformed query encoding, unexpected action bodies and unlisted cross-origin writes are rejected. Profile interests reject embedded NUL before reaching PostgreSQL.

Retention skips locked articles to avoid blocking concurrent feedback. A protected article remains available by ID even after source removal. It stays outside active results when expired or removed. The suite verifies background cancellation and graceful draining separately from process restart testing.

## Stage 8 release preparation

Production behavior is unchanged. Integration teardown starts an independent five-second deadline when cleanup begins. This covers test row removal, fallback rollback and advisory-lock connection closure. The concurrent feedback test explicitly cancels its work context before deferred cleanup. See [release checks](acceptance.md) and [history scope](ai-history.md).
