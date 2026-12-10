# CLAUDE.md

Guidance for Claude (and humans) working in this repository.

## What this service is

`job-board-backend` is the **Job Boards API**: a local-only Go service that searches public job boards and returns **US-eligible, remote-friendly tech jobs with descriptions**. Results have no total cap: boards are read in batches as the user loads more (25 per page), filtered by age, ranked by relevance, and marked when a job has been reposted. The web app in the `job-board-frontend` repo is its only client: its Express server proxies `/api/*` to this service on `127.0.0.1`.

`GET /api/status` reports health and activity (`usecase/status.go`, with fetch and search tracking in `usecase/activity.go`); the service's own **status page** at `/status` shows it (`adapter/httpapi/page.go` + `web/`; `/` redirects there). Status data stays generic: board errors are short categories ("HTTP 404", "Timed out"), never raw error messages, URLs or stack traces.

Commands:
- `go run ./cmd/jobboard` starts the service on `http://127.0.0.1:8080`. Its status page is at `http://127.0.0.1:8080/status`.
- `go test ./...` runs the tests.
- `gofmt -l .` and `go vet ./...` are the static checks.

**Go version:** `go.mod` is the single source of truth, and CI reads it. Change it only on request.

## Clean architecture

The code is organized in layers. **Dependencies point inward only**:

```
cmd/jobboard            composition root: builds adapters, wires them into use cases, starts the server
internal/adapter/...    HTTP API, job board clients, SQLite storage (implement the ports)
internal/usecase        application logic + the ports (interfaces) it needs
internal/domain         entities and pure business policies
internal/config         environment → validated Config
```

| Layer | May import | Must never import |
|---|---|---|
| `domain` | standard library only (no I/O packages) | any other internal package; `net/http`, `database/sql`, `os`, `encoding/xml` |
| `usecase` | `domain` | adapters, `config`, `cmd`; any I/O package (`net/http`, `database/sql`, `os`) |
| `adapter/*` | `usecase`, `domain` | other adapters, `cmd` |
| `config` | standard library | anything internal |
| `cmd/jobboard` | everything | — (nothing imports `cmd`) |

`internal/architecture_test.go` enforces this table. If it fails, fix the dependency direction; don't loosen the test.

### Rules

1. **The domain is pure.** Entities (`Job`, `Board`, `RankedJob`) and policies (US eligibility, remote-friendliness, tech roles, relevance, reposts, age) are plain functions over values. No I/O, no clocks (pass `now` in), no logging, no framework types. Every policy is unit-testable with literals.
2. **Each business rule lives in exactly one place:**
   - US-only eligibility: `domain/usonly.go`
   - Tech-only roles: `domain/techroles.go`
   - Keyword matching and scoring: `domain/relevance.go`
   - Repost identity and clustering: `domain/reposts.go`
   - Remote-friendly and location narrowing: `domain/remote.go`
   - Age window: `domain/age.go`
   - Result filters (fully remote, salary listed, level, excluded companies): `domain/filters.go`
   - Skill catalog (shared by resumes and jobs): `domain/skills.go`, matched by `domain/skillmatch.go`
   - Resume interpretation: `domain/resume.go` (bump `InterpreterVersion` when it or the catalog changes); user corrections to its skills: `domain/skilledit.go`
   - Resume-to-job match score: `domain/match.go`
   - ATS readability report: `domain/ats.go` (checks and score), parsed by `domain/atsparse.go`, layout checks in `domain/atslayout.go`
   - Target-role fit (resume vs a job title): `domain/targetfit.go`, reading the saved role wording from `domain/wording.go`, with role profiles in `domain/roleprofiles.go` and advice in `domain/targetadvice.go`
   - Job-title suggestions (autocomplete catalog, ranking): `domain/titles.go`, whose titles all name roles the target fit recognizes

   Never re-implement or "tweak" a policy in an adapter or handler.
3. **Use cases orchestrate; they don't do I/O.** `usecase.BoardSearch` fetches through the `JobSource` port, caches through `Cache`, records through `PostingHistory`, and reads time through `Clock`. All of these are interfaces declared in `usecase/ports.go`, by the consumer.
4. **Adapters implement ports and translate; they decide nothing.**
   - **Board providers** (`adapter/boards`) fetch, sanitize and map records into `domain.Job`. They don't filter or rank.
   - **The SQLite adapter** (`adapter/storage/sqlite`) stores data.
   - **The HTTP adapter** (`adapter/httpapi`) validates input, calls the use case and presents DTOs.
