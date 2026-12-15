# job-board-backend

The **Job Boards API** for the [`job-board-frontend`](https://github.com/protometheus/job-board-frontend) web app: a local-only Go service that searches public job boards and returns **US-eligible, remote-friendly tech jobs with descriptions**.

- **Boards:** Remote OK, Himalayas, Jobicy, We Work Remotely and HN "Who is hiring?".
  - None need an account or API key, and every job links back to its original posting.
  - A board is included only if it is public, reputable and safe (official API or feed), and yields at least 10 qualifying jobs (see CLAUDE.md rule 13).
- **Filters:**
  - US-eligible only, from the location or, when it names no place, from context clues (see [US eligibility](#us-eligibility)),
  - Remote or Hybrid only,
  - tech roles only (non-computer engineering and non-technical roles are excluded),
  - jobs with a real description only.
- **Results:**
  - keyword relevance with synonyms and whole-word matching,
  - no total cap: 25 per page, with more loaded on demand,
  - a "posted within" filter (default 30 days) with near-limit flags,
  - repost detection backed by a persistent posting history.
- **Batches:** boards are read a batch at a time and only when needed:
  - one Himalayas page,
  - one Jobicy industry,
  - one We Work Remotely category feed.

  The first search reads one batch per board; asking for a page past the loaded jobs reads the next batch from boards that have more.
- **Caching:** SQLite caches each board batch per its TTL and each search's loaded state for 15 minutes. The cache is cleared on startup and by `POST /api/cache/clear`.

## US eligibility

A job is kept only if it is judged open to the United States. The rule lives in `internal/domain/usonly.go` (`IsUSJob`). When clues conflict, the job is excluded.

**1. A location that names a place decides on its own.** The description is not read. It counts as US when it has any of:

- "US", "USA", "U.S.", "United States", "America(s)" or "North America" ("Latin", "South" and "Central America" don't count),
- a full state name or "District of Columbia",
- a state code after a comma ("Austin, TX"),
- a state code standing alone ("TX", "Remote - NY"), except codes that are also country codes, such as CA, IN, DE, CO and IL,
- a major US city, "SF", "Bay Area", "Silicon Valley", "Stateside", "CONUS" or "lower 48".

A list of places counts if any of them is in the US ("Canada, USA", "London, SF").

**2. A location that names no place lets the title and description decide.** That means an empty location, or only words such as "Remote", "Hybrid", "Worldwide" or "Anywhere in the World". Without a clue the job is excluded. Any one of these is enough:

- "US", "USA" or "United States" in the title,
- a `Location:` line naming a US place,
- travel within the (continental) US, or CONUS travel,
- US citizenship or US person required, or ITAR / TS/SCI requirements,
- authorization or eligibility to work in the US,
- a statement that the role or candidate must be in the US, or "remote within the US", "Remote (US)" and similar.

A `Headquarters:` line naming the US (We Work Remotely adds one) is not enough alone. It counts only beside another US signal: a 401(k), W-2, E-Verify, US employees, holidays or benefits, or a US time zone. Those signals never count without it.

**What doesn't count:** a statement in the list above is ignored when its sentence is about pay or salary, or negates it ("you don't need to be in the US"). A privacy notice naming another country doesn't exclude a job.

**Always excluded at step 2:**

- the title, the first line, a `Location:` line or a residency statement names a place outside the US and not the US,
- the posting says it hires applicants outside the US, or worldwide.

The location box narrows results afterwards: a Remote job found by clue matches any state, while a Hybrid one matches none.

**Known limits.** These are text patterns, so some US jobs are still missed (for example, a US headquarters with no second signal). The foreign-place check uses a fixed list. A state code after a comma is read as a US state even where it is a country code, so "Toronto, CA" or "Berlin, DE" pass, as does "US$" in a location.

## Screenshot

The status page at `/status`:

![Status page](docs/screenshots/status.png)

## Requirements

- Go, at the version in `go.mod` (`brew install go`)

## Run

This service has no job search page of its own; the web interface is [`job-board-frontend`](https://github.com/protometheus/job-board-frontend). To run the whole app, run `npm run services:start` in `job-board-frontend`, which builds and starts this service too (from `../job-board-backend`, or `BACKEND_DIR`). See that repo's README for setup.

To run this service alone:

```bash
go run ./cmd/jobboard        # → http://127.0.0.1:8080  (status page: http://127.0.0.1:8080/status)
```

Configuration comes from environment variables, all optional:

| Variable | Default | Meaning |
|---|---|---|
| `HOST` | `127.0.0.1` | Bind address. Keep it on localhost. |
| `PORT` | `8080` | Port |
| `DATA_DIR` | `data` | Holds `cache.db` (cache + posting history) |
| `ALLOWED_ORIGINS` | `http://127.0.0.1:3000,http://localhost:3000,chrome-extension://hplmfekkgbifcdnghiplkfjbafalnegb` | The web app's and the Chrome extension's origins, allowed to make POST requests |
| `BOARDS_PAGE_SIZE` | `25` | Jobs per page (5–100) |
| `REVIEW_MODE` | `rules` | `llm` makes `POST /api/resume/review` use a local Ollama model, and the rules if it is unreachable (suggestions then have `rule: "model"`) |
| `OLLAMA_URL` | `http://127.0.0.1:11434` | Local Ollama; only loopback URLs are accepted, anything else is replaced by the default |
| `OLLAMA_MODEL` | `qwen3:4b` | Model used for the review (`ollama pull qwen3:4b`); text over 20 KB uses the rules |

## API

| Method | Path | Description |
|---|---|---|
| GET | `/api/boards` | The boards: `{ boards: [{ id, name, homepage }] }` |
| GET | `/api/boards/search` | Query: `q`, `location`, `sources` (comma-separated board ids, required), `sort` (`relevance`/`newest`/`title`/`company`/`match`; `match` puts the best resume matches first, unscored jobs last, and keeps relevance order without a resume), `page`, `maxAge` (`1`/`3`/`7`/`14`/`30`/`90`/`any`, default `30`). Returns `{ count, jobs, total, page, pageSize, hasMore, sort, maxAge, nearMaxCount, sources, cached, searchedAt }`. `total` counts the jobs loaded so far; `hasMore` is true while more are loaded or a board has more batches. Optional filters, applied after the cache: `remote` (`any`/`full`, `full` leaves out Hybrid), `salary` (`any`/`listed`), `level` (comma-separated `junior`/`mid`/`senior`/`staff`, from the title; no level word counts as `mid`), `exclude` (comma-separated company names, at most 20 of 80 characters, case-insensitive). Requesting a page past the loaded jobs fetches more (at most 3 batches per board per request). Each job has `url` (the posting on its board), `applyUrl` (a direct application link when the posting has one, else the board's apply page or the posting), `ageDays`, `nearMaxAge`, `repostCount`, `lastRepostedAt` and `match` (`{ score, matched, missing, required, preferred, level, yearsRequired, related }`, score 0–100 against the saved resume; `null` when there is no resume or the job names fewer than 2 known skills). The score weighs skills by where the job names them: title and tags most, then a required section (Requirements, Qualifications, What you'll need, Must have), unlabeled text, then nice-to-have sections (Preferred, Bonus, Pluses); About us, Benefits, Perks, Our stack and equal-opportunity text are ignored, and a description without such headings is weighed as unlabeled. `required` and `preferred` list the job skills named in required sections and only as nice-to-have. `level` is the title's level against the resume's seniority (`match`, `above` = the job is more senior, `below`, or `""` when either is unknown); a gap of two levels or more costs 10 points. `yearsRequired` is the "N+ years" in a required section (`0` when none); it is informational and doesn't change the score. Partial credit: a skill the resume implies counts as its own and is `matched` (Next.js → React, TypeScript → JavaScript, Express → Node.js, Django/Flask/FastAPI → Python, Spring → Java, Rails → Ruby, SwiftUI → Swift); a missing skill earns half its weight when the resume has a close substitute (PostgreSQL/MySQL, AWS/GCP/Azure, React/Vue/Angular/Svelte, Jenkins/GitHub Actions, Kafka/RabbitMQ, Snowflake/BigQuery, Tableau/Power BI, PyTorch/TensorFlow, Cypress/Selenium/Playwright), stays in `missing`, and is listed in `related` as `{ skill, via }` (`[]` when none). Each resume skill's credit is also scaled by its `strength`: `strong` (used in Experience or Projects) 1, `normal` (only listed, or added by hand) 1, `weak` (only after "familiar with", "exposure to", "basic knowledge of", "learning") 0.6. |
| GET | `/api/resume` | The saved resume interpretation: `{ filename, uploadedAt, stale, skills: [{ name, category, mentions, strength }], categories, roles, yearsExperience, seniority, ats, parsedText }`. `ats` is the ATS readability report: `{ score (0–100), format, checks: [{ id, title, status: pass/warn/fail, detail }], sections: [{ name, found }], contact: [{ label, found, value }], stats: { words, lines, bullets, dateRanges, quantified, pages } }`. Contact `value`s and `parsedText` (the text as an ATS would read it) are filled only in the `PUT` response; they are never stored, so `GET` returns `""` and `null`. `strength` is `strong`, `normal` or `weak` (see the `match` field of the search; absent in profiles read by older rules). `stale` means it was read by older rules (re-upload to refresh). 404 when none. The saved resume is deleted whenever the service restarts. |
| PUT | `/api/resume` | Upload a resume: JSON `{ filename, contentBase64, targetRole? }` (`.pdf`, `.docx`, `.txt` or `.md`, at most 10 MB; 413 when larger); needs an allowed `Origin`. Interprets it, saves **only the interpretation** (never the file or its text), and returns it as `GET` does, plus the one-time `parsedText` and contact values. `targetRole` is an optional job title (at most 100 characters; 400 otherwise); when given, the response's `target` is `{ title, recognized, roles, seniority, score (0–100), requirements: [{ label, kind: title/core/seniority/wording/common, met, have, options }], suggestions: [{ priority: high/medium/low, title, detail }] }`, also saved and returned by `GET` (else `null`). 415 for other file types, 422 when unreadable (including encrypted or image-only PDFs) or no skills are recognized. |
| PUT | `/api/resume/target` | Change the target job without re-uploading: JSON `{ targetRole }` (at most 100 characters; 400 otherwise; `""` clears it); needs an allowed `Origin`. Scores the saved interpretation against the title and returns the resume as `GET` does, with the new `target`. 404 when no resume is saved. |
| PUT | `/api/resume/skills` | Correct the saved skills: JSON `{ add?, remove? }`, catalog names (case-insensitive, at most 50 each; 400 for an unknown name or an edit that would leave no skills, and nothing changes); needs an allowed `Origin`. Added skills count one mention at `normal` strength. Re-runs the ATS report's skill-dependent `keywords` check and its `score` (the other checks read the resume text, which isn't stored) and rescores the `target` fit if there is one, and returns the resume as `GET` does. 404 when none |
| GET | `/api/titles` | Job-title suggestions for autocomplete: `{ titles: [string] }`. Query: `q` (case-insensitive, trimmed, at most 100 characters; empty returns the most common titles) and `limit` (`1`–`20`, default `8`; 400 otherwise). Titles come from a curated catalog of common tech titles (`domain/titles.go`) with generated Senior / Lead / Staff / Junior / Principal variants; titles starting with `q` rank first, then those with `q` at a word start, then those where every word of `q` starts a title word, then any substring match, each in catalog (popularity) order. Every title names a role the target fit recognizes. |
| GET | `/api/skills` | The skill catalog: `{ skills: [{ name, category }], categories }` |
| POST | `/api/resume/review` | Review resume text, statelessly: JSON `{ text, targetRole?, dismissed? }` (`application/json` only, body at most 256 KB; 413 when larger, 415 for other types, 400 for a `targetRole` over 100 characters or more than 2000 `dismissed` ids); needs an allowed `Origin`. Nothing is stored or logged. Returns `{ suggestions: [{ id, rule, title, detail, start, end, original, replacement }], score (0–100) }`, ordered by position. `start`/`end` count UTF-16 code units (JavaScript string indexes), so `text.slice(start, end) === original`. `replacement` is the text to put there (`""` deletes the span), or `null` when the suggestion only flags a spot. `id` is stable across rescans of the same text; ids listed in `dismissed` are left out. `rule` is `weak-opener`, `wordy`, `first-person`, `filler`, `date-format`, `spacing`, `no-numbers` (flag only) or `target-skill` (needs `targetRole`: a skill the role asks for that the text lacks; anchored on the last bullet of the Experience section, with a `replacement` that keeps that bullet and adds an example bullet after it, its `[bracketed]` parts for the user to fill in; with no bullet in the text it is flag only, on the Skills line). |
| DELETE | `/api/resume` | Delete the saved interpretation. JSON body `{}`; needs an allowed `Origin`. Returns `{ deleted }` |
| POST | `/api/cache/clear` | Empty the result cache. JSON body `{}`; needs an allowed `Origin`. Returns `{ cleared }` |
| GET | `/api/status` | Health and activity: `status` (`ok` / `degraded` when a board's last fetch failed / `down` when storage is unavailable), `version`, `startedAt`, `uptimeSeconds`, `storage` (`ok`, `cacheEntries`, `historyPostings`), `searches` (`total`, `cached`, `lastAt`), `summary` and per-board `boards` (`state` `ok`/`failing`/`idle`, `fetches`, `failures`, `lastFetchAt`, `lastSuccessAt`, `lastJobCount`, `lastError`). HTTP 503 when down. Board errors are short, generic descriptions ("HTTP 404", "Timed out"); details stay in the log. |
| GET | `/status` | **Status page** (HTML): live view of `/api/status` with a heartbeat, ticking uptime, response time and a per-board table. `/` redirects here. |
| GET | `/healthz` | Liveness check (`{ status: "ok" }`) |

Requests must use `127.0.0.1:<port>` or `localhost:<port>` as the `Host`.

## Architecture

The service follows clean architecture. Dependencies point inward only, and `internal/architecture_test.go` enforces that:

```
cmd/jobboard          composition root (wiring)
internal/adapter      httpapi · boards (5 providers, batched) · storage/sqlite · resumetext
internal/usecase      BoardSearch + ports (JobSource, Cache, PostingHistory, Clock)
internal/domain       Job, Board + policies (US-only, tech roles, relevance, reposts, age)
internal/config       environment → Config
```

See [CLAUDE.md](./CLAUDE.md) for the rules.

## Deploy (Cloud Run, private)

Pushes to `main` run `.github/workflows/deploy.yml`: build and test, then (only if all pass) build the Docker image (`scripts/docker-build.sh`) and deploy it to a private Cloud Run service. One-time setup: `scripts/gcp-bootstrap.sh`; run it again after the first deploy. Set `ALLOWED_HOSTS` to the service's run.app host (the workflow does).

Resume review uses a model on Cloud Run too: the deploy runs an `ollama/ollama` sidecar container beside the service (same instance, loopback only) with `REVIEW_MODE=llm`, falling back to the rules if the model is slow or down. The model's weights (`GCP_OLLAMA_MODEL`, default `qwen3:4b`) live in a private Cloud Storage bucket (`GCP_MODEL_BUCKET`) mounted read-only. `scripts/gcp-bootstrap.sh` creates the bucket and the variables plus a $1 budget alert; then run `scripts/gcp-model-sync.sh` once to upload the model (and again to change it). On CPU a review takes about 2 minutes, and the free tier covers roughly 240 reviews a month (about $0.02 each after that).

The workflow also sets `ALLOWED_ORIGINS` (the defaults plus `http://localhost:3100` and `http://127.0.0.1:3100`, the origin of the authenticated tunnel the deployed web app is reached through), so its POST requests pass the CSRF check.

## Testing

```bash
gofmt -l . && go vet ./... && go test -race ./...     # everything hermetic: unit, goldens, corpus
LIVE_BASE_URL=http://127.0.0.1:8080 go test -tags integration -count=1 ./test/integration/...   # a running service
scripts/live-test.sh                                    # the deployed Cloud Run service
```

CI runs the first line on every PR (including drafts) and on merges to `main`, and posts a summary comment on the PR. `.github/workflows/claude-review.yml` also reviews every new PR with Claude (needs the `CLAUDE_CODE_OAUTH_TOKEN` repo secret).

### Test layers

| Layer | What it checks | Where | Runs in `go test ./...` |
| --- | --- | --- | --- |
| Unit | One package's rules and edge cases, with in-memory fakes and `:memory:` SQLite | `*_test.go` beside the code; `internal/architecture_test.go` enforces the dependency rule | yes |
| HTTP contract goldens | The JSON of every route and the key 400/403/404/415/422 errors, through the real handler, use cases and SQLite, with fixture boards and a fixed clock | `internal/adapter/httpapi/golden_test.go`, `golden_fixtures_test.go`; files in `internal/adapter/httpapi/testdata/golden/http_*.json` | yes |
| Policy corpus | US-only, remote, tech role, description, relevance order, location match and repost clusters from a table of made-up postings | `internal/domain/regression_test.go`; data in `internal/domain/testdata/regression_jobs.json` | yes |
| Resume corpus | How made-up resumes are interpreted, their ATS report, review suggestions and score, target fit and match score against the corpus jobs | same test; golden `internal/domain/testdata/golden/resume_corpus.json` | yes |
| Board mapping goldens | Each board's recorded response (made-up jobs in the board's real shape) mapped to `domain.Job` | `internal/adapter/boards/mapping_golden_test.go`; inputs in `internal/adapter/boards/testdata/`, goldens in `testdata/golden/mapping_*.json` | yes |
| Integration | The public contract of a running service over plain `net/http`: health, status page, boards, a real search, titles, Origin and content-type rejections, the full resume flow with a generated `.docx`, resume review, cache clear | `test/integration/` (build tag `integration`) | no: skipped unless `LIVE_BASE_URL` is set, and excluded without the tag |

Goldens and the corpus are hermetic: made-up data only, no network, no wall clock. A difference fails the test and prints both versions. Regenerate after an intended change, then review the diff like code:

```bash
go test ./internal/adapter/httpapi ./internal/domain ./internal/adapter/boards -run 'Golden|Corpus' -update
```

The shared helper is `internal/golden` (`-update` is its only flag). The corpus expectations in `regression_jobs.json` (`usOnly`, `remote`, `tech`, `relevance`, `locations`, `reposts`) are written by hand and are never regenerated.

### Integration and the post-deploy suite

`test/integration` reads `LIVE_BASE_URL` (required; otherwise every test skips) and `LIVE_ID_TOKEN` (optional bearer token for Cloud Run IAM). It imports nothing from the service. Against a local service, start `go run ./cmd/jobboard` and set `LIVE_BASE_URL=http://127.0.0.1:8080`; the suite sends the Chrome extension's origin, which the default `ALLOWED_ORIGINS` allows. The suite changes state: it uploads and deletes a made-up resume and clears the search cache. The search test needs outbound network access from the service and passes if at least one board answers.

`scripts/live-test.sh` resolves the Cloud Run URL, mints an identity token for the invoker account (`GCP_INVOKER_SA`, default `job-board-invoker@PROJECT.iam.gserviceaccount.com`) and runs the suite. The deploy workflow runs it after the deploy when the repo variable `GCP_LIVE_TESTS` is `1`; the deploy account needs `roles/iam.serviceAccountTokenCreator` on the invoker account. Run `scripts/gcp-bootstrap.sh` once after pulling this change: it grants that role and sets `GCP_LIVE_TESTS=1`. Set the variable to anything else to turn the step off.

### Coverage and known gaps

| Area | Unit | Golden or corpus | Integration |
| --- | --- | --- | --- |
| `GET /healthz`, `/api/boards`, `/api/status`, `/status`, `/api/titles`, `/api/skills` | yes | golden (`/api/skills` trimmed to its size and first entries) | healthz, status, boards, titles |
| `GET /api/boards/search` (query, location, sort, paging, maxAge, remote, salary, level, exclude) | yes | golden | one real search |
| `POST /api/cache/clear` | yes | golden | yes |
| `PUT /api/resume`, `/target`, `/skills`, `GET`, `DELETE /api/resume` | yes | golden, plus the resume corpus | full flow with a `.docx` |
| `POST /api/resume/review` | yes | golden (rules reviewer) | yes (model or rules) |
| Origin, Host and content-type guards | yes | golden error shapes | Origin and content type (Host is fixed by the deployment) |
| US-only, remote, tech, description, relevance, location, repost policies | yes (US clues: `internal/domain/usonly_test.go`) | corpus | no |
| Resume interpretation, ATS, review rules, target fit, job match | yes | resume corpus | no |
| Boards: remoteok, himalayas, jobicy, weworkremotely, hackernews | yes | mapping goldens (first batch only) | via the search |

Known gaps: `.pdf` extraction is covered by `resumetext` unit tests only (the goldens and integration suite upload `.txt` and `.docx`); goldens use the rules reviewer, not the Ollama model (the Ollama adapter has unit tests against a fake server, and the live suite accepts either output); board mapping goldens read one batch per board and never hit the real boards in CI; the search integration test checks shape and policy invariants, not exact jobs; the US context clues are tested with made-up text, not against live postings.
