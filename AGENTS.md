# AGENTS.md

This file is the working agreement for changes in this repository.

## Workflow

Default workflow for this repo:

1. Make the requested code or docs change directly.
2. Verify it thoroughly.
3. Commit the change before finishing.

Whenever behavior, UX, defaults, flags, docs, or built-in agent guidance change, audit the matching user-facing surfaces in this repo and update them too:

- [README.md](README.md)
- the docs site under [docs/](docs/)
- the bundled skills under [skills/](skills/)
- the setup command/wizard in [cmd/yolobox/main.go](cmd/yolobox/main.go)

Do not stop at unit tests when behavior can be exercised for real. If a change affects runtime behavior, flags, mounts, image builds, config loading, or release automation, run the actual path and verify the output.

If full end-to-end verification is blocked by the environment, state exactly what was run, what was not run, and why.

Any hard-earned lesson that changes how future work should be done belongs in `AGENTS.md`.

## Build Commands

```bash
make build          # Build the yolobox binary
make test           # Run unit tests
make lint           # Run go vet (and golangci-lint if installed)
make image          # Build the Docker base image
make smoke-test     # Run smoke tests on container tools
make smoke-acp      # Check both ACP adapters' versions and protocol startup
make install        # Build and install to ~/.local/bin
make clean          # Remove built binary
```

## Verification Standard

For non-trivial code changes, start here:

```bash
make clean && make build && make test
make lint
./yolobox version
./yolobox help
./yolobox config
```

Before any release or tag push, update `CHANGELOG.md` with the release's user-facing changes. Release tags must be created only from a clean, up-to-date `master` branch; do not tag feature branches, and push only `master` plus the specific release tag. `make lint` is also mandatory and must include the same `golangci-lint` coverage that CI runs. If local `make lint` reports `golangci-lint not installed, skipping`, install/run `golangci-lint` locally or run the CI linter equivalent before shipping.

Then run the feature you changed end-to-end. Examples:

- Runtime or mount behavior: `./yolobox run ...`
- Docker integration: `./yolobox run --docker docker version`
- Custom image flow: `./yolobox run --packages cowsay /usr/games/cowsay hello`
- Config loading: `./yolobox config`

For Dockerfile or image changes, rebuild the image and run container smoke tests:

```bash
make image
./yolobox run echo hello
./yolobox run whoami
./yolobox run pwd
```

For docs-only changes, inspect the diff carefully. Tests are optional unless the docs describe behavior that also changed.

## Code Map

Most logic lives in [cmd/yolobox/main.go](cmd/yolobox/main.go).

Areas to check when adding flags or config:

- `Config`
- `parseBaseFlags`
- `mergeConfig`
- `printConfig`
- `saveGlobalConfig`
- `runSetup`
- the runtime path that consumes the option

Also update [README.md](README.md), the docs site under [docs/](docs/), and the bundled skills under [skills/](skills/) when user-facing behavior or agent behavior changes.

## Hard Learnings

