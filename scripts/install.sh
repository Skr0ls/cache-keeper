#!/bin/sh
set -eu

root=$(CDPATH='' cd -P "$(dirname "$0")/.." && pwd)
case ${1:-} in
  codex) plugin=codex ;;
  claude) plugin=claude-code ;;
  *) echo "Usage: $0 codex|claude" >&2; exit 2 ;;
esac

if [ ! -x "$root/plugins/$plugin/bin/cache-keeper" ]; then
  echo "Missing executable. Use a release archive or run make build." >&2
  exit 1
fi

case $plugin in
  codex)
    codex plugin marketplace add "$root"
    codex plugin add cache-keeper@cache-keeper-local
    echo "Review the Cache Keeper hooks in Codex before use."
    ;;
  claude-code)
    claude plugin install cache-keeper --marketplace "$root" --scope user
    claude plugin update cache-keeper@cache-keeper-local --scope user
    ;;
esac
