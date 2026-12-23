```
██╗   ██╗ ██████╗ ██╗      ██████╗ ██████╗  ██████╗ ██╗  ██╗
╚██╗ ██╔╝██╔═══██╗██║     ██╔═══██╗██╔══██╗██╔═══██╗╚██╗██╔╝
 ╚████╔╝ ██║   ██║██║     ██║   ██║██████╔╝██║   ██║ ╚███╔╝
  ╚██╔╝  ██║   ██║██║     ██║   ██║██╔══██╗██║   ██║ ██╔██╗
   ██║   ╚██████╔╝███████╗╚██████╔╝██████╔╝╚██████╔╝██╔╝ ██╗
   ╚═╝    ╚═════╝ ╚══════╝ ╚═════╝ ╚═════╝  ╚═════╝ ╚═╝  ╚═╝
```

**Let your AI go full send. Your home directory stays home.**

Docs: [yolobox.dev](https://yolobox.dev)

Changelog: [CHANGELOG.md](CHANGELOG.md)

Run [Claude Code](https://claude.ai/code), [Codex](https://openai.com/codex/), [Kimi Code](https://github.com/MoonshotAI/kimi-code), Gemini, Antigravity, OpenCode, Copilot, Pi, or any AI coding agent in "yolo mode" without nuking your home directory.

## The Problem

AI coding agents are incredibly powerful when you let them run commands without asking permission. But one misinterpreted prompt and `rm -rf ~` later, you're restoring from backup (yea right, as if you have backups lol).

## The Solution

`yolobox` runs your AI agent inside a container where:

- your project directory is mounted at its real path, such as `/Users/you/project`
- the agent has full permissions and sudo inside the container
- your home directory is not mounted unless you explicitly opt in
- persistent volumes keep tools, configs, and sessions across runs
- Claude, Codex, and Kimi Code get built-in yolobox guidance so they can understand the sandbox they are running in

The AI can go absolutely wild inside the sandbox. Your actual home directory? Untouchable.

## Quick Start

```bash
# Install via Homebrew
brew install finbarr/tap/yolobox

# Or install via script
curl -fsSL https://raw.githubusercontent.com/finbarr/yolobox/master/install.sh | bash
```

On Windows, `yolobox` works from PowerShell and runs in a Podman machine or a WSL 2 distro such as Ubuntu, with no compiled Windows program involved. Install from PowerShell:

```powershell
irm https://raw.githubusercontent.com/finbarr/yolobox/master/windows/install.ps1 -OutFile "$env:TEMP\yolobox-install.ps1"
powershell -ExecutionPolicy Bypass -File "$env:TEMP\yolobox-install.ps1"
```

See [Windows](https://yolobox.dev/getting-started#windows) for requirements and details.

Homebrew installs bash and zsh completions automatically. For script installs, see [shell completions](https://yolobox.dev/getting-started#shell-completions).

Then from any project:

```bash
cd /path/to/your/project
yolobox claude    # Let it rip
```

Other AI shortcuts work the same way:

```bash
yolobox codex
yolobox gemini
yolobox kimi
yolobox agy
yolobox antigravity
yolobox opencode
yolobox copilot
yolobox pi
```

Set `default_harness = "codex"` to make bare `yolobox` launch Codex. Use `yolobox shell` when you want a manual shell, and `yolobox run <cmd...>` when you want one command in the sandbox.

Full install and runtime details live in [Installation & Setup](https://yolobox.dev/getting-started). Command examples live in [Commands](https://yolobox.dev/commands).

## What's in the Box?

The base image comes with AI CLIs, Codex and Claude ACP adapters, Node.js, Python, Go, Bun, build tools, Git, GitHub CLI, ripgrep, fd, fzf, jq, vim, RTK, and the usual practical bits.

Need something else? The agent has sudo.

Inside yolobox, supported AI CLIs are wrapped to skip permission prompts. No confirmations, no guardrails. Just pure unfiltered AI, the way nature intended.

The base image disables Codex's built-in analytics by default. Explicit Codex settings can override that default.

For an ACP client or editor, use `yolobox run codex-acp` or `yolobox run claude-agent-acp` as its stdio agent command. The adapters bundle compatible engines and use the client's permission modes; yolobox's CLI YOLO wrappers and `--no-yolo` do not control them. Existing config sync and authentication options apply. See [ACP clients](https://yolobox.dev/commands#acp-clients) for launch examples.

Image pull and custom-image build progress goes to stderr, leaving stdout and piped stdin for the container command, including during ACP startup.

For the full tool list, YOLO-mode wrapper table, RTK notes, npm package freshness policy, and bundled CLI upgrade behavior, see [What's in the Box](https://yolobox.dev/whats-in-the-box).

## Project Customization

If one project needs extra tools or environment variables, add a small project config instead of forking the whole base image:

```toml
# .yolobox.toml
env = ["CODEX_HOME=/home/yolo/.codex-account"]

[customize]
packages = ["default-jdk", "maven"]
```

Then run normally:

```bash
yolobox run mvn --version
```

Project-level customization can also layer a Dockerfile fragment on top of the base image. The first run builds a derived image; later runs reuse it until the base image or customization inputs change.

Use container paths for env values because they are passed directly to the process inside yolobox. `env` values are passed to the runtime verbatim; nothing in them is interpreted.

To hand the sandbox a *different* value than the host uses under the same name — a read-only token instead of your real one — alias it with `env_from_host` (or `--env-from-host KEY=HOST_VAR`):

```toml
# .yolobox.toml
env_from_host = ["GH_TOKEN=YOLOBOX_READONLY_GH_TOKEN"]
```

The alias owns that variable: it suppresses automatic passthrough and `--gh-token` for the same key, and yolobox refuses to start if the host variable is unset, so the token it replaces can never leak in by accident.

See [Configuration](https://yolobox.dev/configuration) for project env settings, and [Project-Level Customization](https://yolobox.dev/customizing) for package installs, Dockerfile fragments, rebuild behavior, upgrade behavior, and fully custom images.

## Common Workflows

```bash
yolobox setup                         # Configure global defaults
yolobox config                        # Show resolved config for this project
yolobox claude --docker --gh-token    # Give the agent Docker and GitHub access
yolobox claude --claude-config --no-claude-auth # Share config, keep the box login independent
yolobox copilot --copilot-config        # Share Copilot settings, login, and session history
yolobox codex --instructions ./review.md # Give a fresh session extra Markdown instructions
yolobox codex --rtk                   # Enable RTK command-output compression
yolobox run --no-network make test    # Run one command with no network
yolobox fork --name bruno codex       # Give an agent its own project copy
yolobox upgrade                       # Update binary and pull the latest image
yolobox update-agents                 # Update AI CLIs and ACP adapters in the persistent box
yolobox reset --force                 # Remove yolobox volumes from the configured runtime
```

Reset works with Docker, Podman, and Apple container. It removes only existing yolobox volumes and succeeds when none remain. `yolobox uninstall --force` also cleans up those volumes before removing the binary and global config; a runtime failure stops uninstall so it can be retried. Add `--keep-volumes` to uninstall while preserving runtime data.

The image bundles OpenCode v2 (`@opencode/cli`). `yolobox update-agents opencode` also installs v2, removing the old `opencode-ai` package from the persistent npm prefix first to avoid a launcher conflict. Installs explicitly allow the required postinstall script. Existing user-installed v1 copies remain in place until you update them; pulling a new image alone does not replace persistent tools.

OpenCode v2 keeps the `opencode` command and existing config locations. Back up your setup before switching: v1 plugins and server API integrations need migration. See the [upstream migration guide](https://opencode.ai/v2/docs/migrate-v1).

`--claude-config` incrementally syncs durable Claude settings and live-mounts host `~/.claude/projects` read/write so session resume history stays current. `--no-claude-auth` keeps the box login independent, but does not make that project-history mount read-only. `--copilot-config` does the same for GitHub Copilot CLI: it syncs durable `~/.copilot` settings, agents, skills, and MCP config, forwards the host Copilot login as `COPILOT_GITHUB_TOKEN`, and live-mounts `~/.copilot/session-state` read/write; add `--no-copilot-auth` to keep the box's Copilot login independent.

Automatic RTK setup applies the supported CLI integrations without prompting, including on first OpenCode startup, and leaves telemetry disabled unless you opt in interactively from inside the box with `rtk telemetry enable`.

Use `--instructions FILE` with `yolobox claude` or `yolobox codex` to add one Markdown file to a fresh session's instructions. [Session instructions](https://yolobox.dev/commands#session-instructions)

- `yolobox volume backup FILE` saves the home volume. Restore an archive into a new volume and select it with `--home-volume`. [Home volume backups](https://yolobox.dev/commands#back-up-and-restore-a-home-volume)
- `yolobox codex --scratch --reuse-login` starts a fresh box with the current access token from your regular box. Claude supports the same option. [Scratch logins](https://yolobox.dev/commands#reuse-a-login-in-a-scratch-box)
- `yolobox shell --gitlab-proxy gitlab.com/group/project` gives `glab` read access to one project through the host. [GitLab proxy](https://yolobox.dev/gitlab-proxy)

The detailed references are intentionally in the docs site:

- [Commands](https://yolobox.dev/commands): shortcuts, maintenance commands, `fork`, and examples
- [Configuration](https://yolobox.dev/configuration): global config, project config, copied instructions, env passthrough, and context manifests
- [Flags](https://yolobox.dev/flags): every flag, compatibility note, and runtime passthrough detail
- [Recipes](https://yolobox.dev/recipes): parallel agents and webapp routing

## Philosophy: It's the AI's Box, Not Yours

yolobox is designed for AI agents, not humans. You launch the AI and let it work.

The agent has sudo inside the container. If it needs a compiler, database, package, or framework, it can install one. Named volumes preserve that setup across sessions, so you do not have to turn the README into a hundred-line package matrix. Point it at your project and let it cook.

By default, boxes using the same runtime and architecture share their persistent home, cache, and output volumes, including concurrent rootless Podman boxes on SELinux hosts. Use `--home-volume` to select a different home or `--scratch` for a run without shared volumes.

## Security Model

yolobox is protection from accidents, not a magic anti-container-escape theorem.

It helps protect your home directory, SSH keys, dotfiles, unrelated projects, and most host filesystem state from careless destructive commands. It does not protect the project directory you mounted, secrets you explicitly forward, host actions you explicitly bridge, or the host kernel from runtime escape vulnerabilities.

For a tighter box, combine flags such as:

```bash
yolobox claude --no-network --no-env-passthrough --readonly-project --exclude ".env*" --exclude "secrets/**"
```

If you are worried about hostile code rather than careless code, use stronger isolation such as rootless Podman or a VM. The full threat model and hardening options are in [Security Model](https://yolobox.dev/security).

## Development

```bash
make build
make test
make lint
make image
```

Contributor workflow, docs-site commands, versioning, and release rules live in [Contributing](https://yolobox.dev/contributing).

## License

MIT
