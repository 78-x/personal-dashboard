# News aggregation

Start the application from the repository root after migration 5. The default NEWS_MODE is live. To run offline in PowerShell, set `$env:NEWS_MODE='fixture'` before starting the API. Restart with `$env:NEWS_MODE='live'` to switch back. PostgreSQL is required in either mode.

## Sources and refresh

The trusted local NEWS_SOURCES_FILE defaults to [config/news_sources.json](../config/news_sources.json). Entries contain a unique, persistent source name, an existing category slug and a direct HTTPS feed URL. Edit the file and restart to change providers. Only the application operator can set destinations. The HTTP API accepts filters, never a feed URL. Redirects are disabled. Treat configuration as trusted because its URLs are fetched by the server.

- [BBC World](https://feeds.bbci.co.uk/news/world/rss.xml) supplies world news.
- [BBC Technology](https://feeds.bbci.co.uk/news/technology/rss.xml) supplies technology news.
- [NASA](https://www.nasa.gov/feed/) supplies science coverage.

One background worker starts immediately and waits NEWS_REFRESH_INTERVAL (default 15m) after each completed cycle. Up to four downloads run concurrently. NEWS_REQUEST_TIMEOUT defaults to 5s per download. Bodies are capped at 5 MiB. Up to 50 usable distinct articles per source are accepted. HTTP requests read the database without downloading feeds.

The parser accepts RSS and Atom XML. It collapses title whitespace, prefers publication time and uses Atom updated time if publication time is absent. It skips invalid items. If all supplied items are unusable it reports a source failure. The XML precheck supports UTF-8 feeds. Unsupported encodings may be rejected. Feed text is untrusted and should be displayed as plain text.

Source writes are transactional and follow configuration order. A unique key combines fixture mode and normalized URL. Normalization removes fragments, default ports, common tracking parameters, and orders query keys. The original article URL remains available for linking. First insertion assigns the database ID, source, category and publication timestamp. Later imports by the original source update the title, link and fetch time. Other sources cannot reclassify the article. Distinct publisher URLs for the same story can remain separate. Keep source names stable. Removing a source hides its articles from that mode's API.

Fixture mode reads [three synthetic XML feeds](../testdata/news) with a UTC day placeholder to keep sample stories inside the retention window. It never calls the live feeds. Source state, deduplication, reads by ID, lists and cleanup all use the selected namespace. Never fall back to fixtures during an outage.

## Retention contract

The default list includes publication dates within the last 30 days and newer. After at least one source succeeds, the worker removes older rows from its own mode unless preserve_history is true. Retained older items are available by ID and excluded from lists. A purged URL that is later republished can receive a new ID.

Stage 6 sets preserve_history in the same transaction as feedback. Restrictive foreign keys protect current and historical references. See [recommendations](recommendations.md).

## Separate live check

Use a development database distinct from the empty integration database. Run the API in live mode, then use these commands in another PowerShell window.

```powershell
$news='http://127.0.0.1:8080/api/v1/news'
(Invoke-RestMethod "$news/sources").data
$items=(Invoke-RestMethod "$($news)?limit=100").data
$items | Group-Object source
$items | Select-Object id,category,source,url
```

Check lastAttemptAt for a new refresh before comparing IDs. Snapshot counts change. The Stage 5 live check found 37 BBC World, 19 BBC Technology and 10 NASA articles. All 66 IDs and categories matched across a second cycle using a 4s test interval. The original fixtures then returned two items. Stage 6 expands them to 18. All 66 live IDs remained after restarting PostgreSQL and the API. The automated suite instead uses local HTTP test servers and synthetic XML. No live providers are required by tests.


### Publication time and cache validity

The ingestion clock permits up to 15 minutes of publisher clock skew. Later timestamps are skipped. The same upper bound applies to active cache listings and source availability. A source whose last success is older than two refresh intervals is stale only if usable cached articles exist. Otherwise it is unavailable. A fresh successful empty response remains empty.
