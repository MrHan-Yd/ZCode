# ZCode

<div align="center">
  <img src="public/logo/icons/1024x1024.png" alt="ZCode" width="128" height="128" />
</div>
<p align="center">
  <a href="https://applink.feishu.cn/client/chat/chatter/add_by_link?link_token=47ag983c-8fcb-4d6d-814b-5395193a712c&amp;qr_code=true">Feishu community</a> ·
  <a href="https://discord.gg/z9aBcQXZQ3">Discord</a>
</p>
<p align="center">
  <a href="README.md">简体中文</a> | English
</p>

ZCode is an AI coding workspace with desktop, browser, and terminal interfaces. This repository contains the clients, backend services, shared UI, and Agent CLI and runtime source code.

> **macOS reports ZCode "is damaged" on launch?** Release builds are unsigned, so Gatekeeper may block the first launch. Clear the quarantine attribute and open it again:
>
> ```bash
> xattr -cr /Applications/ZCode.app
> ```

## Updates

- 2026-12-29: Updated to ZCode v4.2.3 — added LAN API Doc Sharing ("Doc Share") with a dedicated book icon entry in the workspace title bar, completely independent from existing MCP server configurations. Share selected Markdown API docs per project over a read-only LAN MCP server, with a fixed, permanent per-project URL (`http://<IP>:<port>/mcp/<shareId>`) so frontend teammates' agents configure it once and pull docs on demand via `list_api_docs` / `get_api_doc`; local Markdown edits take effect immediately on save without republishing. Added collapsible top-level directory grouping, "Selected only" filter, ignored-directory rules (automatically unshares selected files under ignored folders to hide agent-generated directories), one-click start/stop with a breathing green status dot, host/port/token settings, and one-click connection examples for DSH, Claude Code, Cursor, ZCode, and VS Code.
- 2026-12-21: Updated to ZCode v4.2.2 — fixed long sessions auto-scrolling upward and losing/hiding the latest running reply so it appeared finished when opened cold, switching sessions, or returning to the bottom. History pagination now aligns fetched pages to complete turn boundaries, and leading-turn auto-backfill stops at a complete turn boundary instead of cascading through the entire history; when a single long turn itself exceeds the bounded window budget (row count or estimated bytes), backfill keeps the current tail window, never trims the newest rows or detaches from the tail, and live output keeps appending; manual scrolling up retains the existing bounded trim and tail-detach semantics. Also updated the release workflow to allow manually switching macOS arm64 free runners (macos-15 / macos-26 / macos-14) and retrying.
- 2026-12-17: Updated to ZCode v4.2.1 — major performance and memory improvements for large session databases: added a read-only SQLite worker thread, compact tail-preview bypass lane, lightweight turn directory (`turnDirectory`), and anchor-based bounded row loading (`rowsAround`), so opening long sessions no longer blocks the event loop or hydrates full transcript bodies upfront; bounded task query caches, tool/workflow open states, share selection states, and Gateway event dedup caches; isolated session stats as 5s observation requests and added a 10s bounded first-frame recovery timeout. Synced and hardened upstream 4.2.x features including embedded browser PNG/PDF export, local HTML design mode, image preview editor, conversation selection comments, sidebar Search/Access panes, Git worktree management, batch project management, OS "Open with ZCode" attachment handoff, renderer crash recovery with circuit breaker, and official Design / ZCode Sites plugins with the local authenticated command endpoint. Also fixed model repetition loops, Git pathspec command-line limits, Bash Git workspace-scope guards, unterminated ANSI-C quote parser hangs, UTF-8 multibyte text-slice detection, storage startup failure retirement/recovery, and backward-compatible project memory directories for non-ASCII workspace names.
- 2026-12-15: Updated to ZCode v4.1.6 — the App Usage "Project usage" bars are now split by model: each project shows per-model token shares with up to 6 models (top 5 plus "Other models"), the same model keeps the same color across projects, and a model color legend plus hover details are added; legacy data without a model breakdown falls back to a single neutral bar. Fixed commit-message generation not following the current reasoning level: it now uses the current session's or pinned model's configured reasoning level and validates it against the model's supported levels instead of forcing the lowest one, fixing commit-message failures for providers such as Any where GPT-6.1 rejects the `none` level.
- 2026-12-14: Updated to ZCode v4.1.5 — App Usage now shows a "Project usage" ranking below Model usage, with session count, token usage, and share per project, following the 7-day / 30-day range switch; up to 6 rows are shown and the rest are merged into "Other projects". Orchestration teams gain a built-in "performance" role that measures a baseline first, finds the real hot path, fixes it at the owning layer, and re-measures under the same conditions; the Full stack preset includes it, while the default Lean team is unchanged. Also fixed Git commits being falsely reported as failed on timeout: the commit timeout is now 10 minutes, HEAD is compared after a timeout to determine whether the commit landed, and temporary-index cleanup failures no longer overwrite the real result.
- 2026-12-08: Updated to ZCode v4.1.4 — fixed sessions being interrupted by database write-lock contention: when `database is locked` occurs, writes now retry automatically, tool calls missing results are closed before a request and after a failed turn, and switching models no longer gets stuck on the same error or requires reopening the session. Large session databases also received read/write tuning (page cache, memory mapping, sync mode, redundant index cleanup, throttled session timestamp writes) so long sessions open and write more reliably. Unfinished task plans now continue automatically up to 5 times per turn and show "Paused" in the status panel instead of ending silently; plan mode, running background tasks, and subagent/workflow child sessions are exempt. Also fixed a failed storage startup leaving the runtime stuck (the process is retired and respawned on reconnect, with the first-frame timeout raised to 60s) and corrected the stacking order of the bottom status strip and queue panel.
- 2026-11-27: Updated to ZCode v4.1.3 — fixed tool calls in streamed responses from non-Gemini models potentially being dropped: streamed results previously derived tool calls only from the ordered content view, so calls the model had already made might not run and the UI could stall at "Tool call ended without a terminal event."; parsing now uses ordered content first with an aggregate fallback, leaving Gemini behavior unchanged.
- 2026-11-27: Updated to ZCode v4.1.2 — fixed a history-compatibility issue introduced by Google model support: ordered content replay now applies only to Gemini, while other providers' legacy history returns to the original aggregate replay instead of being reordered or given signatures that did not exist.
- 2026-11-26: Updated to ZCode v4.1.1 — added native Google Gemini GenerateContent API support (a new `gemini-generate-content` provider format that uses the Gemini native protocol rather than OpenAI compatibility) and improved reasoning and tool-call streaming. Added a built-in "bug-fixer" role to orchestration teams; running subagents in the status panel (including orchestration-dispatched and foreground runs) can now be stopped individually; fixed the Git tools entry disappearing when the workspace has no uncommitted changes, and disabled user roles with the same name making built-in roles appear unavailable.
- 2026-11-23: Updated to ZCode v4.0.1 — new orchestration mode: a goal is split into a plan of dependent steps, and the scheduler dispatches subagents deterministically by dependency. Messages sent while it runs are queued into the same orchestration, runs can be interrupted, and a plan can be amended in place on the same run while keeping completed steps, with cold-start recovery. Orchestrator-dispatched subagents reuse the existing Agent row in the timeline, and the status panel's plan section shows step dependencies, status, and duration. Fixed completed subagent history being unviewable in orchestration mode: even when the parent transcript has no Agent tool record, the subagent list is recovered from run events and background results and opened as a read-only child session. Git tools now refresh the workspace from a single source: opening the Git tools or commit preview refreshes immediately, file events are batched, and the commit preview and main panel share one result. Built-in subagent role colors now resolve through one identity map, so the settings color dots and conversation/plan role colors match.
- 2026-10-12: Updated to ZCode v3.17.4 — Pull is now its own row in the Git tools (click it to pull, and the row shows how many commits you are behind), instead of being buried inside the "Commit or push" dialog; the primary button is back to handling only commit and push.
- 2026-10-11: Updated to ZCode v3.17.3 — fixed several Git pull issues: the result panel is no longer wiped out by the refresh that follows a successful pull, so the pulled amounts stay readable (the toast now reports files and added/removed lines as well); clean repositories with an upstream no longer hide the Git entry, so you can still pull when you are behind but have not fetched; a branch whose upstream was deleted on the remote now gets a clear message; and a failed branch-state read no longer reports "already up to date".
- 2026-10-11: Updated to ZCode v3.17.2 — the Git tools can now pull: from the commit dialog, the primary button, and the push dialog. A successful pull reports how many commits, files, and added/removed lines came down; an up-to-date pull says so explicitly; and missing remotes, branches without an upstream, overwritten local changes, merge conflicts, authentication failures, unreachable remotes, and timeouts each get a readable message. Built-in model rules now cover the Muse Spark 1.x family (1M context / 131k max output, with image, video, and audio input).
- 2026-10-11: Updated to ZCode v3.17.1 — the Archived tasks page now also enumerates every workspace present in the task index, fixing archived tasks from long-unopened projects being invisible there.
- 2026-10-11: Updated to ZCode v3.17.0 — archived tasks can now be deleted permanently: session messages, snapshots, and related files are removed and disk space reclaimed (irreversible), with per-task, per-project, and delete-all entries in the Archived tasks settings page.
- 2026-10-11: Updated to ZCode v3.16.5 — auto-archive now scans all known projects and adds a resident periodic sweep, fixing archived tasks that were missing from the list; settings gained a per-project Archived tasks page with restore, remove, and batch delete; `@` file search now cancels superseded queries and skips the full sort when the query is empty.
- 2026-10-7: Updated to ZCode v3.15.3 — fixed the update dialog flashing away on macOS before "Restart to update" could be clicked; unsigned builds now offer "Open download page" and link to the Release page for a manual install.
- 2026-10-2: Updated to ZCode v3.15.2 — reduced file-walk and Bash-parse overhead, tightened code-highlighting memory, and shortened the startup wait for the force-update check.
- 2026-9-30: Updated to ZCode v3.15.1 — the auto-update source and the startup force-update gate now use GitHub Releases, MCP conversation references were added to the `/` panel, and account, upgrade, suggested-prompt, and built-in provider entries were removed.
- 2026-9-30: Updated to ZCode v3.15.0, adding a session stats entry to the chat composer (model time, tool call time, average TTFT, output speed).
- 2026-9-23: Updated to ZCode v3.14.3.

