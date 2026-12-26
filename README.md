# Flashduty CLI

English | [中文](README_zh.md)

[![License](https://img.shields.io/github/license/flashcatcloud/flashduty-cli?style=flat-square&color=24bfa5&label=License)](LICENSE)
[![Release](https://img.shields.io/github/v/release/flashcatcloud/flashduty-cli?style=flat-square&color=24bfa5)](https://github.com/flashcatcloud/flashduty-cli/releases)
[![CI](https://img.shields.io/github/actions/workflow/status/flashcatcloud/flashduty-cli/ci.yml?style=flat-square&branch=main&label=CI)](https://github.com/flashcatcloud/flashduty-cli/actions)
[![Go Report Card](https://goreportcard.com/badge/github.com/flashcatcloud/flashduty-cli?style=flat-square)](https://goreportcard.com/report/github.com/flashcatcloud/flashduty-cli)

**Flashduty CLI** (`flashduty`) is the official open-source command-line tool for [Flashduty](https://www.flashduty.com), the incident management and on-call platform. From a terminal, a shell script, or an AI coding agent you can triage incidents and alerts, query on-call schedules, publish status page updates, manage monitors and RUM, and drive the AI SRE.

[Website](https://www.flashduty.com) · [CLI documentation](https://docs.flashduty.com/en/developer/cli) · [API reference](https://docs.flashduty.com/en/openapi/introduction) · [Console](https://console.flashcat.cloud) · [Blog: a CLI for humans and agents](https://www.flashduty.com/en/now/blog/flashduty-cli) · [Releases](https://github.com/flashcatcloud/flashduty-cli/releases)

## Highlights

- **The whole public API.** Every public Flashduty API operation has a command, generated from the OpenAPI spec through the [go-flashduty](https://github.com/flashcatcloud/go-flashduty) SDK. Common workflows (incidents, alerts, on-call, status pages) also get hand-tuned commands with shorter flags and readable tables.
- **Predictable names.** An API path maps directly to a command: `POST /incident/merge` is `flashduty incident merge`, and `POST /status-page/change/create` is `flashduty status-page change-create`.
- **Built for scripts and agents.** Output as `table`, `json`, or `toon` (compact, fewer tokens). Structured output carries every row and field the API returned. `--fields` projects rows to the fields you need.
- **One binary.** macOS, Linux, and Windows on amd64 and arm64. `flashduty update` upgrades in place.

## Setup

| Item | Value |
|---|---|
| Install script | macOS, Linux: `https://static.flashduty.com/flashduty-cli/install.sh`. Windows (PowerShell): `https://static.flashduty.com/flashduty-cli/install.ps1` |
| Install location | The directory of the `flashduty` already on `PATH`, else `/usr/local/bin`; when that needs a sudo password the script can't ask for, `~/.local/bin`. Windows: `~\.flashduty\bin`. See [Installer options](#installer-options) |
| Manual download | [GitHub Releases](https://github.com/flashcatcloud/flashduty-cli/releases): extract the archive and put `flashduty` on `PATH` |
| Sign in | `flashduty login --browser`: OAuth in a browser on the same machine (the sign-in returns to `127.0.0.1`); waits up to 5 minutes. Add `--no-browser` (or pass `--no-browser` alone) to print the sign-in URL without launching a browser automatically. `flashduty login --device`: for a host without a browser (SSH, a container, an agent sandbox); prints a URL and a short code, you open the URL on any device where you are signed in to the console, check the code and approve; waits up to 10 minutes. `flashduty login --app-key`: type an APP key (console: My → APP Key) at a hidden prompt. Plain `flashduty login` asks which; without a terminal it uses `--device` |
| Scripts and CI | Set `FLASHDUTY_APP_KEY` instead of logging in. Which credential wins: [Authentication and configuration](#authentication-and-configuration) |
| Private deployment | `--base-url`, `FLASHDUTY_BASE_URL`, or `flashduty config set base_url <url>` (default `https://api.flashcat.cloud`); log in after setting it |

### Install and sign in

```bash
curl -sSL https://static.flashduty.com/flashduty-cli/install.sh | sh   # Windows: irm https://static.flashduty.com/flashduty-cli/install.ps1 | iex
flashduty login
flashduty whoami
```

To let an AI coding agent (Claude Code, Codex, Cursor, Gemini CLI, …) use the CLI, also install its `flashduty` skill for the agents detected on this machine (needs Node.js):

```bash
npx skills add flashcatcloud/flashduty-cli -y -g
```

### Ask your agent to set it up

Paste this into an agent that can run shell commands, such as Claude Code, Codex, or Cursor in agent mode:

```text
Install the Flashduty CLI and its agent skill on this machine, then sign me in.
1. Install the CLI. macOS/Linux: curl -sSL https://static.flashduty.com/flashduty-cli/install.sh | sh
   Windows PowerShell: irm https://static.flashduty.com/flashduty-cli/install.ps1 | iex
   If the installer says its directory is not on PATH, call flashduty by the full path it printed.
2. Install the skill: npx skills add flashcatcloud/flashduty-cli -y -g
3. Run flashduty login --browser if this machine has a browser I can see; otherwise run flashduty login --device. --browser opens my browser and waits up to 5 minutes; show me the URL it prints in case no browser opens. --device prints a URL and a code: show me both, I approve on my own device, and it waits up to 10 minutes. If your shell would time the command out sooner, run it in the background.
4. Run flashduty whoami and tell me the account and member it shows.
Never ask me to paste an APP key into this chat.
```

## Installer options

| Variable | Description | Default |
|----------|-------------|---------|
| `FLASHDUTY_VERSION` | Install a specific version (e.g. `v1.5.12`) | latest |
| `FLASHDUTY_INSTALL_DIR` | Install directory | see [Setup](#setup) |
| `FLASHDUTY_NO_COMPLETION` | Set to `1` to skip shell completion setup (`install.sh`) | unset |
| `INSTALLED_NAME` | Command name to install as, such as `fduty` | `flashduty` |
| `MIRROR_URL` | Release asset mirror (must be `https://`) | `https://static.flashduty.com/flashduty-cli` |

## Quick start

```bash
# Work with incidents
flashduty incident list --since 24h --severity Critical
flashduty incident info <incident_id>
flashduty incident ack <incident_id>
flashduty incident merge <target_id> --source <id1>,<id2>   # sources are closed and kept
flashduty incident close <incident_id>

# Who is on call, and what changed?
flashduty oncall who
flashduty change list --since 2h

# Explore any area
flashduty status-page --help
```

## Command groups

Run `flashduty <group> --help` for the commands in a group, and `flashduty <group> <command> --help` for flags and examples. The [CLI documentation](https://docs.flashduty.com/en/developer/cli) walks through the common workflows.

| Area | Groups |
|------|--------|
| On-call | `incident`, `alert`, `alert-event`, `change`, `channel`, `route`, `oncall`, `schedule`, `calendar`, `integration`, `webhook`, `enrichment`, `field`, `template`, `insight`, `status-page` |
| Monitors | `monit`, `monit-query`, `datasource` |
| RUM | `rum`, `sourcemap` |
| AI SRE | `safari`, `session`, `automation` |
| Platform | `account`, `member`, `person`, `team`, `role`, `audit` |
| CLI | `login`, `logout`, `whoami`, `config`, `update`, `version`, `completion` |

### Integration scope

Use `flashduty integration …` for public integrations managed in the integration center. Use `flashduty channel integration-…` for dedicated alert integrations owned by one channel:

```bash
flashduty integration list --fields integration_id,name,plugin_type
flashduty channel integration-list --channel-id 20001 --fields integration_id,channel_id,name,plugin_type
```

Public integration instances require integration permissions. Dedicated reads accept Channels Read, Channels Manage, or Integrations Read and require visibility of the owning channel; dedicated writes require Channels Manage and management access to that channel. The shared `integration type-list` catalog accepts these three read permissions; scoped App Keys must allow `integration.api:read:typeList`. Choose by ownership, not by the numeric ID. Both use the management App Key, and a permission failure never switches command families. The bundled Agent Skill explains selection, discovery, and confirmed changes.

### Request bodies

Generated commands expose each top-level request field as a typed flag, and take the full JSON body through `--data` (`--data -` reads stdin). Positional arguments and typed flags override the matching keys in `--data`, so nested objects and arrays go in `--data` while scalars stay readable:

```bash
flashduty status-page change-create <page_id> --type incident \
  --title "API latency elevated" --status investigating \
  --data '{"updates":[{"status":"investigating","description":"Investigating.","component_changes":[{"component_id":"<component_id>","status":"degraded"}]}]}'
```

## Authentication and configuration

Each `flashduty login` replaces the credential saved before; `flashduty logout` removes it. A browser sign-in refreshes its access token automatically; when the refresh token can no longer be used, commands ask you to run `flashduty login` again.

Credentials are resolved in this order:

1. `--app-key` flag (hidden, for scripting)
2. `FLASHDUTY_APP_KEY` environment variable
3. `~/.flashduty/config.yaml`, written by `flashduty login` with `0600` permissions: a browser sign-in or an APP key. A sign-in is only used against the base URL it was made for.

```yaml
base_url: https://api.flashcat.cloud
app_key: your_app_key        # after flashduty login --app-key
# or, after flashduty login:
# oauth: {base_url: ..., token_endpoint: ..., access_token: ..., refresh_token: ..., expiry: ...}
```

```bash
flashduty whoami                   # Identity and the credential in use
flashduty config show              # Print current config (key masked)
flashduty config set app_key KEY   # Set the APP key
flashduty config set base_url URL  # Override the API endpoint
```

| Environment variable | Purpose |
|----------------------|---------|
| `FLASHDUTY_APP_KEY` | APP key |
| `FLASHDUTY_BASE_URL` | API endpoint (default `https://api.flashcat.cloud`) |
| `FLASHDUTY_NO_UPDATE_CHECK=1` | Disable the daily background update check |
| `FLASHDUTY_UPDATE_BASE_URL` | Mirror used by `flashduty update` and the update check |

When an AI coding tool such as Claude Code, Codex, Cursor, Gemini CLI or Qwen Code runs the CLI, API requests add the tool's name to the User-Agent, for example `flashduty-cli/1.6.2 Coding-Agent/claude-code`. Only the name is sent, never prompts, files, paths or other content. It tells requests from AI tools apart from commands people type, which helps measure usage and troubleshoot. Any tool can name itself by setting `AI_AGENT`; nothing is added when no tool is detected.

## Global flags

| Flag | Description |
|------|-------------|
| `--output-format` | `table` (default), `json`, or `toon` |
| `--json` | Alias for `--output-format json` |
| `--no-trunc` | Do not truncate long fields in table output |
| `--fields` | Keep only these comma-separated top-level fields in `json`/`toon` output: each row of a list, or the keys of a single record |
| `--base-url` | Override the API base URL |
| `--version` | Print the version (same as `flashduty version`) |

## Output formats

- **Table** (default): aligned columns for people; long fields are truncated unless `--no-trunc` is set.
- **JSON** (`--json`): for `jq` and scripts, e.g. `flashduty incident list --json | jq '.[].title'`.
- **TOON** (`--output-format toon`): [Token-Oriented Object Notation](https://github.com/toon-format/toon-go). It drops the keys JSON repeats on every row, so lists cost far fewer tokens. Use it when an LLM or agent reads the output.

Structured output (`json`/`toon`) is never shortened: every row of the returned page and every field come back in full. Use `--fields` to keep only the fields you need. A list prints one page; when `total` or `has_next_page` says more exist, a stderr note says so and `--page` fetches the rest.

Commands that query a time range print the window they actually sent on stderr, in the local timezone, e.g. `note: window 2026-10-08T14:00:00+08:00..2026-10-09T14:00:00+08:00 (1d, ended now)`. stdout stays pure `json`/`toon`. `incident list --progress Triggered,Processing` and `alert list --active` default to the last 30 days when `--since` is not given, since open records can be older than a day.

An unknown flag or command error lists the closest valid names and the valid choices at that level.

## Updating

```bash
flashduty update           # Install the latest release in place
flashduty update --check   # Only report whether a newer release exists
```

## Development

Requires Go 1.26+ (see `go.mod`). golangci-lint is installed by the Makefile.

```bash
make build        # Build bin/flashduty
make test         # Run tests with the race detector
make check        # fmt, lint, test, build
make gen-cards    # Regenerate the command fences in skills/flashduty/reference
make check-cards  # Check those fences against the real command tree
make help         # All targets
```

Generated commands live in `internal/cli/zz_generated_*.go` and are produced by `go run ./internal/cmd/cligen` from the OpenAPI spec bundled with go-flashduty. Hand-written commands live next to them. When a hand-written command takes a generated command's name, `TestCuratedCommandsCoverRequestFields` requires it to still expose every request field of that API.

| Dependency | Purpose |
|------------|---------|
| [go-flashduty](https://github.com/flashcatcloud/go-flashduty) | Flashduty API client, generated from the OpenAPI spec |
| [cobra](https://github.com/spf13/cobra) | Command framework |
| [toon-go](https://github.com/toon-format/toon-go) | TOON output |
| [yaml.v3](https://pkg.go.dev/gopkg.in/yaml.v3) | Config file |
| [x/term](https://pkg.go.dev/golang.org/x/term) | Masked APP key input |

## Related projects

- [go-flashduty](https://github.com/flashcatcloud/go-flashduty): Go SDK for the Flashduty API
- [flashduty-mcp-server](https://github.com/flashcatcloud/flashduty-mcp-server): MCP server for Flashduty
- [terraform-provider-flashduty](https://github.com/flashcatcloud/terraform-provider-flashduty): Terraform provider for Flashduty resources

## Contributing

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request, and note our [Code of Conduct](CODE_OF_CONDUCT.md).

- [Report a bug or request a feature](https://github.com/flashcatcloud/flashduty-cli/issues/new/choose)
- [Get help and support](SUPPORT.md)
- [Report a security vulnerability](SECURITY.md)

## License

MIT. See [LICENSE](LICENSE).
