# Cache Keeper

Schedule one optional prompt cache refresh for a selected conversation. A local Go executable makes scheduling decisions and counts usage for both plugins. The host owns the conversation and makes the model request. No separate daemon, HTTP proxy or API key is required.

**A refresh uses quota.** It can cost a full prompt if the cache has expired. Cached tokens on a refresh show that it reused a prefix. To check whether it helped, compare the next real request with similar unassisted breaks and include the refresh cost.

## Install a release without Go

Use the command for your local agent to install the latest [GitHub release](https://github.com/Skr0ls/cache-keeper/releases). Install its CLI first, including for Desktop. Supported platforms are macOS and Linux on x86-64 and ARM64.

```sh
# Codex
curl -fsSL https://github.com/Skr0ls/cache-keeper/releases/latest/download/install.sh | sh -s -- codex

# Claude Code (including sessions using Claude Code Router)
curl -fsSL https://github.com/Skr0ls/cache-keeper/releases/latest/download/install.sh | sh -s -- claude
```

Use `both` to register both plugins in one download. Run the same command to update. The installer uses your account, leaves shell settings alone and never starts a refresh. It puts a symlink in `~/.local/bin` and manages the entire `~/.local/share/cache-keeper/bundle` directory. Keep that directory for the marketplace. If you already registered `cache-keeper-local` from a checkout, remove that marketplace in the host before switching sources.

Check the installation with `~/.local/bin/cache-keeper stats`. Use that path in place of `./bin/cache-keeper` in the instructions below. Skip the build and Make commands. Review the Codex hooks and start a fresh session.

Piping to `sh` runs code from GitHub. To review it first, download the release's `install.sh`, inspect it and run `sh install.sh codex` or `sh install.sh claude`. The script checks the archive against the SHA-256 embedded for that release. This check depends on trusting the script.

### Manual installation

Download the release’s platform archive and `SHA256SUMS` to an empty directory. The auto-generated source archives do not include executables. Use `darwin` for macOS or `linux` for Linux, with `arm64` for Apple Silicon and ARM64 or `amd64` for Intel and AMD x86-64.

For example, on Apple Silicon, verify the archive before extraction. Stop if the checksum fails. Keep the extracted directory in a stable location for the local marketplace.

```sh
archive=cache-keeper-darwin-arm64.tar.gz
grep -F "  $archive" SHA256SUMS | shasum -a 256 -c - &&
  tar -xzf "$archive" &&
  cd cache-keeper-darwin-arm64
```

Run `./scripts/install.sh codex` or `./scripts/install.sh claude` from the extracted directory with the corresponding host CLI installed. The installer uses your local files, registers a user plugin and does not start a warm-up. Follow the host instructions below, skipping the build and make install steps. For security reports see [SECURITY.md](SECURITY.md).

## Build locally

Use macOS or Linux, Go 1.24 or newer and Make. Run these commands from the repository root.

```sh
make build
./bin/cache-keeper stats
```

Build from a trusted checkout. Install from the local directory after building, since the remote Git repository excludes the binaries. The build copies the same executable into both plugin folders. Rebuild before installing from a checkout. Reinstall cached plugins after rebuilding. No generated binaries are tracked.

## Claude Code Desktop and CLI

For local Claude Code sessions, install once at user scope from this built checkout. The [Desktop Code tab and CLI share user settings](https://code.claude.com/docs/en/plugins/install). Open a fresh local session after installation. Keep the checkout available for updates.

```sh
make install-claude
```

For a single CLI launch without a user installation, use the absolute plugin path if launching outside this repository.

```sh
claude --plugin-dir "$PWD/plugins/claude-code"
```

Run a normal turn first, then choose one command.

| Command | Behavior |
| --- | --- |
| `/warm` | Read Claude Code's cache deadline. Schedule 1 minute before a 5-minute expiry or 5 minutes before a 1-hour expiry. Skip unknown, late or cold entries. |
| `/warm ccr` | For a session already routed through Claude Code Router to Codex OAuth, try once 23 minutes after the last observed main request. |
| `/warm off` | Cancel the timer or signal an in-flight fork to stop. |
| `/warm status` or `/cache-stats` | Show this session's state and measured refresh usage. |

For native Claude, the [cache lifetime](https://code.claude.com/docs/en/prompt-caching) can vary by billing mode and settings. The mod reads the session deadline and checks it again before the fork. It skips an unknown lifetime or a cold cache.

The mod uses [Claude Code's mod API](https://code.claude.com/docs/en/plugins/mods/reference) and `$.model.fork`. The timer lives in the open session. A new main turn cancels it. A changed model or changed native cache deadline skips the refresh. CCR mode is explicit. It uses the existing route and does not configure CCR or detect its upstream. A router may change the prefix or omit cache counters.

## Codex Desktop and CLI

Install the plugin from the built checkout. Review the two hooks with `/hooks` in the CLI or Settings → Hooks in Desktop. Start a new local chat after installation.

```sh
make install-codex
```

Use either launcher to start or reuse [Codex’s local App Server](https://developers.openai.com/codex/app-server). It runs under your account and can outlive the client. The CLI and server can update independently. Both launchers verify the expected Unix socket, initialize the connection and check the response to `thread/loaded/list`. They never pin, update or restart the daemon. This check makes no model request and does not guarantee support for `thread/sample`. The CLI launcher opens the current working directory.

| Host | Launch from this checkout |
| --- | --- |
| macOS Desktop | Quit ChatGPT first, then run `./bin/cache-keeper codex-desktop` |
| macOS or Linux CLI | Run `./bin/cache-keeper codex-cli` |

The Desktop launcher targets ChatGPT.app in /Applications and uses its bundled Codex executable. It passes `CODEX_APP_SERVER_USE_LOCAL_DAEMON=1` for that launch only. This switch is specific to the desktop build and may change. Launching from the Dock can restore a private connection. Desktop can also fall back to a private server when using custom overrides. In that case the hook refuses to arm. It never takes over a conversation on another server.

If you previously pinned the daemon with `codex app-server daemon update --from-cli`, finish active work first. Run `codex app-server daemon update` once to return to managed updates. This can restart the server.

To diagnose connectivity, run `./bin/cache-keeper check-codex`. The default socket is `$CODEX_HOME/app-server-control/app-server-control.sock`, with `CODEX_HOME` defaulting to `~/.codex`. The target thread must be loaded on that same server. To use a custom CLI server instead, set `CACHE_KEEPER_CODEX_SOCKET` to an absolute path in both shells before starting the server and client. Run `codex app-server --listen "unix://$CACHE_KEEPER_CODEX_SOCKET"` in one and `codex --remote "unix://$CACHE_KEEPER_CODEX_SOCKET"` in the other. The shared launchers require the default socket.

Send `$warm` alone. The prompt hook checks the loaded thread and arms one attempt. A background Stop hook waits until 23 minutes after activation. It requests a single `thread/sample` on an ephemeral fork with the expected turn ID. It never uses `turn/start` or `exec resume`. A new prompt cancels a pending attempt. The host cancels background hooks when the session ends.

The control message itself is a visible turn and can consume tokens. `$warm off`, `$warm status` and `$cache-stats` also start turns and therefore cancel pending work. Use `./bin/cache-keeper stats` outside the chat for a passive read. Both OAuth routes schedule one attempt at minute 23 and skip it from minute 25 onward, including after sleep. These are conservative scheduling limits. OAuth has no verified cache lifetime here, and a cache hit on the refresh does not guarantee savings on the next turn.

## Architecture and data

- `internal/core` owns deadlines, single-use claims, expiry, cancellations, token accounting and atomic local state. A claim is consumed before I/O, even if the response is lost.
- `internal/codex` handles lifecycle events and local WebSocket RPC. `plugins/codex` supplies the two skills and hook definitions.
- `internal/claude` handles the JSON bridge. `plugins/claude-code` binds commands, the host timer and the tool-free fork.
- `cmd/cache-keeper` dispatches both adapters and exposes aggregate statistics. The CLI counts refresh attempts across both plugins. A measured attempt has usage counters. Input includes cached tokens. An unmeasured attempt has no usable counters.

State files live under `cache-keeper` in the OS user cache directory. Session IDs are hashed for filenames. Files contain model and provider names, a turn ID or random ticket, timestamps, state and counters. The utility does not store prompts, model replies or credentials. Existing host and provider logs follow their own policies.

## Verification

Run `make test` with Claude Code installed. Go tests use a temporary Unix socket and synthetic responses. Claude mod tests use a fake clock and mocked host calls. Run `go test -race ./...` to check concurrent claims. These tests make no model requests. The local plugins target Codex CLI 0.177.4, ChatGPT Desktop 26.1209.41427 on macOS and Claude Code 2.1.337. Test coverage includes local command hooks and RPC. Verify desktop integration with a new chat before relying on it. Cloud sessions and the regular Claude Chat tab are outside this scope.

## CI and releases

Pull requests targeting `dev` or `main` and pushes to either branch run the read-only verification job. To build all four bundles locally, run `./scripts/package.sh` with Go, jq, tar and shasum. It creates a new `dist/` directory and refuses to overwrite an existing one.

For maintainers, set both plugin manifest versions to the same X.Y.Z and merge the tested changes to `main` first. Push a stable semantic version tag such as `v0.1.0` on a commit reachable from `main`. CI checks the tag against both plugin versions, verifies ancestry, reruns tests and prepares the archives and a version-specific installer. A separate job verifies the hashes and publishes the GitHub release. Branch pushes, pull requests and manual workflow runs never publish releases.

## License

Cache Keeper is licensed under the [MIT License](LICENSE). Release archives include [third-party notices](THIRD_PARTY_NOTICES) for Go and Gorilla WebSocket.
