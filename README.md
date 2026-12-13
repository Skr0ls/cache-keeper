# Cache Keeper

Schedule one optional prompt cache refresh for a selected conversation. A local Go executable makes scheduling decisions and counts usage for both plugins. The host owns the conversation and makes the model request. No separate daemon, HTTP proxy or API key is required.

**A refresh uses quota.** It can cost a full prompt if the cache has expired. Cached tokens on a refresh show that it reused a prefix. To check whether it helped, compare the next real request with similar unassisted breaks and include the refresh cost.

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
| `/warm ccr` | For a session already routed through Claude Code Router to Codex OAuth, try once 25 minutes after the last observed main request. |
| `/warm off` | Cancel the timer or signal an in-flight fork to stop. |
| `/warm status` or `/cache-stats` | Show this session's state and measured refresh usage. |

The mod uses [Claude Code's mod API](https://code.claude.com/docs/en/plugins/mods/reference) and `$.model.fork`. The timer lives in the open session. A new main turn cancels it. A changed model or changed native cache deadline skips the refresh. CCR mode is explicit. It uses the existing route and does not configure CCR or detect its upstream. A router may change the prefix or omit cache counters.

## Codex Desktop and CLI

Install the plugin from the built checkout. Review the two hooks with `/hooks` in the CLI or Settings → Hooks in Desktop. Start a new local chat after installation.

```sh
make install-codex
```

Use either launcher to start or reuse [Codex’s local App Server](https://developers.openai.com/codex/app-server). It runs under your account and can outlive the client. The launchers check for matching CLI and server versions and test the Unix socket. They never stop a running server. The CLI launcher opens the current working directory.

| Host | Launch from this checkout |
| --- | --- |
| macOS Desktop | Quit ChatGPT first, then run `./bin/cache-keeper codex-desktop` |
| macOS or Linux CLI | Run `./bin/cache-keeper codex-cli` |

The Desktop launcher targets ChatGPT.app in /Applications and uses its bundled Codex executable. It passes `CODEX_APP_SERVER_USE_LOCAL_DAEMON=1` for that launch only. This switch is specific to the desktop build and may change. Launching from the Dock can restore a private connection. Desktop can also fall back to a private server when using custom overrides. In that case the hook refuses to arm. It never takes over a conversation on another server.

To diagnose connectivity, run `./bin/cache-keeper check-codex`. The default socket is `$CODEX_HOME/app-server-control/app-server-control.sock`, with `CODEX_HOME` defaulting to `~/.codex`. The target thread must be loaded on that same server. To use a custom CLI server instead, set `CACHE_KEEPER_CODEX_SOCKET` to an absolute path in both shells before starting the server and client. Run `codex app-server --listen "unix://$CACHE_KEEPER_CODEX_SOCKET"` in one and `codex --remote "unix://$CACHE_KEEPER_CODEX_SOCKET"` in the other. The shared launchers require the default socket.

Send `$warm` alone. The prompt hook checks the loaded thread and arms one attempt. A background Stop hook waits until 25 minutes after activation. It requests a single `thread/sample` on an ephemeral fork with the expected turn ID. It never uses `turn/start` or `exec resume`. A new prompt cancels a pending attempt. The host cancels background hooks when the session ends.

The control message itself is a visible turn and can consume tokens. `$warm off`, `$warm status` and `$cache-stats` also start turns and therefore cancel pending work. Use `./bin/cache-keeper stats` outside the chat for a passive read. The 25-minute interval for both OAuth routes assumes a 30-minute window for testing. There is no verified OAuth lifetime or guarantee of cache savings.

## Architecture and data

- `internal/core` owns deadlines, single-use claims, expiry, cancellations, token accounting and atomic local state. A claim is consumed before I/O, even if the response is lost.
- `internal/codex` handles lifecycle events and local WebSocket RPC. `plugins/codex` supplies the two skills and hook definitions.
- `internal/claude` handles the JSON bridge. `plugins/claude-code` binds commands, the host timer and the tool-free fork.
- `cmd/cache-keeper` dispatches both adapters and exposes aggregate statistics. The CLI counts refresh attempts across both plugins. A measured attempt has usage counters. Input includes cached tokens. An unmeasured attempt has no usable counters.

State files live under `cache-keeper` in the OS user cache directory. Session IDs are hashed for filenames. Files contain model and provider names, a turn ID or random ticket, timestamps, state and counters. The utility does not store prompts, model replies or credentials. Existing host and provider logs follow their own policies.

## Verification

Run `make test` with Claude Code installed. Go tests use a temporary Unix socket and synthetic responses. Claude mod tests use a fake clock and mocked host calls. Run `go test -race ./...` to check concurrent claims. These tests make no model requests. The local plugins target Codex CLI 0.177.4, ChatGPT Desktop 26.1209.41427 on macOS and Claude Code 2.1.337. Test coverage includes local command hooks and RPC. Verify desktop integration with a new chat before relying on it. Cloud sessions and the regular Claude Chat tab are outside this scope.