## Setup

Install Git, Node.js **24.14.0**, and pnpm **10.33.2**. [mise.toml](mise.toml) is the source of truth for tool versions. Run all development and packaging commands below from the repository root.

```bash
pnpm bootstrap
```

`pnpm bootstrap` installs workspace dependencies, prepares local desktop runtime assets, and runs `build:bootstrap`.

The Agent CLI and runtime source code lives in [apps/zcode-cli/](apps/zcode-cli/) as a regular directory included when you clone this repository. No separate checkout or Git submodule initialization is required.

Additional setup and build commands:

| Command                        | Purpose                                                                                                                             |
| ------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------- |
| `pnpm install`                 | Install dependencies                                                                                                                |
| `pnpm prepare:desktop-runtime` | Prepare desktop runtime assets, including remote assets by default                                                                  |
| `pnpm prepare:remote-assets`   | Prepare remote runtime assets separately                                                                                            |
| `pnpm bootstrap:with-remote`   | Set up dependencies and local and remote assets, then build the relevant packages sequentially; skip the desktop application bundle |
| `pnpm build`                   | Recursively run each workspace package's build script, including its asset preparation steps                                        |

The default `bootstrap` skips remote asset preparation and is suitable for local desktop development. Run the corresponding preparation command when working with remote workspaces or validating remote distribution assets.

