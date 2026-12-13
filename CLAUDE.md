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
   - Resume review (span-level suggestions for `POST /api/resume/review`): `domain/resumereview.go` (ids, UTF-16 offsets, score) with the rules in `domain/reviewrules.go` and `domain/reviewdates.go`, and model-written drafts anchored in `domain/reviewdrafts.go`; the `usecase.Reviewer` port is wired in `cmd/jobboard`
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
    - Resume data is never sent to a job board or any third party. It stays on this machine, or on the private Cloud Run deployment (see **Deployment**), where `REVIEW_MODE=llm` reaches an Ollama sidecar in the same instance over loopback. No outbound requests carry it.
    - `POST /api/resume/review` is stateless: it stores nothing and never logs the text. By default it makes no outbound calls. With `REVIEW_MODE=llm` it sends the text to a local Ollama (`adapter/ollama`) at a loopback `OLLAMA_URL` only: `config` rejects any other host, redirects are off, and the model's reply is untrusted (offsets are computed by `domain.LocateDrafts`, never taken from the model). If the model fails, `usecase.FallbackReviewer` uses the rules.

## Deployment

The service runs on **Cloud Run** (private: `--no-allow-unauthenticated`, so callers need `roles/run.invoker`), built from the `Dockerfile` by `scripts/docker-build.sh`.

- `.github/workflows/deploy.yml` runs on every push to `main`: **build-test** (build, gofmt, vet, `go test -race`) must pass before **deploy** builds and pushes the image to Artifact Registry and deploys it. It then checks that an unauthenticated request gets 403. A failing test stops the pipeline.
- `scripts/gcp-bootstrap.sh` sets up the project, Artifact Registry, service accounts and Workload Identity Federation, and stores the IDs as repo variables (`GCP_*`). Run it again after the first deploy to grant `run.invoker`.
- When `GCP_MODEL_BUCKET` and `GCP_OLLAMA_MODEL` are both set, two containers share the instance (if either is unset, the workflow deploys the service alone, with the rules reviewer and no sidecar): the service and an `ollama/ollama` sidecar (pinned by digest, 4 CPU, 6Gi, no ingress) that serves the review model (`GCP_OLLAMA_MODEL`, `qwen3:4b`) on CPU. The service runs with `REVIEW_MODE=llm` and reaches it at the default loopback `OLLAMA_URL`, so resume text never leaves the instance; if the model is slow or down, `FallbackReviewer` uses the rules. The weights sit in a private bucket (`GCP_MODEL_BUCKET`), mounted read-only; load them with `scripts/gcp-model-sync.sh`. Free-tier use is about 240 reviews a month, and `gcp-bootstrap.sh` sets a $1 budget alert.
- Runs as `--max-instances 1` with an ephemeral SQLite in `/tmp/data`: the cache, posting history and saved resume reset when the instance is recycled.
- The frontend proxy mints ID tokens by impersonating the invoker service account; there are no key files.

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
- **Regression layers:** HTTP contract goldens (`internal/adapter/httpapi/testdata/golden`), the policy and resume corpus (`internal/domain/testdata`), board mapping goldens (`internal/adapter/boards/testdata`). They run in `go test ./...`; regenerate only with `-update` (helper: `internal/golden`) and review the diff. A route, policy or board change that alters their output updates them in the same PR.
- **Integration tests** live in `test/integration` (build tag `integration`, skipped unless `LIVE_BASE_URL` is set, no internal imports): `go test -tags integration -count=1 ./test/integration/...` against a local service, or `scripts/live-test.sh` against Cloud Run. `deploy.yml` runs the script after a deploy when the repo variable `GCP_LIVE_TESTS` is `1`; `scripts/gcp-bootstrap.sh` sets it and grants the deploy account `roles/iam.serviceAccountTokenCreator` on the invoker account, so re-run it once after the PR that added this.
- **Keep the README Testing section current.** Any change to tests or to the test architecture (a new layer, golden or corpus, a new integration check, changed commands or variables) must update the README "Testing" section (layers, coverage table, known gaps) in the same PR.
- **CI runs gofmt, vet and `go test -race` on every PR and merge.** Report CI results when you open or merge a PR.

## Shipping changes

**Standing instruction from the user:** when the user requests a change that needs no further input from them, get it merged with the **`pr-shipper`** agent (`.claude/agents/pr-shipper.md`), running in the background.

