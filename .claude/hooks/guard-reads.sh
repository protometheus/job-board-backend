#!/bin/bash
# PreToolUse hook (matcher: Bash). Blocks token-wasteful reads:
#   - `cat` of CLAUDE.md or README.md (CLAUDE.md is already in context)
#   - `cat` of two or more files
# Conservative: heredocs, redirects into cat, and cat reading stdin pass.
cmd=$(jq -r '.tool_input.command // empty' 2>/dev/null) || exit 0
[ -z "$cmd" ] && exit 0
case "$cmd" in *'<<'*) exit 0 ;; esac

fix="use grep -n '^## ' FILE then sed -n 'a,bp' FILE (or grep -n for one thing)"

# Split on shell separators and inspect each segment that starts with cat.
printf '%s\n' "$cmd" | awk '{ gsub(/&&|\|\||[;|&()`]/, "\n"); print }' | while IFS= read -r seg; do
  set -f
  # shellcheck disable=SC2086
  set -- $seg
  set +f
  [ "$1" = "cat" ] || continue
  shift
  n=0; bad=""
  for a in "$@"; do
    case "$a" in
      -*) ;;                       # option
      '<'*|'>'*|[0-9]'>'*) break ;; # redirect: stop counting
      *) n=$((n + 1))
         case "$a" in
           CLAUDE.md|*/CLAUDE.md|README.md|*/README.md|\"*CLAUDE.md\"|\'*CLAUDE.md\'|\"*README.md\"|\'*README.md\') bad="$a" ;;
         esac ;;
    esac
  done
  if [ -n "$bad" ]; then
    echo "Blocked: don't cat $bad (CLAUDE.md is already in context; read README.md by section); $fix." >&2
    exit 2
  fi
  if [ "$n" -ge 2 ]; then
    echo "Blocked: don't cat $n files at once; $fix." >&2
    exit 2
  fi
done
exit $?   # the while loop's status: 2 if a segment was blocked
