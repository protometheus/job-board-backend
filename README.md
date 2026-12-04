# claude-poc-backend

The **Job Boards API** for the [`claude-poc`](https://github.com/protometheus/claude-poc) web app: a local-only Go service that searches 15 public job boards and returns **US-eligible, remote-friendly tech jobs**.

- **Boards:** Remotive, Remote OK, Himalayas, Jobicy, We Work Remotely, Working Nomads, Jobspresso, HN "Who is hiring?", Real Work From Anywhere, Remote First Jobs, NoDesk, Remote Woman, LaraJobs, Cryptocurrency Jobs and Dribbble Jobs. None need an account or API key, and every job links back to its original posting.
- **Filters:**
  - US-eligible only (explicit US location or statement; "Worldwide"-only is excluded),
  - Remote or Hybrid only,
  - tech roles only (non-computer engineering and non-technical roles are excluded).
- **Results:**
  - keyword relevance with synonyms and whole-word matching,
  - up to 250 results, 25 per page,
  - a "posted within" filter (default 30 days) with near-limit flags,
  - repost detection backed by a persistent posting history.
- **Caching:** SQLite caches each board response per its TTL and each search for 15 minutes. The cache is cleared on startup and by `POST /api/cache/clear`.

## Requirements

- Go, at the version in `go.mod` (`brew install go`)

## Run

```bash
go run ./cmd/jobboard        # → http://127.0.0.1:8080  (status page: http://127.0.0.1:8080/status)
```

Configuration comes from environment variables, all optional:

| Variable | Default | Meaning |
|---|---|---|
| `HOST` | `127.0.0.1` | Bind address. Keep it on localhost. |
| `PORT` | `8080` | Port |
| `DATA_DIR` | `data` | Holds `cache.db` (cache + posting history) |
| `ALLOWED_ORIGINS` | `http://127.0.0.1:3000,http://localhost:3000` | The web app's origins, allowed to make POST requests |
| `BOARDS_MAX_RESULTS` | `250` | Jobs per search across all pages (1–250) |
| `BOARDS_PAGE_SIZE` | `25` | Jobs per page (5–100) |

## API

| Method | Path | Description |
|---|---|---|
| GET | `/api/boards` | The 15 boards: `{ boards: [{ id, name, homepage }] }` |
| GET | `/api/boards/search` | Query: `q`, `location`, `sources` (comma-separated board ids, required), `sort` (`relevance`/`newest`/`title`/`company`), `page`, `maxAge` (`1`/`3`/`7`/`14`/`30`/`90`/`any`, default `30`). Returns `{ count, jobs, total, page, pages, pageSize, sort, maxAge, nearMaxCount, sources, cached, searchedAt }`. Each job has `ageDays`, `nearMaxAge`, `repostCount` and `lastRepostedAt`. |
| POST | `/api/cache/clear` | Empty the result cache. JSON body `{}`; needs an allowed `Origin`. Returns `{ cleared }` |
| GET | `/api/status` | Health and activity: `status` (`ok` / `degraded` when a board's last fetch failed / `down` when storage is unavailable), `version`, `startedAt`, `uptimeSeconds`, `storage` (`ok`, `cacheEntries`, `historyPostings`), `searches` (`total`, `cached`, `lastAt`), `summary` and per-board `boards` (`state` `ok`/`failing`/`idle`, `fetches`, `failures`, `lastFetchAt`, `lastSuccessAt`, `lastJobCount`, `lastError`). HTTP 503 when down. Board errors are short, generic descriptions ("HTTP 404", "Timed out"); details stay in the log. |
| GET | `/status` | **Status page** (HTML): live view of `/api/status` with a heartbeat, ticking uptime, response time and a per-board table. `/` redirects here. |
| GET | `/healthz` | Liveness check (`{ status: "ok" }`) |

Requests must use `127.0.0.1:<port>` or `localhost:<port>` as the `Host`.

## Architecture

The service follows clean architecture. Dependencies point inward only, and `internal/architecture_test.go` enforces that:

```
cmd/jobboard          composition root (wiring)
internal/adapter      httpapi · boards (15 providers) · storage/sqlite
internal/usecase      BoardSearch + ports (JobSource, Cache, PostingHistory, Clock)
internal/domain       Job, Board + policies (US-only, tech roles, relevance, reposts, age)
internal/config       environment → Config
```

See [CLAUDE.md](./CLAUDE.md) for the rules.

## Tests

```bash
gofmt -l . && go vet ./... && go test -race ./...
```

The tests are hermetic: no network calls, in-memory fakes and `:memory:` SQLite. CI runs the same checks on every PR (including drafts) and on merges to `main`, and posts a summary comment on the PR.

## Known issue

LaraJobs' feed (`https://larajobs.com/feed`) currently returns HTTP 404. The board shows "Unavailable right now" and the other boards are unaffected. It needs a new feed URL once LaraJobs publishes one.