5. **DTOs at the boundary.** Domain types never go straight onto the wire: `httpapi/presenter.go` maps them to response DTOs, so internal fields like `SearchText` never leak, and JSON shapes can change without touching the domain. Request parsing likewise produces `usecase.SearchParams`, never domain types.
6. **One composition root.** Only `cmd/jobboard/main.go` constructs concrete adapters (HTTP client, SQLite, providers) and injects them. No package-level singletons, no `init()` side effects beyond compiling regexes and building lookup tables, and no globals holding state.
7. **Configuration is read once.** Only `internal/config` reads environment variables. Everything else receives values through constructors.
8. **Dependency injection and testability.** Constructors take their dependencies (`NewBoardSearch(BoardSearchDeps{...})`, `NewHandler(Deps{...})`). Tests use in-memory fakes for ports and `:memory:` SQLite. A use case test must never need the network or a real database.
9. **Context and errors.**
   - Every I/O path takes a `context.Context` as its first parameter and respects cancellation.
   - Wrap errors with context (`fmt.Errorf("decoding %s: %w", ...)`).
   - Compare with `errors.Is` / `errors.As`. Sentinel errors such as `usecase.ErrNoValidSources` belong to the layer that defines the meaning.
   - Handlers map errors to HTTP status codes.
10. **Interfaces are small and owned by the consumer.** Define an interface where it's used (`httpapi.BoardSearcher`, `usecase.JobSource`), with only the methods that consumer needs. Don't export interfaces "just in case".
11. **Concurrency is explicit and bounded.** Board fetches run in parallel goroutines joined with a `sync.WaitGroup`. Concurrent requests for the same cached key share one fetch (`usecase/memo.go`). Shared state is guarded by a mutex or confined to one goroutine. `go test -race` must pass.
12. **Small packages and files.** Keep files under about 250 lines and functions short. Split by responsibility, not by type. No dead code, no commented-out code, no placeholder variables.
13. **Adding a job board:**
    - write a constructor in `adapter/boards` (`api_boards.go` for JSON APIs, `rss_boards.go` with `rssBoard()` for RSS),
    - list it in `boards.All`,
    - add its host to `AllowedHosts`,
    - add a fixture test (the allowlist test checks request hosts automatically).

    **Board criteria.** Only list a board that is all of these:
    - **public:** no key or account,
    - **safe and reputable:** a well-known board, with an official JSON API or RSS feed; never scrape, follow redirects or load scripts,
    - **clear:** each job has a location or an explicit US-eligibility statement, plus a posting date (no gated, partial or confusing listings),
    - **tangible:** it regularly yields **at least 10** US-eligible, remote, tech jobs with descriptions (measure with no keywords and `maxAge=any`).

    Remove a board that stops meeting these. Bump a provider's `version` when its query or mapping changes.
    - **Batches:** a board that pages or has several feeds reads one per batch (`paged`, `indexed`). A single-response board uses `single`. Never read every page in one batch.
14. **Batches, cache, then shape.**
    - A search is built incrementally (`usecase/batches.go`). The first request reads one batch per board; a page past the loaded jobs reads the next batch only from boards with more, at most `maxRoundsPerRequest` rounds per request.
    - The search state (loaded segments and board cursors) is cached. The age window, result filters, sort and page are applied after the cache, so they never refetch.
    - Each round of batches is one segment, sorted only within itself, so jobs already shown never move. Requests for the same search are serialized (`keyedLocks`).
    - No total cap on jobs or boards.
    - Bump `searchCacheVersion` when cached filtering, ranking or the stored shape changes.
    - The cache is cleared on every start and by `POST /api/cache/clear`.
    - The posting history is separate: it persists across restarts and Refresh, and keeps 180 days.
    - Resume match scores are computed per returned page, after the cache, so uploading a resume never refetches. The `match` sort scores each segment before sorting it, since it needs every score.
15. **Minimal dependencies.** Prefer the standard library (`net/http`, `encoding/json`, `encoding/xml`, `log/slog`, `database/sql`). The only third-party modules are `modernc.org/sqlite`, a pure-Go driver chosen to avoid cgo, and `github.com/ledongthuc/pdf` (BSD-3, pure Go, no dependencies) for PDF resume text: PDF fonts, encodings and object streams are too involved to parse reliably by hand. Justify any new module in its PR, pin an exact version at least two weeks old, and run `go mod tidy`.
16. **Resumes are personal data.**
    - Store only the interpretation (`resume` table, one row), including the ATS report's findings and the role wording (`domain/wording.go`: role families named and short job-title phrases, so `PUT /api/resume/target` can rescore without the text); never the file, its text or contact values, and never log resume content. The parsed text and contact values (`domain.ATSView`) go out once, in the `PUT /api/resume` response.
    - The saved resume is deleted on every start, like the cache (`cmd/jobboard/main.go`); `POST /api/cache/clear` leaves it alone.
    - Extraction (`adapter/resumetext`) caps unpacked sizes: `.docx` with the standard library; `.pdf` through `ledongthuc/pdf`, at most 30 pages, each page's decoded content measured through a capped reader first, panics recovered.
    - Resume data never leaves the machine: no outbound requests with it.

