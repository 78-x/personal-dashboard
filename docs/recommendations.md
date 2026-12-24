# Adaptive recommendations and offline walkthrough

## Run the six-step demonstration

Use PowerShell 7.1+ in the repository root with the local tools and dashboard role from [PostgreSQL setup](postgres.md). Cache Go dependencies and install Goose before going offline. Use a fresh database separate from both development and TEST_DATABASE_URL. No network feed or running HTTP server is required. The test invokes the real handlers through httptest and reads and writes PostgreSQL.

```powershell
createdb -U postgres --owner=dashboard dashboard_demo
$env:DEMO_DATABASE_URL = Read-Host 'PostgreSQL URL for dashboard_demo' -MaskInput
$env:GOOSE_DRIVER = 'postgres'
$env:GOOSE_DBSTRING = $env:DEMO_DATABASE_URL
goose -dir migrations up
go test -count=1 -v ./internal/news -run '^TestOfflineDemo$'
```

Check for PASS, since the test skips without DEMO_DATABASE_URL. It refuses an existing profile, feed cache or feedback history. To repeat, create another fresh database with a different name and change the URL. To inspect the saved result in the API, use the same shell.

```powershell
$env:DATABASE_URL = $env:DEMO_DATABASE_URL
$env:NEWS_MODE = 'fixture'
go run ./cmd/api
```

### Recorded synthetic example

The 18 fictional articles include three science stories, twelve technology stories and three world stories. All use example.invalid links, Fixture titles and isFixture=true. They share UTC midnight as their publication time. This makes any score differences come from preferences. Freshness was 20 during verification. Later in the UTC day the absolute scores may fall together.

| Step | Action | Observed effect |
|---|---|---|
| 1 | Read the feed without a profile | All scores were 20. International youth orchestra meets won the ID tie. |
| 2 | Select science | All three science stories scored 50. A field guide to pond life led the page. |
| 3 | Like Students design a weather station and dislike International youth orchestra meets | The technology story rose to first with 62 and the world story dropped to last with −42. |
| 4 | Inspect Digital archives workshop | The unrated technology story rose from eighth to fifth with 22. It received the category bonus only. |
| 5 | Read adaptation parameters | Technology +1, world −1, all others 0. Science remained an explicit interest. |
| 6 | Reset | All weights returned to zero. The order from step 2 returned. History retained the two votes and reset. |

## Calculation

For a given request the API uses one UTC evaluation instant and a single SQL snapshot of eligible articles, explicit interests, weights and active votes. Each article receives the sum of four components.

| Component | Rule |
|---|---|
| interestBonus | +30 for a selected category, otherwise 0 |
| learnedPreference | 2 × category weight |
| freshnessBonus | clamp(20 − floor(age in hours / 6), 0, 20). Future articles receive 20. |
| articleFeedback | +40 interesting, −60 not_interesting, 0 none |

The default order is score descending, then publication time descending, then article ID descending. PostgreSQL supplies the last two keys. A stable Go sort adds score priority before pagination. The latest option keeps chronological order. Both modes include scores and readable reasons. A selected interest changes the next read without changing learned weights.

Weights start at zero. An interesting vote contributes +1 and a not_interesting vote contributes −1. Repeating the same vote has no effect. Replacing +1 with −1 changes the raw sum by −2. Removing feedback removes its contribution. After every change, sum the active votes for that category and mode, then clamp to [−10,10]. Recomputing avoids losing information at saturation. Twelve likes minus one removal still gives a weight of ten.

Feedback changes and resets acquire a PostgreSQL transaction advisory lock scoped to live or fixture mode. The transaction writes the current vote, protects the article, appends the event and recalculates the weight together. Reset clears active feedback and zeroes weights for that mode, appends a reset event and keeps explicit interests and all historical references. An overlapping vote takes effect according to lock order. Article IDs are globally unique. Mode checks isolate feedback, history and weights. Explicit profile settings are shared across modes in one database, which is why the walkthrough uses a separate database.

## Limits

The model learns categories, not topics within categories. Its constants are heuristic. Previously rated articles stay eligible. The API scores all matching articles in memory, appropriate for the bounded personal feed. Pages can shift between requests as the news cache or preferences change. Retained feedback history can grow over time.
