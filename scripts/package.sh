#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
mkdir dist
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

for os in darwin linux; do
  for arch in arm64 amd64; do
    name="cache-keeper-$os-$arch"
    root="$work/$name"
    mkdir -p "$root/bin" "$root/scripts" "$root/.agents/plugins" "$root/.claude-plugin"
    cp README.md SECURITY.md "$root/"
    cp scripts/install.sh "$root/scripts/"
    cp .agents/plugins/marketplace.json "$root/.agents/plugins/"
    cp .claude-plugin/marketplace.json "$root/.claude-plugin/"

    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -mod=readonly -trimpath -buildvcs=false \
      -ldflags="-s -w" -o "$root/bin/cache-keeper" ./cmd/cache-keeper

    # Ship only the files needed by each host, including the native executable.
    for plugin in codex claude-code; do
      target="$root/plugins/$plugin"
      mkdir -p "$target/hooks" "$target/bin"
      cp "plugins/$plugin/hooks/hooks.json" "$target/hooks/"
      ln "$root/bin/cache-keeper" "$target/bin/cache-keeper"
    done
    mkdir -p "$root/plugins/claude-code/.claude-plugin" "$root/plugins/codex/.codex-plugin"
    cp plugins/claude-code/.claude-plugin/plugin.json "$root/plugins/claude-code/.claude-plugin/"
    cp plugins/claude-code/hooks/register.ts "$root/plugins/claude-code/hooks/"
    cp plugins/codex/.codex-plugin/plugin.json "$root/plugins/codex/.codex-plugin/"
    for skill in warm cache-stats; do
      mkdir -p "$root/plugins/codex/skills/$skill"
      cp "plugins/codex/skills/$skill/SKILL.md" "$root/plugins/codex/skills/$skill/"
    done

    COPYFILE_DISABLE=1 tar -czf "dist/$name.tar.gz" -C "$work" "$name"
  done
done
cd dist
shasum -a 256 cache-keeper-*.tar.gz > SHA256SUMS
shasum -a 256 -c SHA256SUMS