## Testing defaults

These are the user's settings for this project. Change them only when the user asks.

- **Run tests automatically after changes: no.** Don't run the suite after each edit, before committing, or before opening a PR. Run tests only when:
  - the user invokes `/run-tests` (`.claude/skills/run-tests/`),
  - the user explicitly asks, or
  - a change is **large** (next rule).
- **Large changes: invoke the `run-tests` skill once, when the change is finished.** Run it after the last edit and before reporting the work as done, committing or opening a PR. Measure the whole change against GitHub's `main` (`git fetch -q origin main`, then `git diff --numstat origin/main...HEAD` and `git diff --numstat`). A change is large if **any** of these is true:
  1. it changes **3 or more Go files** outside `_test.go`;
  2. it adds or changes **150 or more lines** of non-test Go code;
  3. it touches `internal/domain/`, `internal/usecase/`, `adapter/httpapi/`, `adapter/boards/client.go`, `adapter/boards/normalize.go`, `adapter/storage/` or `cmd/`;
  4. it adds or removes a job board, or changes `go.mod` / `go.sum` or `.github/workflows/`;
  5. it moves or renames packages or files.

  Everything else counts as small and gets no test run: docs only, comments, or a fix of about 30 lines or fewer in one non-core file.
- **Still write tests.** New behavior gets a test, even when the tests aren't run.
- **CI runs gofmt, vet and `go test -race` on every PR and merge.** Report CI results when you open or merge a PR.

## Shipping changes

**Standing instruction from the user:** when the user requests a change that needs no further input from them, get it merged with the **`pr-shipper`** agent (`.claude/agents/pr-shipper.md`), running in the background.

1. Make the edits on a new branch from `origin/main` (`feat/…`, `fix/…`, `docs/…`), then commit them with the attribution line.
2. Switch the checkout back to `git checkout -q main`, so the running app and the next change both start from `main`.
3. Start `pr-shipper` in the background. Give it the repo, the branch, a short summary of the request, and any PR it must wait for. It runs every remaining step: tests if the change is large, the review and its must-fix findings, the PR, CI, and the merge.
4. Start the other agents yourself, since `pr-shipper` can't:
   - `contract-sync` if the API contract changed,
   - `token-audit` once a large change's PR is open.
5. Tell the user in a line what's shipping. Report the PR and the merge when the agent finishes.

- **Ask first instead of shipping** when the change needs the user's input: an unclear choice, deleting data, a new dependency, or anything outward-facing beyond these repos.
- **One branch and one `pr-shipper` per repo.** A change that spans both repos names its depends-on PR, and the side that adds merges first.

## Reviews

- **Invoke the `review-pr` skill (`.claude/skills/review-pr/`) on every change, once it's finished.** Run it after the last edit and before committing, opening a PR, or reporting the work as done.
- **Order:** edits → `run-tests` if large → `review-pr` → commit / PR → merge. For requested changes, `pr-shipper` runs every step after the edits (see **Shipping changes**).
- **Every PR is also reviewed in CI.** `.github/workflows/claude-review.yml` runs `review-pr` when a PR is opened, reopened or marked ready for review (or by hand from the Actions tab), in report-only mode: it posts the summary comment and the inline highlights, and never edits, pushes, approves or merges. It needs the repo secret `CLAUDE_CODE_OAUTH_TOKEN` (from `claude setup-token`); without it the job skips with a notice.
- **If a PR exists,** the review is posted on it as one comment (marker `<!-- claude-review -->`), which later reviews update in place.
- **The review itself never merges.** Merging happens through `pr-shipper` for changes the user requested (a standing instruction), or when the user asks.

## Cross-repo changes

When a finished change here alters the API contract with `job-board-frontend`, start the **`contract-sync`** agent (`.claude/agents/contract-sync.md`) **in the background**. That covers a route, method, parameter, request body, response field, status code or error shape.

- Give it the source repo, the branch or PR number, and what changed.
- It makes the matching change in `job-board-frontend` in its own worktree, tests and reviews it under that repo's rules, and opens the PR.
- It merges the PR once CI passes, the review has no must-fix findings, and the merge order allows it. The side that adds merges first.
- It never merges the source PR unless the user asked for that.
- Changes that don't touch the contract need no agent.

