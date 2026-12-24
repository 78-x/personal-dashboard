# Personal Dashboard REST API

The versioned base URL is `http://127.0.0.1:8080/api/v1`. All examples are synthetic. Use the actual IDs returned by the server.

| Resource | Methods and paths |
|---|---|
| Readiness | GET /health (outside the version prefix) |
| Profile | GET and PUT /profile · GET /categories |
| Calendar | GET and POST /habits · PATCH and DELETE /habits/{id} · PUT /habits/{id}/completions/{date} · GET /habits/history |
| Entertainment | GET /entertainment/daily · POST /entertainment/tarot · POST /entertainment/dice · GET /entertainment/history |
| Feed | GET /news · GET /news/sources · GET /news/{id} |
| Learning | PUT and DELETE /news/{id}/feedback · GET /adaptation · GET /adaptation/history · POST /adaptation/reset |

## Angular integration

Set `$env:CORS_ALLOWED_ORIGINS='http://localhost:4200'` in the backend shell and restart Go. The origin is the address in the browser, including its port. If the frontend runs on 127.0.0.1 instead, add that exact origin as described in the [README](../README.md). No cookies or bearer token are required.

Check a JSON preflight without changing profile data.

```powershell
curl.exe -i -X OPTIONS http://127.0.0.1:8080/api/v1/profile -H "Origin: http://localhost:4200" -H "Access-Control-Request-Method: PUT" -H "Access-Control-Request-Headers: content-type"
```

Expect 204, Access-Control-Allow-Origin matching the browser origin, PUT among the allowed methods and Content-Type in allowed headers. Retry-After and Allow are exposed to the client. The server checks unsafe requests separately from preflights. Calls with neither Origin nor Fetch Metadata remain possible for local tools. Keep the API on loopback.

- Send a single JSON object, up to 16 KiB, for body-bearing requests. For empty actions pass no body. A successful 204 has no JSON to decode.
- Read results from `data`. Check optional `meta` and `warnings`. For errors use `error.code`, `error.message` and optional `error.fields`. News outages can include error and availability metadata together.
- Preserve calendar days as YYYY-MM-DD strings. Avoid converting a date-only value through a browser-local timestamp. Event timestamps include an offset or Z.
- A missing profile is an onboarding state. News and habits work independently. Avoid automatic retries of POST actions, including reset, which records a history event.

## Readiness

`GET http://127.0.0.1:8080/health` returns 200 with `{"data":{"status":"ok"}}` or 503 with `{"error":{"code":"DATABASE_UNAVAILABLE","message":"Database is not ready"}}`. For publisher availability use GET /news/sources.

## Profile

Use JSON and the base URL http://127.0.0.1:8080/api/v1. The following PowerShell examples use synthetic data.

```powershell
$base='http://127.0.0.1:8080/api/v1'
Invoke-RestMethod "$base/categories"
```

GET /categories returns 200. Use the returned slugs when saving interests.

```json
{"data":[{"slug":"business","name":"Business"},{"slug":"entertainment","name":"Entertainment"},{"slug":"health","name":"Health"},{"slug":"science","name":"Science"},{"slug":"sports","name":"Sports"},{"slug":"technology","name":"Technology"},{"slug":"world","name":"World news"}]}
```

PUT /profile creates (201) or replaces (200) the complete profile.

```powershell
Invoke-RestMethod "$base/profile" -Method Put -ContentType application/json -Body '{"birthDate":"2000-02-29","interests":["world","science"]}'
```

GET /profile returns 200 or 404 PROFILE_NOT_FOUND before creation.

```powershell
Invoke-RestMethod "$base/profile"
```

Both successful operations return the same shape. Example on 2026-12-21

```json
{"data":{"birthDate":"2000-02-29","interests":["science","world"],"age":26,"zodiacSign":"pisces"}}
```

Use a valid YYYY-MM-DD from year 0001 through today in APP_TIMEZONE. Both fields are required. Use [] to clear interests. Slugs are exact and unique. Unknown slugs, duplicates and invalid dates return 422 and leave existing data intact. Malformed JSON, unknown fields and oversized requests return 400. Storage failures return 503.

```json
{"error":{"code":"VALIDATION_ERROR","message":"Request validation failed","fields":{"interests":"Unknown category. Use slugs from GET /api/v1/categories"}}}
```

## Habits and calendar

Examples use the base URL above and a synthetic habit created March 8, 2025. Use the returned ID and calendar dates appropriate to your run. Send JSON objects up to 16 KiB.

