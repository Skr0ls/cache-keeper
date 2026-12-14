#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export HOME="$work/test home" PATH="$work:$PATH" DIST="$PWD/dist"
export TAG
TAG=v$(jq -r .version plugins/codex/.codex-plugin/plugin.json)
cat > "$work/curl" <<'STUB'
#!/bin/sh
set -eu
while [ "$1" != -o ]; do shift; done
file=${2##*/}
test "$3" = "https://github.com/Skr0ls/cache-keeper/releases/download/$TAG/$file"
cp "$DIST/$file" "$2"
if [ -n "${CORRUPT:-}" ]; then echo bad >> "$2"; fi
STUB
cat > "$work/codex" <<'STUB'
#!/bin/sh
echo "${0##*/} $*" >> "$HOME/calls"
STUB
cp "$work/codex" "$work/claude"
chmod +x "$work/curl" "$work/codex" "$work/claude"

cli=$HOME/.local/bin/cache-keeper
mkdir -p "$HOME/.local/bin"
echo existing > "$cli"
if sh dist/install.sh codex; then exit 1; fi
test "$(cat "$cli")" = existing
rm "$cli"

sh -s -- both < dist/install.sh
cmp LICENSE "$HOME/.local/share/cache-keeper/bundle/LICENSE"
cmp THIRD_PARTY_NOTICES "$HOME/.local/share/cache-keeper/bundle/THIRD_PARTY_NOTICES"
"$cli" stats
grep -Fx 'codex plugin add cache-keeper@cache-keeper-local' "$HOME/calls"
grep -Fx "claude plugin install cache-keeper --marketplace $(cd "$HOME/.local/share/cache-keeper/bundle" && pwd -P) --scope user" "$HOME/calls"

: > "$HOME/calls"
if CORRUPT=1 sh dist/install.sh both; then exit 1; fi
test ! -s "$HOME/calls"
"$cli" stats
sh dist/install.sh codex
if grep '^claude ' "$HOME/calls"; then exit 1; fi
grep -Fx 'codex plugin add cache-keeper@cache-keeper-local' "$HOME/calls"
