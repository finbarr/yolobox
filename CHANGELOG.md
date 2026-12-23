# Changelog

All notable changes to yolobox are documented here.

This changelog was backfilled from Git tags, annotated tag messages, and commit
history. Versions are listed newest first. There is no `v0.6.0` entry because
there is no `v0.6.0` tag in this repository.

## Unreleased

### Added

- Windows support from PowerShell, with no compiled Windows program: `windows/install.ps1` installs the Linux yolobox and a wrapper (`yolobox.ps1`) that runs it inside WSL 2, in either a Podman machine or a regular distro such as Ubuntu. The installer offers to install Podman in the distro when it is missing. The wrapper translates drive paths (`D:\x` → `/mnt/d/x`), reads config from the Windows profile, forwards API keys, and routes `yolobox upgrade` and `yolobox uninstall --force` through the installer.
- `YOLOBOX_HOST_HOME` points host config lookups (agent config sync, `.gitconfig`, global config, `~` in user paths) at another home without changing `HOME`. The Windows wrapper uses it for the Windows profile.
- With `--open-bridge`, a yolobox running inside WSL opens URLs in the Windows default browser.

### Fixed

- Inside WSL, runtime detection skips the `docker` script that Docker Desktop leaves on the Windows PATH, which only prints an error in distros without Docker Desktop integration.

## v0.19.14 - 2026-11-27

### Added

- Added `--instructions FILE` to pass extra Markdown instructions to a fresh Claude or Codex session.
- Added home volume backup and restore on Docker and Podman, with `--home-volume` to select a restored home.
- Added `--scratch --reuse-login` to reuse an unexpired Claude or Codex box login without copying its refresh token.
- Added an opt-in read-only GitLab proxy for one project and bundled `glab` in the base image.

### Changed

- Disabled Codex's built-in analytics by default in the base image. Explicit Codex settings can override this default.

### Fixed

- Made documentation headings readable in light mode.

## v0.19.13 - 2026-10-31

### Changed