## Development and Usage

### Desktop

```bash
pnpm dev:desktop

# Use the test environment
pnpm dev:desktop:test
```

`pnpm dev:desktop` defaults to `pnpm dev:desktop:prod` and uses production service configuration. The startup script prepares local runtime assets, builds the desktop Agent, then starts Electron and source watchers.

Set `ZCODE_DATA_BASE_DIR` to use a separate development data directory. For example, on macOS / Linux:

```bash
ZCODE_DATA_BASE_DIR="$HOME/.zcode-dev-home" pnpm dev:desktop:test
```

### Web Development

Use development mode when editing Web or backend source code:

```bash
pnpm dev:web

# Set the backend workspace (macOS / Linux)
ZCODE_SERVER_WORKSPACE=/path/to/project pnpm dev:web
```

This starts both the Web development server (default: `http://localhost:5173`) and the backend (default: `http://localhost:3030`). Open the Web development server in your browser. `/ws` and general `/api` requests are proxied to the local backend; `/api/v1/oauth/token` is proxied separately to the configured product service.

After changing Agent source code, run `pnpm --filter @zcode/cli... build` and restart the service. To validate the complete distribution, extract and run it as described under Packaging → ZCode CLI distribution below.

### ZCode CLI distribution

The command-line distribution includes the TUI, Web client, and Agent behind one `zcode` command. With no arguments it starts the TUI; a leading `--web` starts Web mode; all other arguments go to the existing Agent CLI. Both modes run locally without Electron.