| Request | Body | Successful response |
| --- | --- | --- |
| POST /habits | `{"name":"Read","description":"20 minutes"}` | 201 `{"data":{"id":1,"name":"Read","description":"20 minutes"}}` |
| PATCH /habits/1 | `{"name":"Read a book"}` | 200 `{"data":{"id":1,"name":"Read a book","description":"20 minutes"}}` |
| PUT /habits/1/completions/2025-03-08 | `{"completed":true}` | 200 `{"data":{"habitId":1,"date":"2025-03-08","completed":true}}` |
| GET /habits?date=2025-03-08 | — | 200 `{"data":[{"id":1,"name":"Read a book","description":"20 minutes","completed":true}],"meta":{"date":"2025-03-08"}}` |
| DELETE /habits/1 | — | 204 with no body |
| GET /habits/history?from=2025-03-01&to=2025-03-31 | — | 200 `{"data":[{"habitId":1,"name":"Read a book","archived":true,"completedDates":["2025-03-08"]}],"meta":{"from":"2025-03-01","to":"2025-03-31"}}` |

- Names are trimmed and must contain 1–100 Unicode code points with no embedded control characters. Omitted PATCH fields are preserved. Send an empty description string to clear it.
- GET defaults to today in APP_TIMEZONE. Future dates are viewable. Daily results exclude archived habits and habits created after the selected day.
- Set completed to false to remove one completion. Both values can be retried. Writes require a valid date from creation through today.
- History includes only habits completed within the requested inclusive range of 1–366 days. Archived habits remain visible here. Renames apply to all history.
- Invalid JSON returns 400. Invalid fields return 422. For otherwise valid writes, missing habits return 404 HABIT_NOT_FOUND and archived habits return 409 HABIT_ARCHIVED.

## Entertainment

All paths below follow /api/v1/entertainment. Display meta.disclaimer alongside all results. These local readings are for entertainment only.

GET /daily?date=2024-02-29 returns 200. Omit date for today in APP_TIMEZONE. One valid YYYY-MM-DD is accepted, including past and future dates. Invalid or repeated dates return 422.

```json
{"data":{"date":"2024-02-29","affirmation":"Five minutes of practice count.","zodiacSign":"pisces","horoscope":"Pisces, a song or an image may stir a favorite memory. Take a closer look at something you usually walk past.","profileRequiredForHoroscope":false},"meta":{"disclaimer":"For entertainment only. Not a factual prediction."}}
```

Without a profile the affirmation stays available, zodiacSign is omitted, horoscope is null and profileRequiredForHoroscope is true. Tarot, dice and history also work without a profile.

POST /dice with an empty body returns 201. The result is a string from "1" to "6".

```json
{"data":{"id":5,"kind":"dice","result":"3","createdAt":"2026-12-22T10:00:00Z"},"meta":{"disclaimer":"For entertainment only. Not a factual prediction."}}
```

POST /tarot with an empty body returns 201. Cards are sampled from the 22 Major Arcana with replacement.

```json
{"data":{"id":6,"kind":"tarot","result":"The Lovers","createdAt":"2026-12-22T10:01:00Z"},"meta":{"disclaimer":"For entertainment only. Not a factual prediction."}}
```

Send one POST per deliberate action. Every successful POST, including a retry, creates an independent event. Identical results can occur consecutively. After an uncertain network outcome, check history before retrying. Reading daily content or history never generates an event.

GET /history?limit=1&before=6 returns 200. Results use descending ID order. Omit before for the latest page, then pass the last returned ID as the exclusive cursor. Limit defaults to 20 and accepts 1–100.

```json
{"data":[{"id":5,"kind":"dice","result":"3","createdAt":"2026-12-22T10:00:00Z"}],"meta":{"disclaimer":"For entertainment only. Not a factual prediction."}}
```

## News

See [configuration, refresh and retention](news.md). All requests below use GET with no body. Examples use synthetic data and illustrate one configured fixture source.

`/api/v1/news?category=science&source=Offline%20sample&sort=latest&page=1&limit=1` returns 200. All filters are optional. Source is an exact configured name, category is a slug, and recommended is the default sort. Use latest to order chronologically. Page defaults to 1 (maximum 1000000) and limit defaults to 20 (maximum 100). Score ties use newest publication time and then descending ID. Page boundaries can move during refresh or after feedback. Use meta.hasMore to request the next page.

```json
{"data":[{"id":3,"title":"Fixture: A field guide to pond life","source":"Offline sample","url":"https://example.invalid/science-1","category":"science","publishedAt":"2026-12-21T00:00:00Z","isFixture":true,"score":20,"feedback":"none","explanation":{"interestBonus":0,"learnedPreference":0,"freshnessBonus":20,"articleFeedback":0},"reasons":["Publication time adds 20 of 20 freshness points."]}],"meta":{"status":"ready","isFixture":true,"page":1,"limit":1,"sort":"latest","hasMore":true},"warnings":[]}
```

