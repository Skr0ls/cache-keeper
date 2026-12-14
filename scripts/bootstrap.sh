#!/bin/sh
set -eu

fail() {
  echo "cache-keeper: $*" >&2
  exit 1
}

main() {
  case ${1:-} in
    codex|claude) hosts=$1 ;;
    both) hosts="codex claude" ;;
    *) fail "Usage: sh install.sh codex|claude|both" ;;
  esac
  for host in $hosts; do
    command -v "$host" >/dev/null || fail "Install the $host CLI first."
  done

  case $(uname -s) in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) fail "Unsupported OS" ;;
  esac
  case $(uname -m) in
    arm64|aarch64) arch=arm64 ;;
    x86_64|amd64) arch=amd64 ;;
    *) fail "Unsupported CPU" ;;
  esac

  name=cache-keeper-$os-$arch
  tag=@TAG@
  expected=$(awk -v file="$name.tar.gz" '$2 == file { print $1 }' <<'HASHES'
# ARCHIVE_HASHES
HASHES
)
  [ "${#expected}" = 64 ] || fail "Use install.sh from a GitHub release."

  umask 077
  base=${HOME:?}/.local/share/cache-keeper
  bundle=$base/bundle
  bin=$HOME/.local/bin
  link=$bin/cache-keeper
  if [ -e "$link" ] || [ -L "$link" ]; then
    [ "$(readlink "$link")" = "$bundle/bin/cache-keeper" ] || fail "Refusing to overwrite $link"
  fi
  if [ -e "$bundle" ] || [ -L "$bundle" ]; then
    [ ! -L "$bundle" ] && [ -f "$bundle/.managed" ] || fail "Refusing to overwrite $bundle"
  fi

  mkdir -p "$base" "$bin"
  work=$(mktemp -d "$base/.install.XXXXXXXX")
  trap 'rm -rf "$work"' EXIT
  archive=$work/$name.tar.gz
  curl -qfsSL --proto '=https' --retry 2 -o "$archive" \
    "https://github.com/Skr0ls/cache-keeper/releases/download/$tag/$name.tar.gz"
  if command -v sha256sum >/dev/null; then
    actual=$(sha256sum < "$archive")
  else
    actual=$(shasum -a 256 < "$archive")
  fi
  [ "${actual%% *}" = "$expected" ] || fail "SHA-256 mismatch for $name.tar.gz"
  tar -xzf "$archive" -C "$work"
  "$work/$name/bin/cache-keeper" stats >/dev/null
  echo "$tag" > "$work/$name/.managed"

  # Keep the previous bundle recoverable if the swap is interrupted.
  trap - EXIT
  if [ -d "$bundle" ]; then
    mv "$bundle" "$work/previous"
  fi
  if ! mv "$work/$name" "$bundle"; then
    [ ! -d "$work/previous" ] || mv "$work/previous" "$bundle"
    fail "Could not install bundle. Staging directory: $work"
  fi
  rm -rf "$work"
  [ -L "$link" ] || ln -s "$bundle/bin/cache-keeper" "$link"
  echo "Installed Cache Keeper $tag at $link"
  case :$PATH: in
    *:"$bin":*) ;;
    *) echo 'Add ~/.local/bin to PATH to use cache-keeper by name.' ;;
  esac
  for host in $hosts; do
    "$bundle/scripts/install.sh" "$host" </dev/null
  done
}

main "$@"
