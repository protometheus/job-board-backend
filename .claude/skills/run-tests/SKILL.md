---
name: run-tests
description: Run this Go service's checks and tests (gofmt, go vet, go test -race; all packages or a pattern), then evaluate the results — summarize pass/fail, diagnose each failure, and flag changed Go files with no test changes. Optionally smoke-test the running service with --live. Invoke ONLY when the user runs /run-tests or asks for a test run, or when a change meets the "large change" rule in CLAUDE.md (Testing defaults). Never after small edits.
argument-hint: "[package pattern, e.g. ./internal/domain/...] [--live]"
---

# Run tests and evaluate

Run the checks and tests, then **evaluate** them: say what passed, explain anything that failed, and point out gaps. Don't edit code while doing this; propose fixes and let the user decide.

## Arguments

`$ARGUMENTS` may contain:
- **a package pattern** (e.g. `./internal/usecase/...`): test only those packages. Without one, test `./...`.
- **`--live`**: also smoke-test the running service (step 5).

## 1. Check the toolchain

Run `go version`. It must satisfy the `go` line in `go.mod`. If it doesn't, stop and tell the user to install that version (`brew upgrade go`).

## 2. Run the checks and tests

Write the output to the session's scratchpad directory:

```bash
gofmt -l .                       # must print nothing
go vet ./...
go test -race -json <pattern> > <scratchpad>/test.json; echo "exit=$?"
go run ./tools/testsummary <scratchpad>/test.json <exit-code> "$(go env GOVERSION)"
```

The last command prints the same results table CI uses. Report gofmt and vet problems separately from test failures.

The tests are hermetic: no network, no real database file, and no running server. They take a few seconds. A test that needs the network is a bug.

## 3. Evaluate failures

For each failing test, read its output in `test.json` (the `"Action":"output"` lines for that test), the test itself and the code it exercises. Report:

- **What failed:** package, test, and expected vs. actual, in one line.
- **Likely cause:**
  - *code regression*,
  - *outdated test*: behavior changed on purpose,
  - *fixture problem*: test data doesn't match real board data,
  - *data race*, from `-race` output,
  - *architecture violation*: `TestDependencyRule` failed. Fix the import direction; never loosen the test.
  - *environment*.
- **Proposed fix:** `file:line` and the change. Don't apply it unless asked.

If many tests fail with the same error, report it once as the shared cause.

## 4. Check for coverage gaps

```bash
git fetch -q origin main
git diff --name-only origin/main...HEAD; git diff --name-only; git ls-files --others --exclude-standard
```

List changed non-test `.go` files whose package has no test changes, and say what behavior looks untested. Domain and use-case changes always need tests.

## 5. Live smoke test (only with `--live`)

This contacts the public job boards, so keep it to these checks.

1. `curl -sf http://127.0.0.1:8080/healthz`. If the service isn't running, ask before starting it (`go run ./cmd/jobboard` in the background).
2. `GET /api/boards`: expect 15 boards.
3. Run one search across all boards: `GET /api/boards/search?q=software%20engineer&sources=<all ids>`.
4. Check that every job has an `https:` URL, a US-eligible location, and a Remote or Hybrid `workplaceType`.
5. Check the guard: a foreign `Host` gets 403, and `POST /api/cache/clear` without the web app's `Origin` gets 403.

Report the job count, each board's count or error, and any policy violations.

## 6. Report

1. The summary table (or "N/N passed"), plus gofmt and vet status.
2. Each failure: what failed, likely cause and proposed fix.
3. Coverage gaps, or "none".
4. Live results, if run.
5. **Verdict:** ready to commit, or what needs attention first.