- Named volumes shadow image contents. Anything baked into `/home/yolo` disappears behind `yolobox-home` for existing users.
- Apple container volume deletion has no `-f`, and volume listing does not accept Docker Go templates. Use `volume ls --quiet`, delete only discovered matching names, and handle an empty match without invoking deletion. Propagate listing/deletion errors; uninstall must finish runtime cleanup before removing the config that selects that runtime or its own binary.
- On macOS, Docker socket source paths are resolved inside the Docker VM. Use `/var/run/docker.sock` as the mount source, not host-side paths like `~/.colima/default/docker.sock`.
- On macOS, `SSH_AUTH_SOCK` from the host is not directly mountable into Docker. Docker Desktop uses `/run/host-services/ssh-auth.sock`; Colima requires `forwardAgent: true` and a VM-side socket path from `colima ssh -- printenv SSH_AUTH_SOCK`.
- On macOS, resolve VM-local socket mounts against the selected container runtime. Docker Desktop, Colima, and Podman machine use different VMs; never choose an agent socket by probing an unrelated installed runtime.
- Claude config is split across `~/.claude/` and `~/.claude.json`, and the config directory must be writable inside the container.
- Claude OAuth creds on macOS live in Keychain, not just on disk.
- `gh` tokens on macOS may also live in Keychain; `gh auth token` is the reliable extraction path.
- Colima often defaults to 2GB RAM, which is too small for heavier agent workflows. 4GB+ is the practical floor.
- Global npm installs as `yolo` need a user-writable prefix such as `/home/yolo/.npm-global`.
- If a Docker build gets SIGKILL while equivalent runtime commands succeed, split heavy installers into a separate stage to reduce layer memory pressure.
- Never `chmod` bind-mounted host sockets from inside the container. Fix access by matching the socket's group inside the container instead of mutating host permissions.
- Setup defaults must come from global config only. Never seed a global-writing flow from merged project config, or repo-local settings will leak into every future run.
- `yolobox upgrade` must not perform host-wide Docker cleanup. Pull the image you own; do not prune unrelated user images or caches as a side effect.
- Version comparisons must be semantic, not lexical. Also stamp source-built binaries with a real version string, or update checks and support output become misleading.
- `install.sh` runs under `set -euo pipefail`, so any best-effort network probe must explicitly tolerate failure. Otherwise the release lookup exits the script before the source-build fallback can run.
- Help text for auto-forwarded env vars must be generated from `autoPassthroughEnvVars`. Hardcoded copies drift and create auth debugging noise.
- Allocating a container TTY (`-t`) merges stdout and stderr at the PTY boundary. Only enable TTY for genuinely interactive commands, or host-side redirection and piping will behave incorrectly.
- Host-side stdin pipes need `docker run -i`/`podman run -i` even when no TTY is allocated. Keep `-i` separate from `-t` so piped data works without merging stdout and stderr.
- Image preparation runs before the container's stdio command. Keep pull/build output on stderr and disconnect their stdin so progress cannot corrupt ACP responses or consume the client's first request; verify both streams with preparation enabled.
- Codex trust is separate from execution mode. `--ask-for-approval never` plus `--sandbox danger-full-access` still shows the trust prompt for a new directory, so verify trusted-project startup separately when changing Codex launch flags.
- Any `sudo` re-exec path in the entrypoint must preserve `PATH` (for example `--preserve-env=PATH`) or `/opt/yolobox/bin` wrappers get bypassed and AI CLIs lose pinned yolo flags.
- Avoid parallel Git commands in this repo while another Git operation is active. We have repeatedly hit misleading `.git/index.lock` failures from overlapping status/checkout/rebase calls.
- Parallel `yolobox run` sessions against the same repo can also race on the entrypoint's `git config --global --add safe.directory ...` update and trip `/home/yolo/.gitconfig` lock errors. Run end-to-end runtime verifications sequentially when they share the same persistent home volume.
- GitHub Pages deployments that use a custom Actions workflow should set the custom domain in the repository Pages settings. A checked-in `CNAME` file is ignored in that flow and only adds confusion.
- For the VitePress docs site, stop the live dev container before running `npm run docs:build`. The dev server and build both write `docs/.vitepress/dist`, and the shared bind mount causes flaky build conflicts if both are active.
- Social-card support is not just `og:image`. Ship a real `robots.txt`, generate a sitemap, and include explicit `og:image:*` plus `twitter:image:alt` metadata so crawlers and card parsers have stable image hints.
- For VitePress SEO, do not hardcode canonical URLs or `og:` / `twitter:` titles in global `head`. Generate them per page from `pageData`, or every doc page will look like the homepage to crawlers.
- Docker file bind mounts targeting a path inside an already bind-mounted project tree degrade into directories. Project file filtering must use a staged readonly project view rather than nested file mounts.
- When yolobox itself runs inside another yolobox, temp mount sources must live under an existing host-visible bind mount like the project path. Inner-container `/tmp` is not visible to the outer Docker daemon.
- On macOS/Colima, host temp paths under `/var/folders` may mount into containers as empty directories because the Docker VM cannot see them. Put temp mount sources under a Docker-visible path such as `~/.yolobox/tmp` when verifying bind-mounted config directories.
- Brand and social assets must not depend on runtime font rendering for the ASCII wordmark. Generate committed image assets from deterministic shapes, or social-card rasterization can drop the text and the site logo can drift from the share image.
- Rootless Podman shared named volumes need `:z,U` when using `--userns=keep-id`. Lowercase `:z` preserves access across concurrent containers on SELinux hosts; private `:Z` relabels the volume for the newest container and locks out earlier ones. Keep `:U` to repair older subordinate-ID ownership that otherwise appears as uid/gid 999 in-container. Verify overlapping containers can still write home, cache, and output after the second container starts.
- If the entrypoint remaps `yolo` to the host project UID/GID, it must also re-own `/output`; otherwise `--readonly-project` leaves the writable output volume stuck at the image's original 1000:1000 ownership.
- Built-in skills live under `skills/` as standard Agent Skills packages. When editing them, keep `SKILL.md` spec-compliant and validate with `uvx --from git+https://github.com/agentskills/agentskills#subdirectory=skills-ref skills-ref validate ./skills/<name>`.
- VitePress docs links cannot point from `docs/` to repo-root paths such as `../skills`; use GitHub source links or add real docs pages, or the Pages build fails dead-link checking.
- When a built-in skill is renamed, the entrypoint must remove the old skill directory from `/home/yolo/.codex/skills` during startup. The named home volume preserves stale skill folders across image upgrades.
- Built-in agent guidance should be injected into `CLAUDE.md` and `AGENTS.md` as a managed block. Do not replace user instruction files outright just to teach agents about yolobox behavior.
- The built-in yolobox skill must not infer readonly project state from `/output` existing. `/output` is present in the base image; check the manifest and actual project access instead.
- A zero-byte `/home/yolo/.codex/auth.json` makes recent Codex CLIs abort with `EOF while parsing a value`. Repair that stale persistent-home state during entrypoint startup instead of requiring users to reset the volume.
- Host Codex config import must preserve a valid existing container `/home/yolo/.codex/auth.json` when the host config has no usable auth file. Do not `rm -rf /home/yolo/.codex` before importing host Codex config.
- Codex auth can report `No space left on device` when the Docker/Podman storage backing `/home/yolo` or `/tmp` is full after image pulls or builds. Warn clearly, but do not auto-prune unrelated runtime storage.
- A full base-image build can exhaust a 20 GiB Podman machine even when it starts with about 8 GiB free. Use a separate test VM with more disk space instead of pruning other images or volumes.
- The RTK TTY smoke script explicitly selects Docker. When running the suite against a local Podman machine, also point `DOCKER_HOST` at that machine's Docker-compatible socket so the RTK check uses the same image.
- Codex resume ordering is sensitive to session file mtimes. Host Codex config sync should live-mount `~/.codex/sessions` instead of copying or touching session files, or old host sessions can appear freshly updated in resume lists.
- Host Codex config can be large enough that full-tree `cp -a` and broad `chown -R /home/yolo/.codex` make every startup painfully slow, especially when volatile Codex log/state databases, caches, temp files, and sessions change on the host. Keep Codex config sync incremental, mount sessions live, skip other volatile paths, and keep ownership fixes targeted. Do not rw-mount the whole host `~/.codex` onto `/home/yolo/.codex`, because the entrypoint writes managed `AGENTS.md` and built-in skills there. Use `YOLOBOX_TIMING=1` when diagnosing startup latency.
- Do not create yolobox runtime metadata directories inside the project checkout. For small container handoff data like the context manifest, pass it through the entrypoint and materialize it in-container instead of bind-mounting a host temp directory from the repo.
- Local `make lint` skips `golangci-lint` when it is not installed, but CI runs `golangci-lint-action` with the latest linter. A skipped local linter is not release-ready; before release pushes, install/run `golangci-lint` locally or run the CI linter equivalent.
- npm 12+ blocks install scripts by default (allowlist model, like pnpm). The base image bootstraps `npm@latest`, so packages with postinstall scripts silently get stubs. `opencode-ai`'s postinstall replaces `bin/opencode.exe` with the real platform binary; without it, `opencode` fails with "postinstall script was not run". Pass `--allow-scripts=<pkgs>` on global installs that need lifecycle scripts (opencode-ai, @github/keytar, node-pty, @google/genai, protobufjs) and check the `npm warn install-scripts` output when adding new CLIs. Keep runtime update commands covered too; smoke tests must launch OpenCode after installation.
- npm's `min-release-age` requires a new enough npm. When enforcing npm package age in the base image, first upgrade npm with the older `--before` date filter, then scope `NPM_CONFIG_MIN_RELEASE_AGE` to the specific Dockerfile `RUN` installs that need it. Do not persist it in global npm config or image `ENV`, or runtime CLI self-updates can get stuck behind the age gate.
- When npm reports `ETARGET` at the rolling age cutoff, compare the dependency's registry publish time to the cutoff in the error. An upstream package can become eligible before its required dependency. Retry the default build once that dependency ages in. A larger `NPM_MIN_RELEASE_AGE_DAYS` build argument can test an older graph without weakening the cutoff.
- Bundled AI CLI versions are base-image seeds, not startup pins. Do not overwrite valid user-upgraded launchers or npm-global installs in `/home/yolo`; only seed or repair missing/broken launchers. Release-image layers that download live upstream installers, such as Claude Code, must include an explicit release-specific cache key so new images do not seed stale bundled CLIs.
- When an upstream native installer owns a launcher under `~/.local/bin`, do not seed that path with a cross-prefix symlink to `/usr/local/bin`; it can prevent updates from activating and disable version cleanup. Let the installer create its native launcher layout, and migrate only exact legacy symlinks that yolobox previously owned.
- Antigravity CLI's installer runs `agy install` even with `--dir`, and that subcommand appends PATH exports to shell profiles. In Docker builds, run the installer with a throwaway `HOME` so only `/usr/local/bin/agy` survives.
- Release tags must only be created from a clean, up-to-date `master` branch. Push `master` and the specific release tag together, for example `git push origin master refs/tags/v0.1.2`; avoid broad `git push --tags` from feature branches.
- Kimi Code prompt mode (`kimi --prompt` / `-p`) and explicit `--auto` mode cannot be combined with `--yolo`. Its wrapper must bypass the injected YOLO flag for those modes. The native installer also puts the binary under its install root while Kimi state lives in `~/.kimi-code`, so image seeds and persistent updates must keep binary paths separate from synced config, credentials, and sessions.
- Claude OAuth refresh credentials must not be cloned into independent host and container stores unless the user explicitly accepts the shared-login behavior. `--no-claude-auth` config sync must skip Keychain extraction, exclude `.credentials.json` and refresh locks, preserve the box's account identity, and suppress automatic host OAuth-token passthrough.
- Scratch login reuse must use only the selected harness's unexpired access token. Read it with a network-isolated helper and a readonly source volume, and never mount the source home or copy a refresh token into the scratch box.
- Home-volume helpers can encounter private SELinux contexts preserved by `cp -a`. For the networkless, capability-restricted helpers, use `--security-opt label=disable` to read the source without changing its labels or ownership.
- Host Claude config can be large enough that full-tree copies and recursive ownership walks make every startup painfully slow. Keep Claude config sync incremental, live-mount `~/.claude/projects` for resume continuity, skip volatile debug data, and keep ownership fixes targeted. Preserve `--no-claude-auth` credential isolation when optimizing the host-side staging path.
- Startup helpers inherit the agent session's TTY even when their output is captured. Any first-run tool setup must explicitly suppress interactive prompts rather than assuming command substitution makes it non-interactive; keep consent choices available later from the interactive tool itself. OpenCode mode also initializes the Claude integration, so `rtk init -g --opencode` needs `--auto-patch` alongside `RTK_TELEMETRY_DISABLED=1` to avoid its hidden settings.json prompt. Other targets must use the non-interactive options supported by their own init mode; Codex uses a separate path.
- ACP adapters launch bundled engines rather than the wrapped `claude`/`codex` commands. Their permissions are controlled through ACP client modes, not yolobox's YOLO wrappers. Verify protocol initialization through piped yolobox stdio, not just package installation or `--version`; `make smoke-acp IMAGE=<image>` performs this check without credentials or network access.
- A linter failure must fail `make lint`. Keep the missing-tool check separate from running `golangci-lint`, or a failing installed linter can be mislabeled as missing and silently pass.
- Copilot CLI's `~/.copilot/config.json` starts with `//` comment lines, so strip them before parsing with `jq` or Go JSON. Copilot sync must exclude host `pkg/` (platform-specific native binaries), logs, caches, and SQLite databases, and should forward host auth via `COPILOT_GITHUB_TOKEN` rather than writing Copilot's internal token storage format. Never inject that token when the caller supplies `COPILOT_GITHUB_TOKEN`, `GH_TOKEN`, or `GITHUB_TOKEN` (it outranks them), and scope keychain/plaintext/`gh` lookups to `lastLoggedInUser` when set.
- Never toggle a path inside the shared `yolobox-home` volume per run (for example swapping a session directory for a host-mount symlink). Concurrent containers share that volume, so one run silently redirects another's writes. Keep the shared path a stable symlink to a container-local location such as `/var/lib/yolobox/...` and choose the per-run target there.
- Shell completion checks must exercise actual candidates or interactive Tab behavior, not just script syntax. Do not shadow Zsh's special `commands` table, preserve spaces when collecting Bash filename candidates, and test both `--flag value` and `--flag=value` with Bash's default word breaks.
- OpenCode v1 (`opencode-ai`) and v2 (`@opencode/cli`) own the same npm `opencode` launcher. Remove v1 from the selected npm prefix before an explicit v2 update, allow `@opencode/cli`'s postinstall script, and verify both fresh-image startup and migration from an existing persistent v1 install. Image startup must still preserve user-installed tools. V2 reports `opencode v2.x` from `--version`, so smoke checks must accept that prefix and strip ANSI styling in a TTY.
- On Windows, Smart App Control (and similar App Control policies) blocks every unsigned `.exe`, including locally built ones and Go's own compiler, but not `.ps1` scripts or Linux binaries inside WSL. Windows support therefore runs the Linux yolobox inside WSL (a Podman machine's distro or a regular one) behind `windows/yolobox.ps1`; do not reintroduce a required Windows executable.
- Launch the Linux yolobox with `wsl.exe --exec`, never `wsl.exe -- …`: the latter joins the arguments and re-parses them with the distro's shell. `wsl -l` prints UTF-16 unless `WSL_UTF8=1`.
- Never override `HOME` for a yolobox running in WSL. Its children inherit it, and rootless Podman keeps its image store under `$HOME`; a Windows-profile `HOME` started a new store on the Windows drive and re-pulled the image. Point config lookups at the Windows profile with `YOLOBOX_HOST_HOME` instead.
- Windows PowerShell 5.1: a native command called inside an expression or assignment has its output captured and loses the console (no TTY), so call `wsl.exe` as a plain statement; redirected native stderr becomes error records that `$ErrorActionPreference = 'Stop'` makes fatal; `"$name:"` in a double-quoted string is a drive-qualified variable, so write `"${name}:"`. PowerShell decodes redirected or captured native output with `[Console]::OutputEncoding` (the OEM code page), so the wrapper switches it, and `$OutputEncoding` for stdin, to UTF-8 around `wsl.exe` and restores them afterwards. Without a local PowerShell, check scripts with `[System.Management.Automation.Language.Parser]::ParseFile` before running them.
- WSL distros inherit the Windows PATH, including Docker Desktop's `docker` script, which only prints an error in distros without Docker Desktop integration. Ignore a `docker` under `/mnt/` when detecting a runtime inside WSL.