```bash
# Start the terminal UI by default
zcode

# Start the Web interface
zcode --web

# Set the project and port without opening a browser automatically
zcode --web --workspace /path/to/project --port 3030 --no-open

# Show CLI or Web options
zcode --help
zcode --web --help
```

In Web mode, it uses the current directory as the workspace, listens on `127.0.0.1` without token authentication by default, selects an available port, and opens a browser. Use the URL printed in the terminal and press `Ctrl+C` to stop the service. For LAN access, use `--host 0.0.0.0`; listening on a non-local address generates an access token by default. Use the token-bearing URL printed in the terminal. Set a token with `--token`, or disable token authentication with `--no-token`.

When starting the general Web service's HTTP entry directly, configure API/WebSocket authentication with `ZCODE_SERVER_AUTH_TOKEN`. When creating the service programmatically, use the `authToken` option.

See Packaging below for build instructions. `pnpm build:zcode` only creates the distribution; it does not replace an existing `zcode` on `PATH`. If the command still points to an older installation or another checkout, check it with `command -v zcode` on macOS / Linux or `where.exe zcode` on Windows.

### CLI Source Development

Use the source entry when developing the TUI or Agent:

```bash
pnpm --filter @zcode/cli dev --help
pnpm --filter @zcode/cli dev

# Build the CLI and its workspace dependencies
pnpm --filter @zcode/cli... build
node apps/zcode-cli/packages/cli/dist/zcode.cjs --help
```

This entry runs the Agent CLI directly and does not handle the distribution's `--web` switch. Use `pnpm dev:web` for Web development, or the extracted `bin/zcode.mjs` shown below to test the unified command.

## Configuration

The root [.env.example](.env.example) provides sample service URLs and build configuration. Copy it to `.env` as needed and place local overrides in `.env.local`. Select the Desktop development environment with `dev:desktop:test` or `dev:desktop:prod`.

| Setting                              | Purpose                                                                                 |
| ------------------------------------ | --------------------------------------------------------------------------------------- |
| `ZCODE_DATA_BASE_DIR`                | Base directory for application data, stored under its `.zcode/` subdirectory            |
| `ZCODE_SERVER_WORKSPACE`             | Workspace path for the Web backend                                                      |
| `ZCODE_BUILTIN_PROVIDER_CONFIG_FILE` | Path to a local provider configuration file; uses the built-in configuration when unset |
| `ZCODE_DIST_BASE_URL`                | Download base URL used by the CLI distribution installer                                |

Runtime variables can be set explicitly in the environment of the startup command. See [config/README.md](config/README.md) for the default configuration shipped with the client.

## Packaging