1. Make the edits on a new branch from `origin/main` (`feat/…`, `fix/…`, `docs/…`), then commit them with the attribution line.
2. Switch the checkout back to `git checkout -q main`, so the running app and the next change both start from `main`.
3. Start `pr-shipper` in the background. Give it the repo, the branch, a short summary of the request, and any PR it must wait for. It runs every remaining step: tests if the change is large, the review and its must-fix findings, the PR, CI, and the merge.
4. Start the other agents yourself, since `pr-shipper` can't:
   - `contract-sync` if the API contract changed,
   - `token-audit` once a large change's PR is open.
   - `screenshot-refresh` (`.claude/agents/screenshot-refresh.md`, shared from `claude-agents`) in the background as soon as `pr-shipper` reports the merge. Give it the repo and the merged PR number; it decides from the changed files whether the README screenshots are stale and, if so, opens a small docs PR with recaptured images (made-up sample resume only). A merge that changes what the other repo's screenshot shows (e.g. the backend's resume or ATS output vs the frontend's `resume.png`) needs it run in that repo too.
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
   - The service binds to `127.0.0.1` by default. Don't change the default to `0.0.0.0`. The Cloud Run deployment sets `HOST=0.0.0.0` itself and is private (IAM `run.invoker` required); never make it public (no `allUsers`).
   - `httpapi.localOnly` guards every route:
     - **Host check:** the `Host` header must be `127.0.0.1:<port>` or `localhost:<port>`, plus any `ALLOWED_HOSTS` (the deployment's own run.app host). This blocks DNS rebinding.
     - **Origin check:** every non-GET request needs an `Origin` from `ALLOWED_ORIGINS` (the web app, whose proxy forwards it, and the Chrome extension's fixed `chrome-extension://<id>`, which calls from its service worker with host permissions, so no CORS headers). This blocks CSRF.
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
   - Request bodies are capped at 10 KB. The exceptions are `PUT /api/resume` (14 MB, for a base64 file of at most 10 MB) and `POST /api/resume/review` (256 KB, `maxReviewBodyBytes`, for resume text).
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
10. **CI least privilege.** The workflow defaults to `contents: read`, and only the comment job gets `pull-requests: write` (fork PRs are skipped). Never add secrets, and never use `pull_request_target`. **The one exception** is `claude-review.yml`: it reads the `CLAUDE_CODE_OAUTH_TOKEN` secret, gets `pull-requests: write`, runs on `pull_request` only (never `pull_request_target`), skips fork PRs, limits Claude to read-only tools plus `gh` commenting, and pins `anthropics/claude-code-action` by commit. **The other exception** is `deploy.yml`: its `deploy` job alone gets `id-token: write` (Workload Identity Federation, limited to pushes to `main` of this repo; no stored keys or secrets) and runs only after `build-test` passes. It pins Google's actions by commit.

## Token efficiency

Maintained by the shared `token-audit` agent (`claude-agents` repo, linked at `.claude/agents/token-audit.md`): run it in the background after a **large** change's PR is open. These rules never skip tests, reviews or safety checks. Evidence: `docs/token-audit-log.md`.

1. **Batch** independent tool calls in one response; combine shell steps into one command.
2. **One feature per session:** `/compact` or start fresh between features, and after a batch of subagents. Start in the repo folder, not `~/Documents/repos` (else the repo's agents aren't registered). Give any PR over about 10 turns to a fresh subagent.
3. **Settle ownership first:** service UI, health and internals go here; job search UI and proxy go in `job-board-frontend`. If unclear, ask once.
4. **Read once, in excerpts:** never re-read a file or `cat` several; use `grep -n` then `sed -n 'a,bp'`, also for skill and agent steps. CLAUDE.md is already in your context; don't read it. The only exception is the other repo's CLAUDE.md during cross-repo work, and then only by section. The `.claude/hooks/guard-reads.sh` hook enforces this.
5. **Filter output:** `go test ./... 2>&1 | grep -v '^ok'` (`-v -run <Test>` only to debug one failure); `git diff --stat` first; `| head` anything long; find with `grep -n 'HandleFunc' internal/adapter/httpapi/*.go` or `grep -n '^| \(GET\|POST\)' README.md` instead of reading files.
6. **Full suite once per change,** after the last edit (leave it to `pr-shipper` when it ships). On failure: fix, rerun that package, then the full suite once more.
7. **One `gh run watch` per PR; don't poll.** Check UI with headless DOM text, at most one screenshot per visual change. PR bodies, reviews and reports: short bullets plus the test plan.
8. **Portable probes:** macOS BSD tools (no `sed -i`; edit with the Edit tool or python3), bash 3.2 (no `declare -A`), python3 3.6 (no `capture_output`), Node 26 (`nvm use` before `node --test`). Use `curl -sS | jq`, one probe loop, scratchpad scripts for multi-step logic; Read before Write; `lsof -i :PORT` before starting a server.
9. **Services:** use `npm run services:*` in `../job-board-frontend`, never hand-rolled background servers. After merging new routes or backend behavior, `npm run services:restart` before live checks and tell the user it clears the saved resume.
10. **Installs:** before `brew install`, run `brew info <f>` and check for a bottle; if it would compile from source, or runs over 2 minutes, kill it and use the release binary in `~/.local/<tool>`.
11. **Git safety:** never pipe `git checkout`/`switch`/`commit`/`push` into `tail` or `head`; run `git branch --show-current` before the first commit and branch before editing.
12. **Series:** one subagent per PR and per repo; batch small related changes into one PR. Every subagent prompt says:
    - CLAUDE.md is already in your context; don't read it. The only exception is the other repo's CLAUDE.md during cross-repo work, and then only by section.
    - Skills and agents can't be invoked; read their steps once with `grep -n`/`sed -n`.
    - Plain `git push`/`fetch` over SSH work.
    - Run the suite once at the end; no screenshots unless visual.