`/api/v1/news/2` returns 200 or 404 ARTICLE_NOT_FOUND for an unknown or isolated ID.

```json
{"data":{"id":2,"title":"Fixture: A tour of the night sky","source":"Offline sample","url":"https://example.invalid/night","category":"science","publishedAt":"2026-12-21T00:00:00Z","isFixture":true,"score":20,"feedback":"none","explanation":{"interestBonus":0,"learnedPreference":0,"freshnessBonus":20,"articleFeedback":0},"reasons":["Publication time adds 20 of 20 freshness points."]},"meta":{"status":"ready","isFixture":true},"warnings":[]}
```

`/api/v1/news/sources` returns 200 even when publishers are unavailable. Source errors include timeout, network_error, http_error, too_large, malformed_feed, no_valid_items and cache_error. Skipped counts include duplicate and unusable entries.

```json
{"data":[{"source":"Offline sample","category":"science","lastAttemptAt":"2026-12-21T10:00:00Z","lastSuccessAt":"2026-12-21T10:00:00Z","skipped":0,"status":"ready","hasCachedArticles":true}],"meta":{"status":"ready","isFixture":true}}
```

| List status | HTTP | Meaning |
|---|---|---|
| loading | 202 | First refresh pending, retry after two seconds |
| ready | 200 | Sources healthy and page populated |
| empty | 200 | Healthy sources with no matching rows on this page |
| partial | 200 | Some sources healthy, others loading, stale or unavailable |
| stale | 200 | Cached fallback after failure or last success older than two refresh intervals |
| unavailable | 503 | NEWS_UNAVAILABLE, no working source or usable cache |

Availability covers configured sources or the selected source filter. Category and page filters narrow rows only. For partial or stale responses the data array can be empty. Inspect warnings for individual source states. Database read failures return 503 DATABASE_UNAVAILABLE. Invalid source names, unsupported filters, duplicate parameters and invalid page sizes return 422.


## Recommendations and feedback

Use the /api/v1 prefix. [Algorithm and offline demo](recommendations.md). Every GET /news and GET /news/{id} article includes the following additional fields, even with sort=latest. This example shows a synthetic technology story less than six hours old.

```json
{"score":62,"feedback":"interesting","explanation":{"interestBonus":0,"learnedPreference":2,"freshnessBonus":20,"articleFeedback":40},"reasons":["Your feedback on technology contributes +2 points.","You marked this article interesting (+40).","Publication time adds 20 of 20 freshness points."]}
```

All successful operations below return 200 with data and meta.isFixture. Examples show the data portion only. Use actual IDs returned by the API.

| Request | Body | Example data |
|---|---|---|
| PUT /news/15/feedback | `{"feedback":"interesting"}` | `{"articleId":15,"category":"technology","feedback":"interesting","categoryWeight":1,"changed":true}` |
| PUT /news/15/feedback | `{"feedback":"not_interesting"}` | `{"articleId":15,"category":"technology","feedback":"not_interesting","categoryWeight":-1,"changed":true}` |
| DELETE /news/15/feedback | — | `{"articleId":15,"category":"technology","feedback":"none","categoryWeight":0,"changed":true}` |
| GET /adaptation/history?limit=1 | — | `[{"id":3,"articleId":15,"title":"Fixture: Students design a weather station","category":"technology","previousValue":-1,"newValue":0,"createdAt":"2026-12-21T10:00:00Z","reset":false}]` |
| POST /adaptation/reset | — | `{"reset":true}` |

GET /adaptation returns current parameters. Example after reset

```json
{"data":{"interests":["science"],"weights":{"business":0,"entertainment":0,"health":0,"science":0,"sports":0,"technology":0,"world":0},"weightBound":10,"initialWeight":0,"interestBonus":30,"weightMultiplier":2,"positiveBonus":40,"negativePenalty":-60,"freshnessMax":20,"hoursPerStep":6},"meta":{"isFixture":true}}
```

History uses descending event IDs. Pass the previous page's last ID as before, with limit 1–100 (default 20). Values are −1 for not interesting, 0 for absent and 1 for interesting. A reset event has a null article ID. Duplicate votes or repeated removals return changed=false without a new event. Unknown and cross-mode IDs return 404. Malformed feedback JSON returns 400. Invalid votes, IDs or pagination values return 422.

## Shared HTTP behavior

Unmatched routes and unsupported methods return JSON errors with codes NOT_FOUND (404) and METHOD_NOT_ALLOWED (405). The latter includes Allow. Invalid query encoding returns 400. Bodyless actions require empty requests. For Angular, configure the exact origin, for example http://localhost:4200. Allowed preflights return 204, route-specific methods and Content-Type. Cross-origin writes from unlisted origins return 403. Cross-origin reads require browser CORS permission. Calls from non-browser clients still require a trusted network.
