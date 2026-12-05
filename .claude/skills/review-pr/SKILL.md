---
name: review-pr
description: Review a change to this Go service before it is committed or merged. Checks the diff for bugs, the clean-architecture rules (dependency direction, pure domain, ports, DTOs, composition root), security rules, board terms, tests and docs; verifies every finding against the code; fixes must-fix issues inside the change; and reports (and posts to the PR, if one exists, with inline comments highlighting the key parts: major business logic, contract and security changes). Invoke on every finished change before committing or opening a PR (see "Reviews" in CLAUDE.md), or when the user runs /review-pr [PR number].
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
5. **Key parts to review:** the spots highlighted inline (step 6), one line each as `file:line`: what it is.

**If a PR exists** (`gh pr view --json number`), post the report there as one comment that later reviews update in place:

```bash
# Write the report to <scratchpad>/review.md, starting with the marker line: <!-- claude-review -->
PR=$(gh pr view --json number --jq .number)
ID=$(gh api "repos/{owner}/{repo}/issues/$PR/comments" --paginate --jq '.[] | select(.body | startswith("<!-- claude-review -->")) | .id' | tail -1)
if [ -n "$ID" ]; then gh api -X PATCH "repos/{owner}/{repo}/issues/comments/$ID" -F body=@<scratchpad>/review.md >/dev/null
else gh pr comment "$PR" --body-file <scratchpad>/review.md; fi
```

## 6. Highlight the key parts on the PR

**If a PR exists**, also leave inline comments that point human reviewers to what matters most. These are signposts, not findings: they explain, they don't judge.

**Choose 3–8 spots**, most important first:
- **Business rules in `domain/`:** US eligibility, tech roles, relevance, reposts, age, skills, resume interpretation and the match score. Formulas, thresholds and their edge cases.
- **Orchestration in `usecase/`:** batching and paging, cache keys and `searchCacheVersion`, locking, and where scores are applied.
- **The boundary:** request validation, error-to-status mapping and DTO shape in `adapter/httpapi/` (the API contract).
- **Data and I/O:** SQLite schema and queries, board clients and the outbound allowlist, file parsing limits, startup resets in `cmd/jobboard`.
- Anything a reviewer must understand to approve the PR safely.

Skip mechanical changes: renames, formatting, docs, test boilerplate, `go.sum`/`package-lock.json` and generated files. A small PR may need only one or two highlights; never pad.

**Write each comment** as:

```
<!-- claude-highlight -->
📌 **Key change: <short title>**
<1–3 sentences: what this code does, why it matters, and what to check.>
```

If a finding from step 3 is on the same lines, say so in one clause ("see finding 2 in the review summary") rather than repeating it.

**Anchor** each comment on a line that is in the PR diff, on the new side (`"side": "RIGHT"`, `line` = the line number in the new file, read from the `@@` hunk headers of `gh pr diff`). For a block, add `start_line`. A line outside the diff makes GitHub reject the whole review with HTTP 422: re-check the line numbers and retry.

**Re-reviews add only new highlights.** Skip a spot when a highlight with the same path and title already exists:

```bash
PR=$(gh pr view --json number --jq .number)
SHA=$(gh pr view "$PR" --json headRefOid --jq .headRefOid)
# Existing highlights, as "path<TAB>title line", to skip:
gh api "repos/{owner}/{repo}/pulls/$PR/comments" --paginate \
  --jq '.[] | select(.body | startswith("<!-- claude-highlight -->")) | "\(.path)\t\(.body | split("\n")[1])"'
```

**Post them as one review** with `event: "COMMENT"`. Never `APPROVE` or `REQUEST_CHANGES`: the review never decides the merge. Write `<scratchpad>/highlights.json`:

```json
{
  "commit_id": "<SHA>",
  "event": "COMMENT",
  "body": "<!-- claude-highlight -->\n📌 Key parts of this PR are highlighted inline. Findings are in the review summary comment.",
  "comments": [
    { "path": "internal/domain/match.go", "line": 42, "side": "RIGHT",
      "body": "<!-- claude-highlight -->\n📌 **Key change: <title>**\n<explanation>" }
  ]
}
```

```bash
gh api -X POST "repos/{owner}/{repo}/pulls/$PR/reviews" --input <scratchpad>/highlights.json >/dev/null
```

If there are no new spots worth highlighting, post nothing. If no PR exists yet, skip this step; the next review after the PR is opened will post the highlights.