## Security rules

1. **Local-only.**
   - The service binds to `127.0.0.1` by default. Don't change the default to `0.0.0.0`.
   - `httpapi.localOnly` guards every route:
     - **Host check:** the `Host` header must be `127.0.0.1:<port>` or `localhost:<port>`. This blocks DNS rebinding.
     - **Origin check:** every non-GET request needs an `Origin` from `ALLOWED_ORIGINS` (the web app; the proxy forwards it). This blocks CSRF.
   - State-changing endpoints accept only `application/json`.
   - Never add CORS headers, and never let a GET request change state.
2. **Outbound requests: fixed allowlist only (no SSRF).**
   - All board traffic goes through `boards.Client`: HTTPS to `AllowedHosts` only, no redirects, a timeout, a response-size cap, and a generic User-Agent.
   - Never build an outbound host from user input.
   - Never send personal data to a job board.
3. **Treat all third-party data as untrusted.**
   - Every record passes through `newJob`: text is stripped of tags and entity-decoded, descriptions become plain text via `htmlToText` (scripts and styles removed), and only `https:` URLs are kept.
   - The API responds with JSON only, under `Content-Security-Policy: default-src 'none'` and `nosniff`.
   - **The status page is the one exception.** It's static HTML, CSS and JS embedded in the binary (`adapter/httpapi/web/`), with no server-side templates.
     - It reads only `/api/status` from its own origin.
     - Its CSP (`pageCSP`) allows scripts, styles and API calls from `'self'` only. Never add inline scripts, inline styles or `unsafe-inline`.
     - It renders with `textContent` / `createElement` only; never use `innerHTML`.
     - It's read-only: it makes no requests that change state.
4. **Validate input at the boundary.**
   - Query parameters must appear once, are trimmed and length-capped.
   - `sources`, `sort` and `maxAge` come from allowlists, and `page` matches `^[1-9][0-9]{0,3}$`.
   - Request bodies are capped at 10 KB. The one exception is `PUT /api/resume` (14 MB, for a base64 file of at most 10 MB).
5. **SQL safety.**
   - Only parameterized statements in `adapter/storage/sqlite`. Never build SQL with string formatting.
   - The database file is mode `0600` and its directory `0700`.
