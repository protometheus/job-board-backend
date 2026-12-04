---
name: review-pr
description: Review a change to this Go service before it is committed or merged. Checks the diff for bugs, the clean-architecture rules (dependency direction, pure domain, ports, DTOs, composition root), security rules, board terms, tests and docs; verifies every finding against the code; fixes must-fix issues inside the change; and reports (and posts to the PR, if one exists). Invoke on every finished change before committing or opening a PR (see "Reviews" in CLAUDE.md), or when the user runs /review-pr [PR number].
argument-hint: "[PR number]"
---

# Review a change

Review the change as a careful senior Go reviewer of this repo would. Every finding must be **verified in the code**. If you can't point to a line that proves it, drop it.

## 1. Collect the change

- **With a PR number** in `$ARGUMENTS`: `gh pr view <n> --json title,body,files` and `gh pr diff <n>`. If `gh` isn't on the PATH, it's at `~/.local/bin/gh`.
- **Without one:** review everything that differs from GitHub's `main`:
  ```bash
  git fetch -q origin main
  git diff origin/main...HEAD; git diff; git diff --cached; git ls-files --others --exclude-standard
  ```

Read the surrounding code (callers, the ports and policies involved), not just the diff.

## 2. Check

**Correctness**
- Nil maps and pointers, slices aliasing shared backing arrays, off-by-ones in paging and caps.
- Zero values used as "unset". For example, `time.Time{}` means "no date" here; check `HasPostedAt()`.
- Error handling: errors not ignored, wrapped with `%w`, and `errors.Is` used for sentinels.
- `context.Context` passed through and respected, with no `context.Background()` inside request paths.
- Goroutine leaks, unguarded shared state, missing `wg.Wait()`, and channels that can block forever.
- Regex: RE2 has no lookbehind or backreferences. Check `\b` semantics and case-sensitivity.
- Cache keys: if cached filtering or ranking changed, bump `searchCacheVersion` or the provider's `version`.

**Clean architecture (CLAUDE.md)**
- **Dependency direction:** `domain` imports nothing internal and does no I/O; `usecase` imports only `domain`; adapters never import each other; nothing imports `cmd`. `TestDependencyRule` must still pass, and must not have been loosened.
- **Placement:**
  - Business rules live in `domain`, one place each.
  - Orchestration lives in `usecase`.
  - Translation and I/O live in adapters.
- **Interfaces** are declared by their consumer and stay small.
- **DTOs:** domain types are mapped to DTOs before reaching JSON, and no internal fields leak.
- **Wiring:** only `cmd/jobboard` builds concrete adapters. No globals or singletons holding state, and config is read only in `internal/config`.
- **Size:** files stay at about 250 lines or fewer, with no dead or commented-out code.

**Security (CLAUDE.md)**
- The local-only guard (Host + Origin) still wraps every route. No CORS headers. No GET request changes state.
- Outbound requests go only through `boards.Client`, to `AllowedHosts`, with no host built from input.
- Every board record goes through `newJob`; only `https:` URLs survive.
- Input is validated: single, capped query parameters; allowlists; page pattern; 10 KB body cap.
- SQL is parameterized only, and the DB file is mode `0600`.
- Server timeouts are intact, and errors returned to clients are generic.
- No secrets or `data/` files are staged.

**Board terms**
- Every board is credited and linked to its original posting. No logos. TTLs are kept; Remotive stays at 12 h.

**Tests**
- New behavior has tests: table-driven where natural, with fakes for ports and no network.
- If the change is **large** (CLAUDE.md → Testing defaults) and `run-tests` hasn't run since the last edit, invoke the `run-tests` skill now.

**Docs**
- README and CLAUDE.md match the change.

## 3. Classify

- **Must-fix:** a bug, a security or architecture-rule violation, a data race, a broken build or test, or a committed secret.
- **Should-fix:** missing tests or docs, a maintainability problem, a likely edge-case bug.
- **Nit:** naming, wording, small cleanups.

Give each finding its `file:line`, one sentence on the problem, and one on the fix.

## 4. Act

- **Fix must-fix findings** inside the change, then re-check the lines you touched. If the fixes make the change large, follow the `run-tests` rule.
- **Don't fix should-fix findings or nits on your own initiative,** and don't expand scope.
- **Never merge.**

## 5. Report

1. **Verdict:** ✅ Ready, ⚠️ Ready after the listed fixes, or ❌ Needs changes.
2. **Fixed during review.**
3. **Remaining findings**, most severe first.
4. **Checks run:** e.g. "run-tests: 58/58, gofmt/vet clean (large change, rule 3)".

**If a PR exists** (`gh pr view --json number`), post the report there as one comment that later reviews update in place:

```bash
# Write the report to <scratchpad>/review.md, starting with the marker line: <!-- claude-review -->
PR=$(gh pr view --json number --jq .number)
ID=$(gh api "repos/{owner}/{repo}/issues/$PR/comments" --paginate --jq '.[] | select(.body | startswith("<!-- claude-review -->")) | .id' | tail -1)
if [ -n "$ID" ]; then gh api -X PATCH "repos/{owner}/{repo}/issues/comments/$ID" -F body=@<scratchpad>/review.md >/dev/null
else gh pr comment "$PR" --body-file <scratchpad>/review.md; fi
```