- Switched the bundled OpenCode CLI and `yolobox update-agents opencode` to OpenCode v2 (`@opencode/cli`), with its required npm postinstall script enabled. The updater removes the old `opencode-ai` package from the persistent npm prefix before installing v2 to avoid a launcher conflict; config, credentials, and session data are left in place.
- Existing user-installed OpenCode v1 copies remain until explicitly updated. OpenCode v2 uses the same command and config locations; back up your setup and migrate v1 plugins and server API integrations using the [upstream migration guide](https://opencode.ai/v2/docs/migrate-v1).

## v0.19.12 - 2026-10-27

### Fixed

- Fixed concurrent rootless Podman boxes losing access to their shared home, cache, and output volumes on SELinux hosts, including macOS Podman machine. Persistent volumes now use a shared SELinux label while retaining ownership repair for older volumes.

## v0.19.11 - 2026-10-23

### Fixed

- Fixed `yolobox reset --force` with Apple container by using compatible volume listing and deletion commands. Reset removes only existing matching volumes, handles empty or partially populated stores, and reports listing/deletion failures.
- Made uninstall clean up volumes with the configured runtime before removing global config/cache and the binary, preserving the installation when runtime cleanup fails. `--keep-volumes` skips runtime access.

## v0.19.10 - 2026-10-19

### Fixed

- Kept `podman build`/`docker build` and image pull progress off stdout, so `yolobox run codex-acp` and `yolobox run claude-agent-acp` no longer inject it into the ACP client's protocol stream. Image preparation now reports on stderr with every other yolobox message.
- Reserved piped stdin for the container command during image preparation, so a pull or build cannot consume the client's first request.

## v0.19.9 - 2026-10-18

### Fixed

- Fixed first-launch OpenCode startup with `--rtk` waiting for input at an invisible RTK integration setup prompt.

## v0.19.8 - 2026-10-17

### Fixed

- Fixed OpenCode failing to launch in the base image when npm blocks its required postinstall script.
- Preserved OpenCode launchability after `yolobox update-agents opencode` and added OpenCode to the container smoke tests.

## v0.19.7 - 2026-10-06

### Added

- Added `yolobox completion bash|zsh` to print host-side shell completion scripts for subcommands, AI shortcuts, flags, and common flag values. The Homebrew formula now installs bash and zsh completions automatically.

## v0.19.6 - 2026-10-06

### Added

- Added `--copilot-config` / `copilot_config = true` to incrementally sync host GitHub Copilot CLI config, forward the host Copilot login as `COPILOT_GITHUB_TOKEN`, and live-mount `~/.copilot/session-state` for resume continuity. Explicit credentials and supported tokens forwarded through `--gh-token` take precedence, and concurrent runs keep their selected session storage.
- Added `--no-copilot-auth` / `no_copilot_auth = true` to sync Copilot settings while keeping the box's Copilot login independent.

## v0.19.5 - 2026-10-05

### Added

- Bundled the Claude and Codex Agent Client Protocol (ACP) adapters for external ACP clients. Run them with `yolobox run claude-agent-acp` or `yolobox run codex-acp`; the corresponding `update-agents claude` and `update-agents codex` targets also refresh their adapters in the persistent home volume. ACP clients control permission modes independently of yolobox's normal CLI YOLO wrappers.

### Fixed

- Made `make lint` propagate failures from an installed `golangci-lint` instead of treating them as a missing linter.

## v0.19.4 - 2026-08-28

### Fixed

- Made `--ssh-agent` runtime-aware on macOS: Podman machine now fails with actionable guidance instead of mounting a Docker Desktop or Colima VM socket, forwarding setup failures no longer silently launch without the requested agent, and `--no-ssh-agent` can override a configured default for Podman runs.

## v0.19.3 - 2026-08-27

### Fixed

- Let Claude Code's native installer own its persistent launcher so `claude update` and `yolobox update-agents claude` activate the installed version and can clean up superseded downloads. Existing image-owned launchers are migrated without replacing other user-managed launchers.

## v0.19.2 - 2026-08-26

### Fixed

- Made `--claude-config` startup incremental instead of deleting, recopying, and recursively rechowning the full host config tree. Claude project history is now live-mounted for resume continuity, volatile debug data is skipped, valid container credentials survive when the host has none, and `--no-claude-auth` isolation remains intact.

## v0.19.1 - 2026-08-25

### Fixed

- Prevented first-time RTK setup from hanging agent startup on a hidden telemetry consent prompt; telemetry remains disabled unless the user opts in interactively inside the box.

## v0.19.0 - 2026-08-17

### Added

- Added `--platform` flag and `platform` config key to run the container under emulation (e.g. `linux/amd64` on Apple Silicon), passed through to runtime `run`, `pull`, and custom-image `build`.
- Persistent volumes are now kept per architecture: the native architecture keeps the legacy `yolobox-home`/`yolobox-cache`/`yolobox-output` names, while emulated architectures get suffixed volumes (e.g. `yolobox-home-amd64`), so native and emulated sessions no longer share `/home/yolo`. The architecture comes from a single effective platform — `--platform`/`platform`, a `--platform` entry in `runtime_args`, or `DOCKER_DEFAULT_PLATFORM` (ignored for Apple `container`, which cannot act on it) — so the architecture that runs always matches the volumes that are mounted.
- Added `--platform` to `yolobox reset` to wipe a single architecture's volumes; without it, reset now discovers and removes yolobox volumes for all architectures (including `yolobox-output`, which was previously missed).
- The context manifest now reports the effective platform and container architecture, so in-box guidance sees the same resolved launch context as the runtime.
- Added `env_from_host = [...]` config entries and `--env-from-host KEY=HOST_VAR` to set a container environment variable from a differently named host variable, for example mapping a read-only host token into `GH_TOKEN` inside the container. `env` and `--env` values remain verbatim. An alias owns its container variable: automatic passthrough and `--gh-token` are suppressed for that key, setting the same key in both `env` and `env_from_host` is rejected, and an unset host source aborts the run instead of falling back to the variable the alias replaces.
- Added `--no-claude-auth` / `no_claude_auth = true` for `--claude-config`, allowing host Claude settings to sync while the persistent box keeps an independent `/login` session.

### Fixed

- Stopped host Claude OAuth credentials, account identity, and automatic `CLAUDE_CODE_OAUTH_TOKEN` passthrough from overwriting container-local authentication when `--no-claude-auth` is enabled.

## v0.18.5 - 2026-07-19

### Added

- Added `--ensure-latest` to force-pull the configured base image before running and rebuild any derived custom image when the base changed.
- Added first-class Kimi Code support with a bundled CLI, the `yolobox kimi` shortcut, setup and default-harness integration, optional `~/.kimi-code` sync, persistent updates through `yolobox update-agents kimi`, and built-in yolobox guidance.

### Changed

- Clarified project-level `env` configuration across the README, docs site, and bundled orchestrator guidance.

## v0.18.4 - 2026-06-09

### Added

- Added `yolobox update-agents` to update Claude Code, Codex, Gemini, Antigravity, OpenCode, Copilot, and Pi inside the persistent yolobox home volume, with optional per-tool targets.

## v0.18.3 - 2026-06-02

### Added

- Added Antigravity CLI support with `yolobox agy` and `yolobox antigravity` shortcuts.
- Added YOLO-mode Antigravity wrappers that run `agy --dangerously-skip-permissions`.

### Changed

- Documented that `--gemini-config` also covers Antigravity config under `~/.gemini/antigravity-cli`.

## v0.18.2 - 2026-06-02

### Fixed

- Stopped resetting the Claude Code launcher to the image binary on every startup, so Claude self-upgrades in the persistent home volume survive later yolobox runs.
- Refreshed the Claude Code installer layer on each release image build so new yolobox images seed from the current upstream installer instead of a stale cached layer.

## v0.18.1 - 2026-05-20

### Changed

- Scoped npm package release-age gating to yolobox's own base-image build installs; runtime npm/npx commands and CLI self-updates are unrestricted by default.

### Added

- Added `--name` / `container_name` support for assigning a runtime container name.

## v0.18.0 - 2026-05-18

### Added

- Added opt-in RTK command-output compression for supported AI CLIs with `--rtk` or `rtk = true`.
- Added concise release summaries to update prompts and post-upgrade output.
- Added `yolobox upgrade --check` to inspect the latest release without changing the binary or image.

### Changed

- GitHub releases now use the curated `CHANGELOG.md` section for the release body so CLI update prompts can show human-written notes.
- Documented that releases must be tagged only from a clean, up-to-date `master` branch and pushed with the specific release tag.

## v0.17.1 - 2026-05-17

### Added

- Added this changelog.
- Added `YOLOBOX_TIMING=1` startup diagnostics for host-side and container entrypoint timing.

### Fixed

- Made Codex config sync incremental, installed `rsync` in the base image, skipped volatile log/state/cache/temp files, and live-mounted host Codex sessions so large host `~/.codex` trees are not recopied and rechowned on every yolobox start.

## v0.17.0 - 2026-05-16

### Added

- Added Pi agent support to the base image and CLI shortcuts.
- Added an option to disable automatic environment variable passthrough.
- Added a host URL open bridge for opening URLs from inside yolobox.
- Added configurable default harness support.
- Added npm package release-age gating for base image builds and runtime npm installs.

### Fixed

- Preserved Codex session timestamps when importing host Codex config, so resume lists keep their original ordering.

## v0.16.0 - 2026-05-08

### Added

- Added `--no-project` to skip the automatic project mount, workdir, `YOLOBOX_PROJECT_PATH`, and host UID/GID detection.
- Supported Docker-in-Docker and similar environments where the container CWD is not visible to the outer runtime host.

## v0.15.0 - 2026-05-04

### Added

- Added OpenCode config sync support.

## v0.14.2 - 2026-05-03

### Fixed

- Fixed a CI lint failure after the v0.14 release.

## v0.14.1 - 2026-05-03

### Fixed

- Fixed GitHub HTTPS authentication inside yolobox.

## v0.14.0 - 2026-05-03

### Added

- Added `yolobox fork`, a named full-folder copy workflow for running multiple agents against isolated copies of the same project.
- Added fork resume and discard workflows.
- Added fork metadata through environment variables and the runtime context manifest.
- Added fork-specific `COMPOSE_PROJECT_NAME` namespacing for Docker Compose resources.
- Added fork documentation and recipes, including local HTTPS routing guidance for web apps.
- Added host text clipboard bridging with `--clipboard`.

### Fixed

- Clarified the bundled yolobox skill helper path so agents do not look for helper scripts in the project checkout.

## v0.13.3 - 2026-04-26

### Fixed

- Fixed context script tests when Go is built with `-trimpath`.

## v0.13.2 - 2026-04-24

### Fixed

- Avoided creating yolobox runtime context manifest temp directories inside the project checkout.

## v0.13.1 - 2026-04-24

### Fixed

- Preserved a valid existing container Codex auth file when the imported host Codex config has no usable auth file.

## v0.13.0 - 2026-04-24

### Fixed

- Repaired zero-byte Codex auth files during startup so Codex does not abort on invalid JSON.
- Fixed docs site links for bundled skill source files.

## v0.12.1 - 2026-04-24

### Fixed

- Improved bundled yolobox skill project-access reporting.
- Trimmed the skill access report and clarified access field names.

## v0.12.0 - 2026-04-23

### Added

- Added built-in yolobox agent skills.

### Changed

- Updated Docker release GitHub Actions.

## v0.11.0 - 2026-04-14

### Added

- Added Codex config sync support.

## v0.10.6 - 2026-03-30

### Fixed

- Fixed rootless Podman named volume ownership.
- Fixed `/output` ownership so readonly-project runs can still write output files.

### Changed

- Improved yolobox.dev social-card metadata and SEO metadata.

## v0.10.5 - 2026-03-24

### Added

- Added the VitePress documentation site for yolobox.dev.
- Added GitHub Pages deployment for the docs site.
- Added generated brand assets and social-card assets.
- Added readonly project file filtering.

### Changed

- Refactored the yolobox CLI into logical files.
- Linked the README to the docs site.

## v0.10.4 - 2026-03-21

### Fixed

- Preserved `PATH` in the Docker socket regroup re-exec path.

## v0.10.3 - 2026-03-21

### Fixed

- Installed `bubblewrap` in the base image to suppress Codex startup warnings.

## v0.10.2 - 2026-03-21

### Changed

- Pinned Codex yolo-mode flags explicitly.

### Fixed

- Refreshed process groups after adding the container user to the Docker socket group.

## v0.10.1 - 2026-03-19

### Fixed

- Fixed TTY handling so non-interactive commands keep stdout and stderr separate.
- Preserved host socket permissions instead of mutating bind-mounted socket files.
- Kept setup defaults sourced from global config only.
- Stopped `yolobox upgrade` from pruning unrelated host images.
- Compared versions semantically instead of lexically.
- Aligned auto-forwarded environment variable documentation with the source list.

### Changed

- Replaced the Claude-specific repo guide with `AGENTS.md`.
- Refreshed GitHub Actions versions and CI settings.

## v0.10.0 - 2026-03-14

### Added

- Added build-time container customization for project-specific packages and Dockerfile fragments.

## v0.9.4 - 2026-03-12

### Fixed

- Added `--userns=keep-id` for rootless Podman bind mount permissions.
- Added SELinux labels to named volumes for Podman persistence on SELinux-enabled hosts.

## v0.9.3 - 2026-03-11

### Fixed

- Removed the default Ubuntu user from the base image to avoid UID 1000 collisions during UID remapping.

## v0.9.2 - 2026-03-08

### Fixed

- Preserved `PATH` through the UID-fix sudo call so yolo-mode wrappers remain active.

## v0.9.1 - 2026-03-07

### Fixed

- Matched the container user UID/GID to the host project directory owner for Colima and virtiofs bind mount access.

## v0.9.0 - 2026-03-01

### Added

- Added advanced container resource controls.
- Added issue templates and a pull request template.

### Changed

- Simplified runtime flags and added passthrough support.
- Synced runtime flag documentation with CLI behavior.
- Reused shared config merge logic in shell setup.

## v0.8.3 - 2026-02-27

### Fixed

- Used unique temp files for `--claude-config` so concurrent yolobox instances do not overwrite each other's mounted config.
- Collected and cleaned up temp paths created during run argument construction.

## v0.8.2 - 2026-02-27

### Fixed

- Pinned Claude Code to the image version during container startup.
- Added a smoke test for Claude version pinning.

## v0.8.1 - 2026-02-25

### Fixed

- Resolved symlinks in host config directories before mounting them into the container.

## v0.8.0 - 2026-02-25

### Added

- Added `--pod` support for joining a Podman pod.
- Added persistent Podman pod support.

### Fixed

- Isolated tests from host config so they do not depend on the developer machine's environment.

## v0.7.3 - 2026-02-24

### Fixed

- Resolved SSH agent socket paths inside the Docker VM on macOS.
- Fixed SSH agent socket permissions in the entrypoint.

## v0.7.2 - 2026-02-23

### Fixed

- Pruned dangling images after upgrade to reduce disk exhaustion from old image layers.

### Changed

- Switched Docker image builds to registry cache and optimized Dockerfile layer ordering.

## v0.7.1 - 2026-02-23

### Fixed

- Used VM-internal Docker socket paths on macOS.

### Changed

- Added stricter verification-before-commit guidance to the repo instructions.

## v0.7.0 - 2026-02-23

### Added

- Added automatic `CLAUDE_CODE_OAUTH_TOKEN` passthrough.
- Added host timezone auto-detection and forwarding.
- Added `--docker` for Docker socket forwarding and shared-network behavior.

### Fixed

- Waited for Docker image builds before updating the Homebrew formula.
- Gated releases on Docker image build completion.
- Preferred `/var/run/docker.sock` over runtime-specific host paths.
- Filtered Docker build cache artifacts out of release binary downloads.

### Changed

- Enabled GitHub Actions cache for Docker image builds.
- Added test gating and `go-version-file` usage in release CI.

## v0.6.1 - 2026-02-05

### Added

- Added `--gemini-config` to copy host Gemini CLI config into the container.

### Fixed

- Allowed global npm installs as the `yolo` user without `sudo`.

## v0.5.1 - 2026-01-31

### Added

- Extracted Claude OAuth credentials from macOS Keychain when copying Claude config.

### Fixed

- Clarified that yolobox flags must come after the subcommand.
- Stripped `installMethod` from copied `.claude.json` so Claude detects its container install correctly.

## v0.5.0 - 2026-01-27

### Fixed

- Passed tool-specific flags through shortcut commands such as `yolobox claude --resume`.

## v0.4.0 - 2026-01-27

### Added

- Added `--gh-token` for forwarding a GitHub CLI token.
- Added `--network` for joining explicit container networks.
- Documented network modes and the new GitHub token flag.

## v0.3.0 - 2026-01-23

### Added

- Added Apple `container` runtime support for macOS Tahoe and newer.
- Added a host-file staging workaround for Apple container file mount limitations.
- Added Apple container SSH agent forwarding support.

## v0.2.2 - 2026-01-22

### Changed

- Updated the Homebrew formula to use pre-built signed binaries instead of building from source.

## v0.2.1 - 2026-01-22

### Added

- Added Apple code signing and notarization for macOS release binaries.

## v0.2.0 - 2026-01-21

### Changed

- Mounted projects at their real host paths instead of `/workspace` for agent session continuity.
- Set `YOLOBOX_PROJECT_PATH` inside the container.
- Configured Git `safe.directory` and Claude trust for the real project path.

### Breaking Changes

- Existing sessions tied to `/workspace` no longer map to the project path used by new runs.

## v0.1.9 - 2026-01-21

### Added

- Added `--copy-agent-instructions` to copy global AI agent instruction files without copying full credentials or history.

## v0.1.8 - 2026-01-20

### Added

- Added Homebrew install instructions.
- Added automated Homebrew formula updates to the release workflow.

### Fixed

- Ran terminfo and wrapper setup as root during image builds.

### Changed

- Reordered README sections for a clearer user flow.
- Removed the initial GoReleaser/Homebrew implementation before adding the automated formula workflow.

## v0.1.7 - 2026-01-19

### Added

- Added Bun and modern CLI utilities to the base image.
- Added zsh shell support.
- Added the interactive setup wizard.
- Added tool shortcut commands.

### Fixed

- Suppressed the zsh first-run wizard.
- Showed the logo when using tool shortcuts.

### Changed

- Simplified and deduplicated README positioning copy.

## v0.1.6 - 2026-01-18

### Added

- Added `--git-config` to copy host Git config into the container.
- Added `--scratch` for ephemeral environments.
- Added fish shell support with auto-detection and Ghostty terminfo.
- Added documentation for customizing the Docker image.

### Fixed

- Aligned the Makefile image name with the CLI default.

### Changed

- Removed project config restrictions that had treated project-level config as a host security boundary.

## v0.1.5 - 2026-01-14

### Added

- Added Go and `uv` to the container image.
- Added GitHub Copilot CLI to the container image.
- Added `COPILOT_GITHUB_TOKEN` to auto-passthrough environment variables.
- Added `--no-yolo` to disable AI auto-confirmation wrappers.
- Added TTY auto-detection for interactive container sessions.

### Fixed

- Ran `claude install` during image build so Claude update support works.

## v0.1.4 - 2026-01-12

### Fixed

- Blocked sensitive project config fields for runtime, image argument injection, SSH agent forwarding, and Claude config sharing.

## v0.1.3 - 2026-01-12

### Fixed

- Blocked project-level runtime overrides that could execute host commands.
- Changed the hardcoded version fallback to `dev` for source builds.

## v0.1.2 - 2026-01-12

### Fixed

- Detected symlinks in project config mount validation and required their targets to stay inside the project directory.

### Changed

- Documented versioning and release process.

## v0.1.1 - 2026-01-12

### Added

- Added OpenCode CLI to the container image.

### Fixed

- Fixed release workflow Docker tags to include the `v` prefix.
- Fixed project config mount escape validation.
- Fixed version stamping by making the version variable linker-settable.

### Changed

- Expanded README security model documentation.

## v0.1.0 - 2026-01-11

### Added

- Initial yolobox release.
- Added a container sandbox for running AI coding agents without mounting the host home directory by default.
- Added persistent volumes for tools and config state.
- Added Claude Code, Gemini CLI, and OpenAI Codex support in the base image.
- Added yolo-mode wrappers for AI CLIs.
- Added host Claude config sharing with opt-in config copy support.
- Added upgrade, uninstall, reset, config, version, shell, and run workflows.
- Added update checks with a 24-hour cache.
- Added project mounting, Git trust setup, and Claude trust setup.
- Added low-memory warnings and initial workflow documentation.