See [third-party/README.md](third-party/README.md) for notice generation, distribution checks, and where the notices are included in each distribution.

### Desktop

```bash
pnpm bundle:desktop

# Set the target platform and CPU architecture
pnpm bundle:desktop -- --os win --arch x64

pnpm bundle:desktop -- --help
```

The default target is macOS arm64, and the default output directory is `packages/desktop/dist/`. `--os` accepts `mac`, `win`, or `linux`; `--arch` accepts `x64` or `arm64`. Packaging and signing require the tools and configuration for the target platform.

### ZCode CLI distribution

Run `pnpm build:zcode` to build the CLI/TUI, backend, and Web client, collect the TUI native libraries, workers, and runtime dependencies, then assemble the distribution. Running the distribution still requires Node.js; use the version specified in `mise.toml`.

Before packaging, set the download base URL with `ZCODE_DIST_BASE_URL` in `.env`, `.env.local`, or the process environment, or pass it through `--base-url`. The URL below is a placeholder; replace it with your hosting URL when publishing:

```bash
pnpm build:zcode --base-url https://downloads.example.com/zcode/

# When ZCODE_DIST_BASE_URL is already configured
pnpm build:zcode

# Repackage existing Agent, backend, and Web build outputs
pnpm build:zcode --skip-build

# Show options for the version, output directory, and more
pnpm build:zcode --help
```

The version defaults to the root `package.json` version. Output is written to `dist/zcode/`:

- `releases/<version>/zcode-<version>.tar.gz`: runtime package.
- `releases/<version>/sha256.txt`: checksum file.
- `latest.json` and `install.sh`: version index and installer.

Upload the entire directory to the configured download base URL. The installer downloads the runtime package from that URL, installs it to `~/.zcode/runtime` by default, and creates the `zcode` command in `~/.local/bin`. Override these directories with `ZCODE_DIST_HOME` and `ZCODE_DIST_BIN_DIR`, respectively.

Existing Lite users should switch to the new build command, environment variables, and installer. Installation does not remove old Lite directories or migrate/delete session data.

To test a packaged build locally, extract and run it directly without uploading or installing it:

```bash
zcode_version=$(node -p "require('./dist/zcode/latest.json').version")
mkdir -p dist/zcode/debug
tar -xzf "dist/zcode/releases/$zcode_version/zcode-$zcode_version.tar.gz" \
  -C dist/zcode/debug
# Start the TUI by default
node dist/zcode/debug/zcode/bin/zcode.mjs

# Start Web mode
node dist/zcode/debug/zcode/bin/zcode.mjs --web \
  --workspace "$PWD" --port 3030 --no-open
```

Open `http://127.0.0.1:3030` to validate the complete flow, with one backend serving the Web pages and running the Agent. The port must be available; if `pnpm dev:web` is already running, choose another `--port`.

## Repository Structure

| Directory                                            | Responsibility                                                                          |
| ---------------------------------------------------- | --------------------------------------------------------------------------------------- |
| `packages/desktop`                                   | Electron Main, Host, Renderer, and desktop packaging                                    |
| `packages/web`                                       | Web client                                                                              |
| `packages/server`                                    | HTTP / WebSocket services and remote connections                                        |
| `packages/zcode-server-cli`                          | Standalone server startup and process management                                        |
| `packages/ui`                                        | Shared React components, hooks, and Zustand state                                       |
| `packages/services`                                  | Business services and persistence                                                       |
| `packages/shared`, `packages/rpc`, `packages/client` | Shared protocols and types, RPC framework, and Agent client SDK                         |
| `packages/provider`, `packages/provider-node`        | Common provider capabilities and Node implementations                                   |
| `apps/zcode-cli`                                     | Agent CLI, TUI, runtime, and tools                                                      |
| `scripts`, `config`, `third-party`                   | Build and maintenance scripts, built-in configuration, and third-party notice materials |

## Project Notice

See [NOTICE.md](NOTICE.md) for feature and promotion scope, maintenance policy, execution and data risks, licensing, and third-party copyright information.