6. **Generic errors to clients.** Log details server-side with `slog`, and return generic messages. One failing board reports "Unavailable right now" and never fails the whole search. Panics are recovered and returned as a 500.
7. **No secrets.** No credentials are needed anywhere. `.env` files and `data/` are gitignored. Check `git status` before committing.
8. **Respect each job board's terms.**
   - Credit the board by name and link to the original posting (Remote OK and Jobicy require this).
   - No board logos (Remote OK's is trademarked).
   - Keep each provider's TTL.
   - Use the boards' APIs and feeds; never scrape individual job pages.
9. **Server hardening.**
   - Keep the `http.Server` read, write and idle timeouts, and graceful shutdown on SIGINT/SIGTERM.
   - Don't use `http.ListenAndServe` without timeouts.
10. **CI least privilege.** The workflow defaults to `contents: read`, and only the comment job gets `pull-requests: write` (fork PRs are skipped). Never add secrets, and never use `pull_request_target`. **The one exception** is `claude-review.yml`: it reads the `CLAUDE_CODE_OAUTH_TOKEN` secret, gets `pull-requests: write`, runs on `pull_request` only (never `pull_request_target`), skips fork PRs, limits Claude to read-only tools plus `gh` commenting, and pins `anthropics/claude-code-action` by commit.

## Token efficiency

Maintained by the **`token-audit`** agent (`.claude/agents/token-audit.md`). Start it in the background once a **large** change is finished and its PR is open. It measures the session with `job-board-frontend/.claude/scripts/token_usage.py` and refines these rules. These rules make work cheaper; they never skip tests, reviews or safety checks.

1. **Batch:** make independent tool calls in one response and combine shell steps into one command. Every turn re-reads the whole context: the first audit measured 640 turns averaging about 720k context, roughly 457M cache-read tokens against 1.4M output.
2. **One feature per session:** start a fresh session, or `/compact`, between unrelated features or PRs. Don't carry one session across many. Start it in the repo folder, not `~/Documents/repos`: from the parent folder the `pr-shipper`, `contract-sync` and `token-audit` agent types aren't registered. (The ten-PR session, backend #21-#25 and web #34-#38: 322 turns, context growing from about 140k to 325k per turn with no compaction, 67.5M cache-read tokens; a fresh session per feature would have saved about 25M.) Inline work by a long-lived coordinator pays its whole context every turn: the web #48-#54 session ran 156 turns at about 164k average (peak 225k), 25.3M cache-read tokens, more than any subagent (1.8-9.8M), mostly on small docs, script and UI PRs done inline. After a batch of subagents, `/compact` or start a fresh session before inline work; hand any PR of more than about 10 turns to a fresh subagent (about 2M) rather than doing it inline at 160k+ per turn.
3. **Settle ownership before building:**
   - The service's own UI, health and internals go in `job-board-backend`.
   - The job search UI and the proxy go in `job-board-frontend`.
   - If it's still unclear, ask once. (The status page was built in the web app, then moved: a whole PR thrown away.)
4. **Read once, in excerpts:** never re-read a file already in context (the first audit found the README read 6 times and CLAUDE.md 3 times), and never `cat` several files at once. Use line ranges (`sed -n 'a,bp'`) or `grep -n` anchors, then edit by line or with Edit. This binds agents too: read a skill's or agent's steps with `grep -n`/`sed -n`, not `cat a.md b.md | head -150`, and read `CLAUDE.md` by section, not `cat CLAUDE.md` (all seven agents of the web #40-#46 series did; about 4.5k tokens each, then carried every later turn). Run `grep -n '^## ' CLAUDE.md` first and `sed -n` only the Testing, Reviews and Token sections plus the one you need; the #48-#54 agents still read `sed -n 1,125p` (4-7k tokens) and one read it in both repos.
5. **Filter output:**
   - Tests: summary lines only (`| tail` or `| grep` for pass/fail counts).
   - `git diff --stat` before any full diff.
   - `| head` on anything that might be long.
6. **Run the full suite once per change**, after the last edit, not after each iteration. Quick runs of one test file or test name while writing tests are fine. When `pr-shipper` ships it, leave the run to `pr-shipper`; the main session doesn't run it too (PRs #9 and #10 each ran it twice; the ten-PR session ran tests about 19 times in the main session). If the final full run fails, fix it, rerun only the failing file or package, then the full suite once more: that second full run is expected (web #42 and #44 did this).
7. **Verify UI with headless DOM text checks first.** Take at most one screenshot per visual change.
8. **Wait for CI with one `gh run watch` per PR; don't poll. Keep PR bodies, review comments and final reports short:** summary bullets and the test plan, without repeating details.
9. **Find, don't read:**
    - routes: `grep -n 'HandleFunc' internal/adapter/httpapi/*.go`,
    - a single test: `go test ./internal/<pkg> -run <Test>`,
    - the API table: `grep -n '^| \(GET\|POST\)' README.md`.
10. **Probe once, with portable tools:** bash is 3.2, python3 is 3.6 and the shell's default Node is 26 (no `capture_output`, no `declare -A`; put multi-step shell logic in a scratchpad script file, not a compound one-liner; run `nvm use` before `node --test`), so use `curl -sS` plus `jq`. Probe external endpoints in one loop. Read a file before you Write it. Check the port is free (`lsof -i :PORT`) before you start a test server. (The batched-boards audit: 161 turns at about 274k context, about 44M cache-read tokens, and several turns lost to probe retries and a failed Write.)
11. **Keep the local services current:** start, stop or restart them with `npm run services:*` in `job-board-frontend`; don't hand-roll background servers (`cd dir && cmd &` backgrounds a subshell, so `$!` is the wrong pid: PR #22 needed a second live run). After merging a PR that adds routes, proxy routes or backend behavior, run `npm run services:restart` before any live check or before the user tests, and tell the user it clears the saved resume. (Two user-reported bugs in the ten-PR session were stale services: a backend built before the filter PRs and a web server started before web PR #35 added its proxy routes.)
12. **A series of changes** (coordinator plus one subagent per PR; web #40-#46 averaged 55 turns and 3.5M cache-read tokens per PR):
    - Put these in every subagent prompt so it doesn't rediscover them: read `CLAUDE.md` by section only; skills and agents can't be invoked from a subagent, so read their steps once with `grep -n`/`sed -n`; plain `git push`/`fetch` over SSH work, so don't work around them; run the suite once at the end; no screenshots unless the change is visual.
    - One subagent per repo: the be33+web53 agent doing both repos took 98 turns at about 99k context (9.5M cache-read) and read both CLAUDE.md files; two agents would have started lean and run in parallel.
    - Batch small related changes (same files or the same page) into one PR; each extra PR costs a fixed ship/review/CI/merge loop of about 15 turns.
