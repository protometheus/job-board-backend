# Token audit log

Evidence and history behind the **Token efficiency** rules in `CLAUDE.md`. The `token-audit` agent appends new findings here; `CLAUDE.md` keeps only the terse rules. Rule numbers refer to the CLAUDE.md section.

## First audit

- Main session: 640 turns averaging about 720k context, roughly 457M cache-read tokens against 1.4M output. Every turn re-reads the whole context (rule 1).
- The README was read 6 times and CLAUDE.md 3 times in one session (rule 4).
- PRs #9 and #10 each ran the full suite twice (rule 6).
- The status page was built in the web app, then moved to the backend: a whole PR thrown away (rule 3).

## Ten-PR session (backend #21-#25, web #34-#38)

- 322 turns, context growing from about 140k to 325k per turn with no compaction, 67.5M cache-read tokens. A fresh session per feature would have saved about 25M (rule 2).
- Tests ran about 19 times in the main session (rule 6).
- PR #22 needed a second live run because `cd dir && cmd &` backgrounds a subshell, so `$!` was the wrong pid (rule 11).
- Two user-reported bugs were stale services: a backend built before the filter PRs, and a web server started before web PR #35 added its proxy routes (rule 11).

## Batched-boards audit

- 161 turns at about 274k context, about 44M cache-read tokens. Several turns were lost to probe retries (bash 3.2 / python 3.6 incompatibilities) and a failed Write of an unread file (rule 10).

## Web #40-#46 series

- Coordinator plus one subagent per PR: about 55 turns and 3.5M cache-read tokens per PR (rule 12).
- All seven agents ran `cat CLAUDE.md` (about 4.5k tokens each, then carried every later turn) (rules 4, 12).
- Web #42 and #44 had a failing final full run, fixed it, reran the failing package, then the full suite once more. That second full run is expected (rule 6).

## Web #48-#54 session

- The coordinator ran 156 turns at about 164k average context (peak 225k), 25.3M cache-read tokens, more than any subagent (1.8-9.8M). Most of it was small docs, script and UI PRs done inline. A fresh subagent per PR costs about 2M (rule 2).
- Agents still read `sed -n 1,125p CLAUDE.md` (4-7k tokens); one read CLAUDE.md in both repos (rule 4).
- The be33+web53 agent did both repos: 98 turns at about 99k context (9.5M cache-read), and read both CLAUDE.md files. Two agents would have started lean and run in parallel (rule 12).
- Each extra PR costs a fixed ship/review/CI/merge loop of about 15 turns (rule 12).

## 2026-12-09: CLAUDE.md slimming

- CLAUDE.md is loaded on every turn and into every subagent, so subagents reading it again doubled it in context. Rules 4 and 12 now forbid reading it; `.claude/hooks/guard-reads.sh` blocks `cat` of CLAUDE.md/README.md and multi-file `cat`.
- The Token efficiency section was cut to terse rules and its evidence moved here. `go test` runs without `-v` by default; `contract-sync` runs on Sonnet.

## Local LLM resume review (backend #39, #41, fix/review-leftovers)

- Session window: 90 turns, average context about 102k (peak 132k), about 9.0M cache-read tokens, 71k output, no compaction (rule 1).
- `brew install ollama` had no bottle for this macOS and compiled LLVM from source for about 25 minutes before the release tarball was used instead (rule 10).
- A `git checkout -b ... | tail` swallowed a failure, so a commit landed on local main and had to be moved (rule 11).
- A BSD `sed` invocation failed and was redone with python3 (rule 8).
- Rules 5 and 9, and 7 and 8, were merged to stay at 12 rules.

## Site-polish series audit (2026-12-13): new baseline

- Four parallel isolated subagents (one per PR) plus one `pr-shipper` each: frontend #67-#70, merged in one session. Measured in two of the subagents and the coordinator.
- **Current baseline for a PR (rule 12): about 11 turns and 380-400k cache-read tokens per implementing subagent at about 40k average context.** This replaces the earlier 55 turns and 3.5M per PR.
- Coordinator for all four PRs: 29 turns, 1.34M cache-read tokens, peak context 64k, no compaction, no file read twice, largest tool result about 1.5k tokens.
- What produced it: one lean subagent per PR in its own worktree, no CLAUDE.md reads (rules 4, 12), the full suite run once at the end (rule 6), and shipping handed to `pr-shipper`.
- No new rule: the existing rules 2, 4, 6 and 12 are working. Compare future audits against this baseline.

## 2026-12-13: Cloud Run Ollama sidecar (backend #50)

- Session window: 47 turns, average context about 61k (peak 76k), about 2.6M cache-read tokens, 65k output, no compaction, no repeated file reads, largest tool result about 1.6k tokens, no test runs (rules 1, 4, 5 followed).
- Shipping went to a background `pr-shipper` (rule 12). No rule change: nothing wasteful found.
