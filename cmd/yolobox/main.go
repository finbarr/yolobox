package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"
)

var Version = "dev"

const (
	logo = `
  ██╗   ██╗ ██████╗ ██╗      ██████╗ ██████╗  ██████╗ ██╗  ██╗
  ╚██╗ ██╔╝██╔═══██╗██║     ██╔═══██╗██╔══██╗██╔═══██╗╚██╗██╔╝
   ╚████╔╝ ██║   ██║██║     ██║   ██║██████╔╝██║   ██║ ╚███╔╝
    ╚██╔╝  ██║   ██║██║     ██║   ██║██╔══██╗██║   ██║ ██╔██╗
     ██║   ╚██████╔╝███████╗╚██████╔╝██████╔╝╚██████╔╝██╔╝ ██╗
     ╚═╝    ╚═════╝ ╚══════╝ ╚═════╝ ╚═════╝  ╚═════╝ ╚═╝  ╚═╝
`
)

// ANSI color codes
const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorBlue   = "\033[34m"
	colorPurple = "\033[35m"
	colorCyan   = "\033[36m"
	colorBold   = "\033[1m"
)

// Common API keys to auto-passthrough
var autoPassthroughEnvVars = []string{
	"ANTHROPIC_API_KEY",
	"CLAUDE_CODE_OAUTH_TOKEN",
	"OPENAI_API_KEY",
	"COPILOT_GITHUB_TOKEN",
	"GITHUB_TOKEN",
	"GH_TOKEN",
	"OPENROUTER_API_KEY",
	"GEMINI_API_KEY",
	"AZURE_OPENAI_API_KEY",
	"CEREBRAS_API_KEY",
	"DEEPSEEK_API_KEY",
	"FIREWORKS_API_KEY",
	"GROQ_API_KEY",
	"KIMI_API_KEY",
	"MINIMAX_API_KEY",
	"MISTRAL_API_KEY",
	"XAI_API_KEY",
	"ZAI_API_KEY",
	"AI_GATEWAY_API_KEY",
}

// Tool shortcuts - these become direct subcommands (e.g., "yolobox claude")
var toolShortcuts = []string{
	"claude",
	"codex",
	"gemini",
	"kimi",
	"agy",
	"antigravity",
	"opencode",
	"copilot",
	"pi",
}

const noDefaultHarness = "none"

var sizePattern = regexp.MustCompile(`^\d+(?:\.\d+)?(?:[kKmMgGtTpP](?:i?[bB]?)?|[bB])?$`)
var packageNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.+\-:]*$`)
var containerNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
var versionPattern = regexp.MustCompile(`^v?\d+\.\d+\.\d+`)

type stringSliceFlag []string

func (s *stringSliceFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSliceFlag) Set(value string) error {
	*s = append(*s, value)
	return nil
}

var errHelp = errors.New("help requested")

func main() {
	os.Exit(run())
}

func run() int {
	if err := runCmd(); err != nil {
		if errors.Is(err, errHelp) {
			return 0
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		errorf("%v", err)
		return 1
	}
	return 0
}

func runCmd() error {
	args := os.Args[1:]
	traceTiming("host: start")

	// Check for updates, except for commands that are themselves maintenance or help.
	skipCheck := len(args) > 0 && (args[0] == "version" || args[0] == "help" || args[0] == "upgrade" || args[0] == "update-agents" || args[0] == "completion")
	if !skipCheck {
		started := time.Now()
		checkForUpdates()
		traceDuration("host: update check", started)
	}

	started := time.Now()
	projectDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}
	traceDuration("host: get working directory", started)

	started = time.Now()
	err = runCmdArgs(args, projectDir, nil)
	traceDuration("host: command", started)
	return err
}

func runCmdArgs(args []string, projectDir string, fork *ForkConfig) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		fileCfg, err := loadConfig(projectDir)
		if err != nil {
			return err
		}
		if err := validateDefaultHarness(fileCfg.DefaultHarness); err != nil {
			return err
		}
		if defaultHarness := normalizeDefaultHarness(fileCfg.DefaultHarness); defaultHarness != "" {
			yoloboxArgs, toolArgs := splitToolArgs(args)
			cfg, rest, err := parseBaseFlags(defaultHarness, yoloboxArgs, projectDir)
			if err != nil {
				return err
			}
			applyForkConfig(&cfg, fork)
			allToolArgs := append(rest, toolArgs...)
			return runToolShortcut(cfg, defaultHarness, allToolArgs)
		}

		cfg, rest, err := parseBaseFlags("yolobox", args, projectDir)
		if err != nil {
			return err
		}
		applyForkConfig(&cfg, fork)
		if len(rest) != 0 {
			return fmt.Errorf("unexpected args: %v\n  Hint: flags go after the subcommand: yolobox run --flag cmd (not yolobox --flag run cmd)", rest)
		}
		return runShell(cfg)
	}

	switch args[0] {
	case "run":
		cfg, rest, err := parseBaseFlags("run", args[1:], projectDir)
		if err != nil {
			return err
		}
		applyForkConfig(&cfg, fork)
		if len(rest) == 0 {
			return fmt.Errorf("run requires a command")
		}
		return runCommand(cfg, rest, false)
	case "shell":
		cfg, rest, err := parseBaseFlags("shell", args[1:], projectDir)
		if err != nil {
			return err
		}
		applyForkConfig(&cfg, fork)
		if len(rest) != 0 {
			return fmt.Errorf("unexpected args: %v\n  Hint: use 'yolobox run <cmd...>' to run a command", rest)
		}
		return runShell(cfg)
	case "fork":
		return runFork(args[1:], projectDir)
	case "setup":
		_, err := runSetup()
		return err
	case "upgrade":
		return upgradeYolobox(args[1:])
	case "update-agents":
		return updateAgents(args[1:], projectDir, fork)
	case "config":
		cfg, rest, err := parseBaseFlags("config", args[1:], projectDir)
		if err != nil {
			return err
		}
		applyForkConfig(&cfg, fork)
		if len(rest) != 0 {
			return fmt.Errorf("unexpected args: %v", rest)
		}
		if err := validateRuntimeConstraints(cfg); err != nil {
			return err
		}
		return printConfig(cfg)
	case "reset":
		return resetVolumes(args[1:])
	case "volume":
		return runVolumeCommand(args[1:])
	case "uninstall":
		return uninstallYolobox(args[1:])
	case "completion":
		return runCompletion(args[1:], os.Stdout)
	case "version":
		printVersion()
		return nil
	case "help":
		printUsage()
		return errHelp
	default:
		// Check if it's a tool shortcut (e.g., "yolobox claude", "yolobox codex")
		if isToolShortcut(args[0]) {
			toolName := args[0]
			// Split args so tool-specific flags (like --resume) pass through
			yoloboxArgs, toolArgs := splitToolArgs(args[1:])

			cfg, rest, err := parseBaseFlags(toolName, yoloboxArgs, projectDir)
			if err != nil {
				return err
			}
			applyForkConfig(&cfg, fork)

			// Combine any remaining args from flag parsing with tool args
			allToolArgs := append(rest, toolArgs...)

			return runToolShortcut(cfg, toolName, allToolArgs)
		}
		return fmt.Errorf("unknown command: %s (try 'yolobox help')\n  Hint: if using flags, put them after the subcommand: yolobox run --flag cmd", args[0])
	}
}

func runToolShortcut(cfg Config, toolName string, toolArgs []string) error {
	if cfg.InstructionsFile != "" {
		if err := validateSessionInstructionsArgs(toolName, toolArgs); err != nil {
			return err
		}
	}
	fmt.Fprint(os.Stderr, colorCyan+logo+colorReset)
	command := append([]string{toolName}, toolArgs...)
	return runCommand(cfg, command, false)
}

func applyForkConfig(cfg *Config, fork *ForkConfig) {
	if fork == nil || fork.Name == "" {
		return
	}
	cfg.Fork = *fork
	cfg.Env = append(cfg.Env,
		"YOLOBOX_FORK_NAME="+fork.Name,
		"YOLOBOX_FORK_SOURCE="+fork.Source,
		"YOLOBOX_FORK_COPY="+fork.Copy,
		"COMPOSE_PROJECT_NAME="+fork.ComposeProject,
	)
}

func wrapCommaList(items []string, maxWidth int) []string {
	if len(items) == 0 {
		return nil
	}

	var lines []string
	current := items[0]
	for _, item := range items[1:] {
		candidate := current + ", " + item
		if len(candidate) > maxWidth {
			lines = append(lines, current)
			current = item
			continue
		}
		current = candidate
	}
	lines = append(lines, current)
	return lines
}

func printUsage() {
	fmt.Fprint(os.Stderr, colorCyan+logo+colorReset)
	fmt.Fprintf(os.Stderr, "  %sFull-power AI agents, host-safe by default.%s\n\n", colorYellow, colorReset)
	fmt.Fprintf(os.Stderr, "  %sVersion:%s %s\n\n", colorBold, colorReset, Version)
	fmt.Fprintf(os.Stderr, "%sUSAGE:%s\n", colorBold, colorReset)
	fmt.Fprintln(os.Stderr, "  yolobox                     Start default harness, or shell if none")
	fmt.Fprintln(os.Stderr, "  yolobox shell               Start interactive shell in sandbox")
	fmt.Fprintln(os.Stderr, "  yolobox run <cmd...>        Run a command in sandbox")
	fmt.Fprintln(os.Stderr, "  yolobox fork --name <env> <cmd>  Run in a named copied folder with Compose namespace")
	fmt.Fprintln(os.Stderr, "  yolobox setup               Configure yolobox settings")
	fmt.Fprintln(os.Stderr, "  yolobox upgrade [--check]   Upgrade binary/image, or inspect latest release")
	fmt.Fprintln(os.Stderr, "  yolobox update-agents [name...]  Update AI CLIs and ACP adapters in persistent home")
	fmt.Fprintln(os.Stderr, "  yolobox config              Print resolved configuration")
	fmt.Fprintln(os.Stderr, "  yolobox reset --force       Remove named volumes, all architectures (add --platform to target one)")
	fmt.Fprintln(os.Stderr, "  yolobox volume backup FILE  Save a persistent home volume archive")
	fmt.Fprintln(os.Stderr, "  yolobox volume restore FILE Restore into a new home volume")
	fmt.Fprintln(os.Stderr, "  yolobox uninstall --force   Uninstall yolobox completely")
	fmt.Fprintln(os.Stderr, "  yolobox completion <shell>  Print bash or zsh completion script")
	fmt.Fprintln(os.Stderr, "  yolobox version             Show version info")
	fmt.Fprintln(os.Stderr, "  yolobox help                Show this help")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintf(os.Stderr, "%sTOOL SHORTCUTS:%s\n", colorBold, colorReset)
	for _, tool := range toolShortcuts {
		fmt.Fprintf(os.Stderr, "  yolobox %-20sRun %s in sandbox\n", tool, tool)
	}
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintf(os.Stderr, "%sFLAGS:%s\n", colorBold, colorReset)
	fmt.Fprintln(os.Stderr, "  --runtime <name>      Container runtime: docker, podman, or container")
	fmt.Fprintln(os.Stderr, "  --image <name>        Base image to use")
	fmt.Fprintln(os.Stderr, "  --platform <value>    Container platform (e.g. linux/amd64); volumes are kept per architecture")
	fmt.Fprintln(os.Stderr, "  --name <name>         Assign a runtime container name")
	fmt.Fprintln(os.Stderr, "  --pod <name>          Join existing Podman pod (shares its network)")
	fmt.Fprintln(os.Stderr, "  --setup               Run interactive setup before starting")
	fmt.Fprintln(os.Stderr, "  --mount <src:dst>     Extra mount (repeatable)")
	fmt.Fprintln(os.Stderr, "  --exclude <glob>      Hide project paths from the container (repeatable)")
	fmt.Fprintln(os.Stderr, "  --copy-as <src:dst>   Mount a file at a project path inside the container")
	fmt.Fprintln(os.Stderr, "  --env <KEY=val>       Set environment variable (repeatable)")
	fmt.Fprintln(os.Stderr, "  --env-from-host <KEY=HOST_VAR>")
	fmt.Fprintln(os.Stderr, "                        Set KEY from the host's HOST_VAR (repeatable)")
	fmt.Fprintln(os.Stderr, "  --ssh-agent           Forward SSH agent socket")
	fmt.Fprintln(os.Stderr, "  --no-ssh-agent        Disable SSH agent forwarding from config")
	fmt.Fprintln(os.Stderr, "  --no-network          Disable network access (default: network enabled)")
	fmt.Fprintln(os.Stderr, "  --no-env-passthrough  Disable automatic host environment passthrough")
	fmt.Fprintln(os.Stderr, "  --network <name>      Join container network (e.g., docker compose network)")
	fmt.Fprintln(os.Stderr, "  --no-yolo             Disable wrapped AI CLIs YOLO mode (ACP uses client modes)")
	fmt.Fprintln(os.Stderr, "  --scratch             Fresh environment, no persistent volumes")
	fmt.Fprintln(os.Stderr, "  --reuse-login         Reuse a Claude or Codex login with --scratch on Docker or Podman")
	fmt.Fprintln(os.Stderr, "  --home-volume NAME    Use an existing volume for the persistent home")
	fmt.Fprintln(os.Stderr, "  --gitlab-proxy HOST/GROUP/PROJECT  Read one GitLab project through the host")
	fmt.Fprintln(os.Stderr, "  --readonly-project    Mount project directory read-only")
	fmt.Fprintln(os.Stderr, "  --claude-config       Sync host Claude config; live-mount projects")
	fmt.Fprintln(os.Stderr, "  --no-claude-auth      Keep Claude login container-local with --claude-config")
	fmt.Fprintln(os.Stderr, "  --codex-config        Sync host Codex config; live-mount sessions")
	fmt.Fprintln(os.Stderr, "  --copilot-config      Sync host Copilot config and login; live-mount sessions")
	fmt.Fprintln(os.Stderr, "  --no-copilot-auth     Keep Copilot login container-local with --copilot-config")
	fmt.Fprintln(os.Stderr, "  --gemini-config       Copy host Gemini/Antigravity config to container")
	fmt.Fprintln(os.Stderr, "  --kimi-config         Sync host Kimi Code config to container")
	fmt.Fprintln(os.Stderr, "  --opencode-config     Copy host OpenCode config to container")
	fmt.Fprintln(os.Stderr, "  --pi-config           Copy host Pi config to container")
	fmt.Fprintln(os.Stderr, "  --git-config          Copy host git config to container")
	fmt.Fprintln(os.Stderr, "  --gh-token            Forward GitHub token for gh and HTTPS git")
	fmt.Fprintln(os.Stderr, "  --rtk                 Enable RTK command-output compression for supported AI CLIs")
	fmt.Fprintln(os.Stderr, "  --copy-agent-instructions  Copy global agent instructions and skills")
	fmt.Fprintln(os.Stderr, "  --instructions FILE        Add Markdown instructions to a fresh Claude or Codex session")
	fmt.Fprintln(os.Stderr, "  --no-project          Skip automatic project mount (caller provides mounts)")
	fmt.Fprintln(os.Stderr, "  --docker              Mount Docker socket and join shared network")
	fmt.Fprintln(os.Stderr, "  --clipboard           Bridge text clipboard copy/paste to the host")
	fmt.Fprintln(os.Stderr, "  --open-bridge         Bridge open/xdg-open URLs to the host")
	fmt.Fprintln(os.Stderr, "  --cpus <count>        Limit number of CPUs (supports fractions)")
	fmt.Fprintln(os.Stderr, "  --memory <size>       Cap memory usage (e.g., 4g, 512m)")
	fmt.Fprintln(os.Stderr, "  --shm-size <size>     Size of /dev/shm (e.g., 1g for Playwright)")
	fmt.Fprintln(os.Stderr, "  --gpus <spec>         GPU devices to add (e.g., all, device=0)")
	fmt.Fprintln(os.Stderr, "  --device <spec>       Pass a host device through (repeatable)")
	fmt.Fprintln(os.Stderr, "  --cap-add <name>      Add a Linux capability (repeatable)")
	fmt.Fprintln(os.Stderr, "  --cap-drop <name>     Drop a Linux capability (repeatable)")
	fmt.Fprintln(os.Stderr, "  --runtime-arg <flag>  Raw runtime flag passthrough (repeatable)")
	fmt.Fprintln(os.Stderr, "  --packages <list>     Comma-separated apt packages for a custom image")
	fmt.Fprintln(os.Stderr, "  --customize-file <path> Dockerfile fragment for a custom image")
	fmt.Fprintln(os.Stderr, "  --rebuild-image       Force rebuild of the custom image")
	fmt.Fprintln(os.Stderr, "  --ensure-latest       Force-pull the configured base image before running (rebuilds any derived image)")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintf(os.Stderr, "%sSTDIO:%s\n", colorBold, colorReset)
	fmt.Fprintln(os.Stderr, "  Image pull/build progress goes to stderr; stdin/stdout stay with the command.")
	fmt.Fprintln(os.Stderr, "  For ACP clients, keep stderr separate from stdout.")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintf(os.Stderr, "%sMAINTENANCE:%s\n", colorBold, colorReset)
	fmt.Fprintln(os.Stderr, "  reset/uninstall clean up existing yolobox volumes in the configured runtime.")
	fmt.Fprintln(os.Stderr, "  --force confirms cleanup; Apple container rejects volumes still in use.")
	fmt.Fprintln(os.Stderr, "  uninstall --keep-volumes skips runtime cleanup; cleanup errors stop uninstall.")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintf(os.Stderr, "%sCONFIG:%s\n", colorBold, colorReset)
	fmt.Fprintln(os.Stderr, "  Global:  ~/.config/yolobox/config.toml")
	fmt.Fprintln(os.Stderr, "  Project: .yolobox.toml")
	fmt.Fprintln(os.Stderr, "  default_harness = \"codex\"  # or claude, gemini, kimi, agy, opencode, copilot, pi, none")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintf(os.Stderr, "%sAUTO-FORWARDED ENV VARS:%s\n", colorBold, colorReset)
	for _, line := range wrapCommaList(autoPassthroughEnvVars, 76) {
		fmt.Fprintf(os.Stderr, "  %s\n", line)
	}
	fmt.Fprintln(os.Stderr, "  Use --no-env-passthrough to disable automatic host env passthrough.")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintf(os.Stderr, "%sEXAMPLES:%s\n", colorBold, colorReset)
	fmt.Fprintln(os.Stderr, "  yolobox                     # Start default harness, or shell if none")
	fmt.Fprintln(os.Stderr, "  yolobox shell               # Always drop into a shell")
	fmt.Fprintln(os.Stderr, "  yolobox run make build      # Run make inside sandbox")
	fmt.Fprintln(os.Stderr, "  yolobox fork --name bruno codex  # Developer env + Compose namespace")
	fmt.Fprintln(os.Stderr, "  yolobox update-agents codex # Update Codex and its ACP adapter")
	fmt.Fprintln(os.Stderr, "  yolobox run codex-acp       # Serve Codex to an ACP client over stdio")
	fmt.Fprintln(os.Stderr, "  yolobox run claude-agent-acp # Serve Claude to an ACP client over stdio")
	fmt.Fprintln(os.Stderr, "  yolobox run claude          # Run Claude Code in sandbox")
	fmt.Fprintln(os.Stderr, "  yolobox --no-network        # Paranoid mode: no internet")
	fmt.Fprintln(os.Stderr, "  yolobox --no-env-passthrough # No automatic host env vars")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintf(os.Stderr, "  %sLet your AI go full send. Your home directory stays home.%s\n\n", colorPurple, colorReset)
}

// parseBaseFlags parses CLI flags and merges them with config files.
// projectDir is passed as a parameter (rather than calling os.Getwd() inside)
// to enable testing without mutating global working directory state.
func parseBaseFlags(name string, args []string, projectDir string) (Config, []string, error) {
	cfg, err := loadConfig(projectDir)
	if err != nil {
		return Config{}, nil, err
	}

	return parseBaseFlagsWithConfig(name, args, projectDir, cfg)
}

// newBaseFlagSet defines the flags shared by run, shell, config, tool shortcuts,
// and update-agents. It returns the FlagSet and a function that applies parsed
// values onto a Config. Shell completions also introspect this FlagSet.
func newBaseFlagSet(name string) (*flag.FlagSet, func(*Config) error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = printUsage

	var (
		runtimeFlag           string
		imageFlag             string
		platformFlag          string
		containerName         string
		podFlag               string
		networkFlag           string
		sshAgent              bool
		noSSHAgent            bool
		readonlyProject       bool
		noNetwork             bool
		noEnvPassthrough      bool
		noYolo                bool
		scratch               bool
		reuseLogin            bool
		homeVolume            string
		gitLabProxy           string
		claudeConfig          bool
		noClaudeAuth          bool
		codexConfig           bool
		copilotConfig         bool
		noCopilotAuth         bool
		geminiConfig          bool
		kimiConfig            bool
		opencodeConfig        bool
		piConfig              bool
		gitConfig             bool
		ghToken               bool
		rtk                   bool
		copyAgentInstructions bool
		instructionsFile      string
		noProject             bool
		docker                bool
		clipboard             bool
		openBridge            bool
		setup                 bool
		mounts                stringSliceFlag
		excludes              stringSliceFlag
		copyAs                stringSliceFlag
		envVars               stringSliceFlag
		envFromHost           stringSliceFlag

		// Resource limits & security
		cpus          string
		memoryLimit   string
		shmSize       string
		gpus          string
		devices       stringSliceFlag
		capAdd        stringSliceFlag
		capDrop       stringSliceFlag
		runtimeArgs   stringSliceFlag
		packages      string
		customizeFile string
		rebuildImage  bool
		ensureLatest  bool
	)

	fs.StringVar(&runtimeFlag, "runtime", "", "container runtime")
	fs.StringVar(&imageFlag, "image", "", "container image")
	fs.StringVar(&platformFlag, "platform", "", "container platform, e.g. linux/amd64 (persistent volumes are kept per architecture)")
	fs.StringVar(&containerName, "name", "", "runtime container name")
	fs.StringVar(&podFlag, "pod", "", "join existing podman pod")
	fs.StringVar(&networkFlag, "network", "", "container network to join")
	fs.BoolVar(&sshAgent, "ssh-agent", false, "mount SSH agent socket")
	fs.BoolVar(&noSSHAgent, "no-ssh-agent", false, "disable SSH agent forwarding from config")
	fs.BoolVar(&readonlyProject, "readonly-project", false, "mount project read-only")
	fs.BoolVar(&noNetwork, "no-network", false, "disable network")
	fs.BoolVar(&noEnvPassthrough, "no-env-passthrough", false, "disable automatic host environment passthrough")
	fs.BoolVar(&noYolo, "no-yolo", false, "disable wrapped AI CLIs YOLO mode (ACP uses client modes)")
	fs.BoolVar(&scratch, "scratch", false, "fresh environment, no persistent volumes")
	fs.BoolVar(&reuseLogin, "reuse-login", false, "reuse existing box login with --scratch")
	fs.Func("home-volume", "existing volume for the persistent home", func(value string) error {
		if value == "" {
			return errors.New("a home volume name is required")
		}
		homeVolume = value
		return nil
	})
	fs.Func("gitlab-proxy", "read-only host GitLab proxy for HOST/GROUP/PROJECT", func(value string) error {
		if value == "" {
			return errors.New("a GitLab host and project are required")
		}
		gitLabProxy = value
		return nil
	})
	fs.BoolVar(&claudeConfig, "claude-config", false, "sync host Claude config and live-mount projects")
	fs.BoolVar(&noClaudeAuth, "no-claude-auth", false, "keep Claude login container-local when syncing host config")
	fs.BoolVar(&codexConfig, "codex-config", false, "sync host Codex config and live-mount sessions")
	fs.BoolVar(&copilotConfig, "copilot-config", false, "sync host Copilot config and login; live-mount sessions")
	fs.BoolVar(&noCopilotAuth, "no-copilot-auth", false, "keep Copilot login container-local when syncing host config")
	fs.BoolVar(&geminiConfig, "gemini-config", false, "copy host Gemini/Antigravity config to container")
	fs.BoolVar(&kimiConfig, "kimi-config", false, "sync host Kimi Code config to container")
	fs.BoolVar(&opencodeConfig, "opencode-config", false, "copy host OpenCode config to container")
	fs.BoolVar(&piConfig, "pi-config", false, "copy host Pi config to container")
	fs.BoolVar(&gitConfig, "git-config", false, "copy host git config to container")
	fs.BoolVar(&ghToken, "gh-token", false, "forward GitHub CLI token (from gh auth token)")
	fs.BoolVar(&rtk, "rtk", false, "enable RTK command-output compression for supported AI CLIs")
	fs.BoolVar(&copyAgentInstructions, "copy-agent-instructions", false, "copy agent instruction files and skills")
	fs.Func("instructions", "Markdown file for one fresh Claude or Codex session", func(path string) error {
		if name != "claude" && name != "codex" {
			return errors.New("use --instructions with the claude or codex shortcut")
		}
		if strings.TrimSpace(path) == "" {
			return errors.New("--instructions requires a Markdown file path")
		}
		if instructionsFile != "" {
			return errors.New("--instructions accepts one Markdown file")
		}
		instructionsFile = path
		return nil
	})
	fs.BoolVar(&noProject, "no-project", false, "skip automatic project mount (caller provides mounts and workdir)")
	fs.BoolVar(&docker, "docker", false, "mount Docker socket and join shared network")
	fs.BoolVar(&clipboard, "clipboard", false, "bridge text clipboard copy/paste to the host")
	fs.BoolVar(&openBridge, "open-bridge", false, "bridge open/xdg-open URLs to the host")
	fs.BoolVar(&setup, "setup", false, "run interactive setup before starting")
	fs.Var(&mounts, "mount", "extra mount src:dst")
	fs.Var(&excludes, "exclude", "hide matching project paths from the container")
	fs.Var(&copyAs, "copy-as", "mount a file at another project path inside the container")
	fs.Var(&envVars, "env", "environment variable KEY=value")
	fs.Var(&envFromHost, "env-from-host", "set container variable KEY from host variable HOST_VAR (KEY=HOST_VAR)")

	// Resource limits & security
	fs.StringVar(&cpus, "cpus", "", "limit number of CPUs (supports fractions)")
	fs.StringVar(&memoryLimit, "memory", "", "memory limit (e.g., 8g)")
	fs.StringVar(&shmSize, "shm-size", "", "size of /dev/shm (e.g., 1g)")
	fs.StringVar(&gpus, "gpus", "", "GPU devices to add (e.g., all or device IDs)")
	fs.Var(&devices, "device", "add host device inside the container (repeatable)")
	fs.Var(&capAdd, "cap-add", "add Linux capability (repeatable)")
	fs.Var(&capDrop, "cap-drop", "drop Linux capability (repeatable)")
	fs.Var(&runtimeArgs, "runtime-arg", "raw runtime flag to pass through to the container engine (repeatable)")
	fs.StringVar(&packages, "packages", "", "comma-separated apt packages for a custom image")
	fs.StringVar(&customizeFile, "customize-file", "", "path to a Dockerfile fragment for a custom image")
	fs.BoolVar(&rebuildImage, "rebuild-image", false, "force rebuild of the custom image")
	fs.BoolVar(&ensureLatest, "ensure-latest", false, "force-pull the configured base image (and rebuild any derived image) before running")

	return fs, func(cfg *Config) error {
		cfg.InstructionsFile = instructionsFile
		if runtimeFlag != "" {
			cfg.Runtime = runtimeFlag
		}
		if imageFlag != "" {
			cfg.Image = imageFlag
		}
		if platformFlag != "" {
			cfg.Platform = platformFlag
		}
		if containerName != "" {
			cfg.ContainerName = containerName
		}
		if podFlag != "" {
			cfg.Pod = podFlag
		}
		if sshAgent && noSSHAgent {
			return fmt.Errorf("cannot use --ssh-agent with --no-ssh-agent")
		}
		if sshAgent {
			cfg.SSHAgent = true
		}
		if noSSHAgent {
			cfg.SSHAgent = false
		}
		if readonlyProject {
			cfg.ReadonlyProject = true
		}
		if noNetwork {
			cfg.NoNetwork = true
		}
		if noEnvPassthrough {
			cfg.NoEnvPassthrough = true
		}
		if networkFlag != "" {
			cfg.Network = networkFlag
		}
		if noYolo {
			cfg.NoYolo = true
		}
		if scratch {
			cfg.Scratch = true
		}
		cfg.HomeVolume = homeVolume
		cfg.ReuseLogin = reuseLogin
		cfg.GitLabProxy = gitLabProxy
		if claudeConfig {
			cfg.ClaudeConfig = true
		}
		if noClaudeAuth {
			cfg.NoClaudeAuth = true
		}
		if codexConfig {
			cfg.CodexConfig = true
		}
		if copilotConfig {
			cfg.CopilotConfig = true
		}
		if noCopilotAuth {
			cfg.NoCopilotAuth = true
		}
		if geminiConfig {
			cfg.GeminiConfig = true
		}
		if kimiConfig {
			cfg.KimiConfig = true
		}
		if opencodeConfig {
			cfg.OpencodeConfig = true
		}
		if piConfig {
			cfg.PiConfig = true
		}
		if gitConfig {
			cfg.GitConfig = true
		}
		if ghToken {
			cfg.GhToken = true
		}
		if rtk {
			cfg.RTK = true
		}
		if copyAgentInstructions {
			cfg.CopyAgentInstructions = true
		}
		if noProject {
			cfg.NoProject = true
		}
		if docker {
			cfg.Docker = true
		}
		if clipboard {
			cfg.Clipboard = true
		}
		if openBridge {
			cfg.OpenBridge = true
		}
		if setup {
			cfg.Setup = true
		}
		if len(mounts) > 0 {
			cfg.Mounts = append(cfg.Mounts, mounts...)
		}
		if len(excludes) > 0 {
			cfg.Exclude = append(cfg.Exclude, excludes...)
		}
		if len(copyAs) > 0 {
			cfg.CopyAs = append(cfg.CopyAs, copyAs...)
		}
		if len(envVars) > 0 {
			cfg.Env = append(cfg.Env, envVars...)
		}
		if len(envFromHost) > 0 {
			cfg.EnvFromHost = append(cfg.EnvFromHost, envFromHost...)
		}

		if cpus != "" {
			cfg.CPUs = cpus
		}
		if memoryLimit != "" {
			cfg.Memory = memoryLimit
		}
		if shmSize != "" {
			cfg.ShmSize = shmSize
		}
		if gpus != "" {
			cfg.GPUs = gpus
		}

		if len(devices) > 0 {
			cfg.Devices = append(cfg.Devices, devices...)
		}
		if len(capAdd) > 0 {
			cfg.CapAdd = append(cfg.CapAdd, capAdd...)
		}
		if len(capDrop) > 0 {
			cfg.CapDrop = append(cfg.CapDrop, capDrop...)
		}
		if len(runtimeArgs) > 0 {
			cfg.RuntimeArgs = append(cfg.RuntimeArgs, runtimeArgs...)
		}
		if packages != "" {
			cfg.Customize.Packages = append(cfg.Customize.Packages, parseCommaSeparatedValues(packages)...)
		}
		if customizeFile != "" {
			cfg.Customize.Dockerfile = customizeFile
		}
		if rebuildImage {
			cfg.RebuildImage = true
		}
		if ensureLatest {
			cfg.EnsureLatest = true
		}
		return nil
	}
}

func parseBaseFlagsWithConfig(name string, args []string, projectDir string, cfg Config) (Config, []string, error) {
	fs, applyFlags := newBaseFlagSet(name)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage()
			return Config{}, nil, errHelp
		}
		return Config{}, nil, err
	}
	if err := applyFlags(&cfg); err != nil {
		return Config{}, nil, err
	}

	// Validate conflicting options after config + CLI values have been merged.
	if err := validateConfigConflicts(cfg); err != nil {
		return cfg, nil, err
	}
	if err := validateRuntimeOptions(cfg); err != nil {
		return cfg, nil, err
	}
	if err := validateCustomizeConfig(cfg.Customize); err != nil {
		return cfg, nil, err
	}
	if err := validateProjectFilteringConfig(cfg, projectDir); err != nil {
		return cfg, nil, err
	}

	return cfg, fs.Args(), nil
}

func validateConfigConflicts(cfg Config) error {
	if err := validateDefaultHarness(cfg.DefaultHarness); err != nil {
		return err
	}
	if cfg.Network != "" && cfg.NoNetwork {
		return fmt.Errorf("cannot use --network with --no-network")
	}
	if cfg.Docker && cfg.NoNetwork {
		return fmt.Errorf("cannot use --docker with --no-network")
	}
	if cfg.Clipboard && cfg.NoNetwork {
		return fmt.Errorf("cannot use --clipboard with --no-network")
	}
	if cfg.OpenBridge && cfg.NoNetwork {
		return fmt.Errorf("cannot use --open-bridge with --no-network")
	}
	if cfg.HomeVolume != "" {
		if cfg.Scratch {
			return fmt.Errorf("cannot use --home-volume with --scratch")
		}
		if err := validateHomeVolumeName(cfg.HomeVolume); err != nil {
			return err
		}
	}
	if cfg.ReuseLogin && !cfg.Scratch {
		return fmt.Errorf("--reuse-login requires --scratch")
	}
	if cfg.GitLabProxy != "" {
		if cfg.NoNetwork {
			return fmt.Errorf("cannot use --gitlab-proxy with --no-network")
		}
		if _, err := parseGitLabProxyScope(cfg.GitLabProxy); err != nil {
			return err
		}
		if err := validateGitLabProxyEnv(cfg); err != nil {
			return err
		}
	}
	if cfg.NoClaudeAuth && !cfg.ClaudeConfig {
		return fmt.Errorf("cannot use --no-claude-auth without --claude-config")
	}
	if cfg.NoCopilotAuth && !cfg.CopilotConfig {
		return fmt.Errorf("cannot use --no-copilot-auth without --copilot-config")
	}
	if cfg.NoProject {
		if cfg.ReadonlyProject {
			return fmt.Errorf("cannot use --no-project with --readonly-project")
		}
		if len(cfg.Exclude) > 0 {
			return fmt.Errorf("cannot use --no-project with --exclude")
		}
		if len(cfg.CopyAs) > 0 {
			return fmt.Errorf("cannot use --no-project with --copy-as")
		}
	}
	if cfg.Pod != "" {
		if cfg.Network != "" {
			return fmt.Errorf("cannot use --pod with --network")
		}
		if cfg.NoNetwork {
			return fmt.Errorf("cannot use --pod with --no-network")
		}
		if cfg.Docker {
			return fmt.Errorf("cannot use --pod with --docker")
		}
	}
	return nil
}

func validateRuntimeConstraints(cfg Config) error {
	if cfg.Pod == "" && !cfg.SSHAgent {
		return nil
	}

	runtimePath, err := resolveRuntime(cfg.Runtime)
	if err != nil {
		return err
	}
	if cfg.Pod != "" && filepath.Base(runtimePath) != "podman" {
		return fmt.Errorf("--pod requires the podman runtime (set --runtime podman)")
	}
	if cfg.SSHAgent {
		if err := validateSSHAgentRuntime(runtimePath, runtime.GOOS); err != nil {
			return err
		}
	}
	return nil
}

func validateRuntimeOptions(cfg Config) error {
	if cfg.CPUs != "" {
		cpuVal, err := strconv.ParseFloat(cfg.CPUs, 64)
		if err != nil || cpuVal <= 0 {
			return fmt.Errorf("invalid --cpus value %q: must be a positive number", cfg.CPUs)
		}
	}

	for _, field := range []struct {
		name  string
		value string
	}{
		{"memory", cfg.Memory},
		{"shm-size", cfg.ShmSize},
	} {
		if field.value == "" {
			continue
		}
		if !sizePattern.MatchString(field.value) {
			return fmt.Errorf("invalid --%s value %q: expected a number optionally followed by k/m/g/t", field.name, field.value)
		}
	}

	for _, arg := range cfg.RuntimeArgs {
		if strings.TrimSpace(arg) == "" {
			return fmt.Errorf("--runtime-arg entries cannot be blank")
		}
	}
	if err := validateEnvFromHost(cfg.EnvFromHost); err != nil {
		return err
	}
	if err := validateEnvFromHostConflicts(cfg.Env, cfg.EnvFromHost); err != nil {
		return err
	}
	if cfg.ContainerName != "" && !containerNamePattern.MatchString(cfg.ContainerName) {
		return fmt.Errorf("invalid --name value %q: expected letters, numbers, dots, underscores, or dashes, starting with a letter or number", cfg.ContainerName)
	}

	return nil
}

func warnSecurityRelaxations(cfg Config) {
	var categories []string
	if len(cfg.CapAdd) > 0 {
		categories = append(categories, "--cap-add")
	}
	if len(cfg.Devices) > 0 {
		categories = append(categories, "--device")
	}
	if runtimeArgsContainUnconfined(cfg.RuntimeArgs) {
		categories = append(categories, "--security-opt seccomp=unconfined")
	}
	if len(categories) == 0 {
		return
	}
	warn("Security-impacting runtime flags active (%s). Ensure you trust the workload.", strings.Join(categories, ", "))
}

func runtimeArgsContainUnconfined(args []string) bool {
	for _, arg := range args {
		if strings.Contains(strings.ToLower(arg), "seccomp=unconfined") {
			return true
		}
	}
	return false
}

func runShell(cfg Config) error {
	// Run setup if explicitly requested via --setup flag
	if cfg.Setup {
		newCfg, err := runSetup()
		if err != nil {
			// If setup was cancelled, continue with defaults
			if err.Error() == "setup cancelled" {
				info("Using default settings")
			} else {
				return err
			}
		} else {
			// Merge setup results into config (preserving any CLI overrides).
			// mergeConfig applies cfg's non-zero values on top of newCfg,
			// so CLI/config-file settings win and setup fills the gaps.
			mergeConfig(&newCfg, cfg)
			newCfg.Fork = cfg.Fork
			newCfg.HomeVolume = cfg.HomeVolume
			newCfg.ReuseLogin = cfg.ReuseLogin
			newCfg.GitLabProxy = cfg.GitLabProxy
			cfg = newCfg
		}
	}

	// Print logo before entering container
	fmt.Fprint(os.Stderr, colorCyan+logo+colorReset)

	err := runCommand(cfg, []string{"bash"}, true)
	if err != nil {
		return fmt.Errorf("failed to start shell: %w", err)
	}
	return nil
}

func runCommand(cfg Config, command []string, interactive bool) error {
	traceTiming("host: run command start")
	started := time.Now()
	projectDir, err := os.Getwd()
	if err != nil {
		return err
	}
	traceDuration("host: run command get working directory", started)

	// Warn about scratch mode implications
	if cfg.Scratch {
		warn("Scratch mode: /home/yolo and /var/cache are ephemeral (data will not persist)")
		if cfg.ReadonlyProject {
			warn("Scratch mode with readonly-project: /output is ephemeral (copy files out before exiting)")
		}
	}

	if err := traceTimed("host: validate runtime constraints", func() error {
		return validateRuntimeConstraints(cfg)
	}); err != nil {
		return err
	}
	if err := validateScratchLogin(cfg, command); err != nil {
		return err
	}
	if cfg.HomeVolume != "" {
		runtimePath, err := resolveRuntime(cfg.Runtime)
		if err != nil {
			return err
		}
		if err := requireHomeVolume(runtimePath, cfg.HomeVolume); err != nil {
			return err
		}
	}
	if cfg.EnsureLatest {
		started = time.Now()
		err := pullLatestBaseImage(cfg)
		traceDuration("host: pull latest base image", started)
		if err != nil {
			return fmt.Errorf("failed to pull latest base image: %w", err)
		}
	}
	if hasCustomization(cfg) {
		started = time.Now()
		customImage, err := prepareCustomImage(&cfg, projectDir)
		traceDuration("host: prepare custom image", started)
		if err != nil {
			return err
		}
		cfg.Image = customImage
	}
	if cfg.ReuseLogin {
		cfg.scratchLogin, err = prepareScratchLogin(cfg, command)
		if err != nil {
			return err
		}
	}
	warnSecurityRelaxations(cfg)

	// Warn if Docker has low memory (can cause OOM with Claude)
	started = time.Now()
	checkDockerMemory(cfg.Runtime)
	traceDuration("host: check Docker memory", started)

	var clipboard *clipboardBridge
	if cfg.Clipboard {
		started = time.Now()
		clipboard, err = startClipboardBridge(cfg.Runtime)
		traceDuration("host: start clipboard bridge", started)
		if err != nil {
			return err
		}
		defer clipboard.Close()
		cfg.ClipboardEndpoint = clipboard.Endpoint
		cfg.ClipboardToken = clipboard.Token
		info("Host clipboard bridge enabled")
	}
	var open *openBridge
	if cfg.OpenBridge {
		started = time.Now()
		open, err = startOpenBridge(cfg.Runtime)
		traceDuration("host: start open bridge", started)
		if err != nil {
			return err
		}
		defer open.Close()
		cfg.OpenBridgeEndpoint = open.Endpoint
		cfg.OpenBridgeToken = open.Token
		info("Host open bridge enabled")
	}
	if cfg.GitLabProxy != "" {
		scope, err := parseGitLabProxyScope(cfg.GitLabProxy)
		if err != nil {
			return err
		}
		proxy, err := startGitLabProxy(cfg.Runtime, scope)
		if err != nil {
			return err
		}
		defer proxy.Close()
		cfg.gitLabEnv = gitLabProxyLaunchEnv(cfg, proxy.Env)
		info("Read-only GitLab proxy enabled for %s", cfg.GitLabProxy)
	}

	// Ensure Docker network exists before starting container
	if cfg.Docker {
		networkName := cfg.Network
		if networkName == "" {
			networkName = "yolobox-net"
		}
		started = time.Now()
		err := ensureDockerNetwork(cfg.Runtime, networkName)
		traceDuration("host: ensure Docker network", started)
		if err != nil {
			return err
		}
	}

	started = time.Now()
	args, cleanupPaths, err := buildRunArgs(cfg, projectDir, command, interactive)
	traceDuration("host: build runtime args", started)
	if err != nil {
		return err
	}
	// Clean up temp files after the container exits, regardless of outcome
	defer func() {
		for _, p := range cleanupPaths {
			_ = os.RemoveAll(p)
		}
	}()
	return traceTimed("host: runtime execution", func() error {
		if cfg.scratchLogin != "" {
			return execRuntime(cfg.Runtime, args, scratchLoginEnv+"="+cfg.scratchLogin)
		}
		return execRuntime(cfg.Runtime, args)
	})
}

func formatTomlStringSlice(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		quoted = append(quoted, fmt.Sprintf("%q", v))
	}
	if len(quoted) == 0 {
		return "[]"
	}
	return fmt.Sprintf("[%s]", strings.Join(quoted, ", "))
}

func parseMultilineInput(input string) []string {
	if input == "" {
		return nil
	}
	input = strings.ReplaceAll(input, "\r\n", "\n")
	lines := strings.Split(input, "\n")
	var values []string
	for _, line := range lines {
		val := strings.TrimSpace(line)
		if val == "" {
			continue
		}
		values = append(values, val)
	}
	return values
}

// yoloboxTheme returns a custom huh theme matching the yolobox brand
func yoloboxTheme() *huh.Theme {
	t := huh.ThemeBase()

	purple := lipgloss.Color("35") // magenta/purple
	cyan := lipgloss.Color("36")   // cyan
	yellow := lipgloss.Color("33") // yellow
	white := lipgloss.Color("15")  // bright white

	// Title styling - purple and bold
	t.Focused.Title = t.Focused.Title.Foreground(purple).Bold(true)
	t.Focused.Description = t.Focused.Description.Foreground(white)

	// Selection styling
	t.Focused.SelectSelector = t.Focused.SelectSelector.Foreground(yellow)
	t.Focused.SelectedOption = t.Focused.SelectedOption.Foreground(cyan)
	t.Focused.UnselectedOption = t.Focused.UnselectedOption.Foreground(white)

	// Multi-select styling
	t.Focused.MultiSelectSelector = t.Focused.MultiSelectSelector.Foreground(yellow)
	t.Focused.SelectedPrefix = lipgloss.NewStyle().Foreground(cyan).SetString("[x] ")
	t.Focused.UnselectedPrefix = lipgloss.NewStyle().Foreground(white).SetString("[ ] ")

	return t
}

// runSetup runs the interactive setup wizard
func runSetup() (Config, error) {
	cfg, err := loadSetupDefaults()
	if err != nil {
		return Config{}, err
	}

	// Form fields
	var selectedOptions []string
	copyClaudeAuth := !cfg.NoClaudeAuth
	copyCopilotAuth := !cfg.NoCopilotAuth
	defaultHarness := displayDefaultHarness(cfg.DefaultHarness)
	containerName := cfg.ContainerName
	podName := cfg.Pod
	cpuLimit := cfg.CPUs
	memoryLimit := cfg.Memory
	shmLimit := cfg.ShmSize
	gpuSetting := cfg.GPUs
	deviceList := strings.Join(cfg.Devices, "\n")
	capAddList := strings.Join(cfg.CapAdd, "\n")
	capDropList := strings.Join(cfg.CapDrop, "\n")
	runtimeArgList := strings.Join(cfg.RuntimeArgs, "\n")

	// Initialize from current config
	if cfg.GitConfig {
		selectedOptions = append(selectedOptions, "git_config")
	}
	if cfg.ClaudeConfig {
		selectedOptions = append(selectedOptions, "claude_config")
	}
	if cfg.CodexConfig {
		selectedOptions = append(selectedOptions, "codex_config")
	}
	if cfg.CopilotConfig {
		selectedOptions = append(selectedOptions, "copilot_config")
	}
	if cfg.GeminiConfig {
		selectedOptions = append(selectedOptions, "gemini_config")
	}
	if cfg.KimiConfig {
		selectedOptions = append(selectedOptions, "kimi_config")
	}
	if cfg.OpencodeConfig {
		selectedOptions = append(selectedOptions, "opencode_config")
	}
	if cfg.PiConfig {
		selectedOptions = append(selectedOptions, "pi_config")
	}
	if cfg.GhToken {
		selectedOptions = append(selectedOptions, "gh_token")
	}
	if cfg.RTK {
		selectedOptions = append(selectedOptions, "rtk")
	}
	if cfg.SSHAgent {
		selectedOptions = append(selectedOptions, "ssh_agent")
	}
	if cfg.NoNetwork {
		selectedOptions = append(selectedOptions, "no_network")
	}
	if cfg.NoEnvPassthrough {
		selectedOptions = append(selectedOptions, "no_env_passthrough")
	}
	if cfg.NoYolo {
		selectedOptions = append(selectedOptions, "no_yolo")
	}
	if cfg.Docker {
		selectedOptions = append(selectedOptions, "docker")
	}
	if cfg.Clipboard {
		selectedOptions = append(selectedOptions, "clipboard")
	}
	if cfg.OpenBridge {
		selectedOptions = append(selectedOptions, "open_bridge")
	}
	if cfg.NoProject {
		selectedOptions = append(selectedOptions, "no_project")
	}

	// Print header with box
	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("35")). // purple
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("35")).
		Padding(0, 2)

	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, headerStyle.Render("yolobox setup"))
	fmt.Fprintln(os.Stderr)

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Default command for bare yolobox").
				Description("Choose none for a shell. Use the CLI flags to add instructions or reuse a login in one fresh session").
				Options(
					huh.NewOption("None (interactive shell)", noDefaultHarness),
					huh.NewOption("Claude", "claude"),
					huh.NewOption("Codex", "codex"),
					huh.NewOption("Gemini", "gemini"),
					huh.NewOption("Kimi Code", "kimi"),
					huh.NewOption("Antigravity", "agy"),
					huh.NewOption("OpenCode v2", "opencode"),
					huh.NewOption("Copilot", "copilot"),
				).
				Value(&defaultHarness),
		),
		huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title("What do you want inside the box?").
				Options(
					huh.NewOption("Git identity (copy ~/.gitconfig)", "git_config"),
					huh.NewOption("Claude config (sync ~/.claude; live projects)", "claude_config"),
					huh.NewOption("Codex config (sync ~/.codex; live sessions)", "codex_config"),
					huh.NewOption("Copilot config (sync ~/.copilot; live sessions)", "copilot_config"),
					huh.NewOption("Gemini/Antigravity config (copy ~/.gemini)", "gemini_config"),
					huh.NewOption("Kimi Code config (sync ~/.kimi-code)", "kimi_config"),
					huh.NewOption("OpenCode config (copy ~/.config/opencode)", "opencode_config"),
					huh.NewOption("Pi config (copy ~/.pi/agent)", "pi_config"),
					huh.NewOption("GitHub token (gh + HTTPS git auth)", "gh_token"),
					huh.NewOption("RTK compression (supported AI CLIs)", "rtk"),
					huh.NewOption("SSH agent (Docker Desktop/Colima on macOS; not Podman machine)", "ssh_agent"),
					huh.NewOption("Docker socket (run containers from sandbox)", "docker"),
					huh.NewOption("Host clipboard (text copy/paste bridge; requires network)", "clipboard"),
					huh.NewOption("Host open bridge (open URLs in host browser; requires network)", "open_bridge"),
					huh.NewOption("No automatic project mount (advanced; provide mounts/workdir)", "no_project"),
					huh.NewOption("No network (disables network, pod, Docker, and host bridges including GitLab)", "no_network"),
					huh.NewOption("No env passthrough (disable automatic host env vars)", "no_env_passthrough"),
					huh.NewOption("No YOLO (wrapped AI CLIs only; ACP uses client modes)", "no_yolo"),
				).
				Value(&selectedOptions),
		),
		huh.NewGroup(
			huh.NewConfirm().
				Title("Copy your host Claude login into the box?").
				Description("Choose No to keep the box login independent; only applies when Claude config is selected").
				Value(&copyClaudeAuth),
		),
		huh.NewGroup(
			huh.NewConfirm().
				Title("Copy your host Copilot login into the box?").
				Description("Choose No to keep the box login independent; only applies when Copilot config is selected").
				Value(&copyCopilotAuth),
		),
		huh.NewGroup(
			huh.NewInput().
				Title("Default container name (--name)").
				Description("Optional; concurrent boxes need unique names and share persistent state").
				Placeholder("e.g. yolobox-dev").
				Value(&containerName),
			huh.NewInput().
				Title("Podman pod (optional)").
				Description("Join an existing Podman pod by name (shares its network)").
				Placeholder("e.g. mypod").
				Value(&podName),
		),
		huh.NewGroup(
			huh.NewInput().
				Title("Default CPU limit (--cpus)").
				Description("Optional, supports fractions like 1.5").
				Placeholder("e.g. 2").
				Value(&cpuLimit),
			huh.NewInput().
				Title("Default memory limit (--memory)").
				Description("Optional, e.g., 4g or 512m").
				Placeholder("e.g. 4g").
				Value(&memoryLimit),
			huh.NewInput().
				Title("Default shm size (--shm-size)").
				Description("Optional, e.g., 1g for Playwright").
				Placeholder("e.g. 1g").
				Value(&shmLimit),
			huh.NewInput().
				Title("Default GPUs (--gpus)").
				Description("Optional, e.g., all or device=0").
				Placeholder("e.g. all").
				Value(&gpuSetting),
		),
		huh.NewGroup(
			huh.NewText().
				Title("Devices (--device)").
				Description("One per line, e.g., /dev/kvm:/dev/kvm").
				Lines(3).
				Placeholder("/dev/kvm:/dev/kvm").
				Value(&deviceList),
			huh.NewText().
				Title("Added capabilities (--cap-add)").
				Description("One per line, e.g., SYS_PTRACE").
				Lines(3).
				Placeholder("SYS_PTRACE").
				Value(&capAddList),
			huh.NewText().
				Title("Dropped capabilities (--cap-drop)").
				Description("One per line").
				Lines(3).
				Value(&capDropList),
			huh.NewText().
				Title("Raw runtime args (--runtime-arg)").
				Description("One per line, passed directly to Docker/Podman").
				Lines(4).
				Placeholder("--security-opt seccomp=unconfined").
				Value(&runtimeArgList),
		),
	).WithTheme(yoloboxTheme())

	err = form.Run()
	if err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return Config{}, fmt.Errorf("setup cancelled")
		}
		return Config{}, err
	}

	// Build config from form values
	cfg.DefaultHarness = defaultHarness
	cfg.GitConfig = contains(selectedOptions, "git_config")
	cfg.ClaudeConfig = contains(selectedOptions, "claude_config")
	cfg.NoClaudeAuth = cfg.ClaudeConfig && !copyClaudeAuth
	cfg.CodexConfig = contains(selectedOptions, "codex_config")
	cfg.CopilotConfig = contains(selectedOptions, "copilot_config")
	cfg.NoCopilotAuth = cfg.CopilotConfig && !copyCopilotAuth
	cfg.GeminiConfig = contains(selectedOptions, "gemini_config")
	cfg.KimiConfig = contains(selectedOptions, "kimi_config")
	cfg.OpencodeConfig = contains(selectedOptions, "opencode_config")
	cfg.PiConfig = contains(selectedOptions, "pi_config")
	cfg.GhToken = contains(selectedOptions, "gh_token")
	cfg.RTK = contains(selectedOptions, "rtk")
	cfg.SSHAgent = contains(selectedOptions, "ssh_agent")
	cfg.Docker = contains(selectedOptions, "docker")
	cfg.Clipboard = contains(selectedOptions, "clipboard")
	cfg.OpenBridge = contains(selectedOptions, "open_bridge")
	cfg.NoProject = contains(selectedOptions, "no_project")
	cfg.NoNetwork = contains(selectedOptions, "no_network")
	cfg.NoEnvPassthrough = contains(selectedOptions, "no_env_passthrough")
	cfg.NoYolo = contains(selectedOptions, "no_yolo")
	cfg.ContainerName = strings.TrimSpace(containerName)
	cfg.Pod = strings.TrimSpace(podName)
	cfg.CPUs = strings.TrimSpace(cpuLimit)
	cfg.Memory = strings.TrimSpace(memoryLimit)
	cfg.ShmSize = strings.TrimSpace(shmLimit)
	cfg.GPUs = strings.TrimSpace(gpuSetting)
	cfg.Devices = parseMultilineInput(deviceList)
	cfg.CapAdd = parseMultilineInput(capAddList)
	cfg.CapDrop = parseMultilineInput(capDropList)
	cfg.RuntimeArgs = parseMultilineInput(runtimeArgList)

	if err := validateConfigConflicts(cfg); err != nil {
		return cfg, err
	}
	if err := validateRuntimeOptions(cfg); err != nil {
		return cfg, err
	}

	// Save to global config
	if err := saveGlobalConfig(cfg); err != nil {
		return cfg, err
	}

	path, _ := globalConfigPath()
	success("Locked in! Config saved to %s", path)
	fmt.Fprintf(os.Stderr, "  %sRun %syolobox setup%s%s anytime to change these settings.%s\n\n", colorCyan, colorBold, colorReset, colorCyan, colorReset)

	return cfg, nil
}

// contains checks if a string slice contains a value
func contains(slice []string, val string) bool {
	for _, s := range slice {
		if s == val {
			return true
		}
	}
	return false
}

func normalizeDefaultHarness(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" || value == noDefaultHarness {
		return ""
	}
	return value
}

func displayDefaultHarness(value string) string {
	if harness := normalizeDefaultHarness(value); harness != "" {
		return harness
	}
	return noDefaultHarness
}

func validateDefaultHarness(value string) error {
	harness := normalizeDefaultHarness(value)
	if harness == "" {
		return nil
	}
	if !isToolShortcut(harness) {
		return fmt.Errorf("invalid default_harness %q; expected one of: %s, %s", value, noDefaultHarness, strings.Join(toolShortcuts, ", "))
	}
	return nil
}

// isToolShortcut checks if a command is a tool shortcut
func isToolShortcut(cmd string) bool {
	return contains(toolShortcuts, cmd)
}

// splitToolArgs separates yolobox flags from tool flags for shortcuts.
// This allows `yolobox claude --resume` to pass --resume to claude instead of
// failing because --resume is not a known yolobox flag.
func splitToolArgs(args []string) (yoloboxArgs, toolArgs []string) {
	knownFlags := map[string]bool{
		"runtime": true, "image": true, "name": true, "network": true, "pod": true,
		"ssh-agent": true, "no-ssh-agent": true, "readonly-project": true, "no-network": true, "no-env-passthrough": true,
		"no-yolo": true, "scratch": true, "reuse-login": true, "home-volume": true, "gitlab-proxy": true,
		"claude-config": true, "no-claude-auth": true,
		"codex-config": true, "copilot-config": true, "no-copilot-auth": true, "gemini-config": true, "kimi-config": true, "opencode-config": true, "pi-config": true, "git-config": true, "gh-token": true, "rtk": true,
		"copy-agent-instructions": true, "instructions": true, "no-project": true, "docker": true, "setup": true, "mount": true,
		"clipboard": true, "open-bridge": true,
		"exclude": true, "copy-as": true,
		"env": true, "env-from-host": true, "h": true, "help": true, "platform": true,
		"cpus": true, "memory": true, "shm-size": true, "gpus": true,
		"device": true, "cap-add": true, "cap-drop": true, "runtime-arg": true,
		"packages": true, "customize-file": true, "rebuild-image": true, "ensure-latest": true,
	}

	flagsWithValues := map[string]bool{
		"runtime": true, "image": true, "name": true, "network": true, "pod": true, "platform": true,
		"mount": true, "exclude": true, "copy-as": true, "env": true, "env-from-host": true, "instructions": true,
		"home-volume": true, "gitlab-proxy": true, "cpus": true, "memory": true,
		"shm-size": true, "device": true, "cap-add": true, "cap-drop": true,
		"gpus": true, "runtime-arg": true, "packages": true, "customize-file": true,
	}

	i := 0
	for i < len(args) {
		arg := args[i]

		if arg == "--" {
			// Everything after -- goes to the tool
			return yoloboxArgs, args[i+1:]
		}

		if !strings.HasPrefix(arg, "-") {
			// Non-flag argument - this and rest go to tool
			return yoloboxArgs, args[i:]
		}

		// It's a flag, extract the name
		flagName := strings.TrimLeft(arg, "-")
		hasValue := false
		if idx := strings.Index(flagName, "="); idx != -1 {
			flagName = flagName[:idx]
			hasValue = true
		}

		if !knownFlags[flagName] {
			// Unknown flag - this and rest go to tool
			return yoloboxArgs, args[i:]
		}

		// Known yolobox flag
		yoloboxArgs = append(yoloboxArgs, arg)
		i++

		// If it's a flag that takes a value and doesn't have =, consume next arg
		if flagsWithValues[flagName] && !hasValue && i < len(args) && !strings.HasPrefix(args[i], "-") {
			yoloboxArgs = append(yoloboxArgs, args[i])
			i++
		}
	}

	return yoloboxArgs, nil
}

func rtkTargetForCommand(command []string) string {
	if len(command) == 0 {
		return ""
	}
	switch target := filepath.Base(command[0]); target {
	case "claude", "codex", "gemini", "opencode":
		return target
	default:
		return ""
	}
}

func buildRunArgs(cfg Config, projectDir string, command []string, interactive bool) ([]string, []string, error) {
	traceTiming("host: build args start")
	started := time.Now()
	absProject, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, nil, err
	}
	traceDuration("host: resolve project path", started)
	var instructionsPayload string
	if cfg.InstructionsFile != "" {
		instructionsPayload, err = encodeSessionInstructions(cfg.InstructionsFile, absProject)
		if err != nil {
			return nil, nil, err
		}
	}
	projectMountTarget := absProject
	containerWorkingDir := absProject
	if cfg.Fork.Name != "" {
		absProject = cfg.Fork.Copy
		projectMountTarget = cfg.Fork.Source
		containerWorkingDir = cfg.Fork.Source
	}

	// cleanupPaths collects temp files/dirs created during arg building
	// that should be removed after the container exits
	var cleanupPaths []string

	// Check if we're using Apple container (doesn't support file mounts)
	appleContainer := isAppleContainer(cfg.Runtime)
	if appleContainer && (len(cfg.Exclude) > 0 || len(cfg.CopyAs) > 0) {
		return nil, nil, fmt.Errorf("--exclude and --copy-as are not supported with Apple container runtime")
	}
	platform, err := effectivePlatform(cfg)
	if err != nil {
		return nil, nil, err
	}
	if appleContainer && platform != "" {
		return nil, nil, fmt.Errorf("--platform is not supported with Apple container runtime")
	}

	containerArch, err := resolveContainerArch(cfg)
	if err != nil {
		return nil, nil, err
	}

	// Check if we're using rootless Podman (needs --userns=keep-id for bind mount permissions)
	rootlessPodman := isRootlessPodman(cfg.Runtime)

	args := []string{"run", "--rm"}
	args = appendRunFlag(args, "name", cfg.ContainerName)
	args = appendRunFlag(args, "platform", dockerPlatform(platform))

	// Rootless Podman: map the host user to container UID 1000 (yolo) so
	// bind-mounted files are accessible. Without this, the host user maps to
	// root inside the user namespace and the yolo user cannot write to mounts.
	if rootlessPodman {
		args = append(args, "--userns=keep-id:uid=1000,gid=1000")
	}

	// Docker/Podman PTYs merge stdout/stderr, so only attach a TTY when the
	// command is actually interactive.
	stdinTTY := term.IsTerminal(int(os.Stdin.Fd()))
	stdoutTTY := term.IsTerminal(int(os.Stdout.Fd()))
	if shouldAttachTTY(command, interactive, stdinTTY, stdoutTTY) {
		args = append(args, "-it")
	} else if !stdinTTY {
		args = append(args, "-i")
	}

	args = append(args, "-e", "YOLOBOX=1")
	if timingValue := timingEnvForContainer(); timingValue != "" {
		args = append(args, "-e", "YOLOBOX_TIMING="+timingValue)
	}

	if !cfg.NoProject {
		args = append(args, "-w", containerWorkingDir)
		args = append(args, "-e", "YOLOBOX_PROJECT_PATH="+containerWorkingDir)
	}

	// Pass host UID/GID so the entrypoint can match the yolo user and repair
	// persistent named-volume ownership. This is still needed with --no-project,
	// because /home/yolo may have been remapped by an earlier run.
	// Skip for rootless Podman where --userns=keep-id handles UID mapping.
	if !rootlessPodman {
		if info, err := os.Stat(absProject); err == nil {
			if stat, ok := info.Sys().(*syscall.Stat_t); ok {
				args = append(args, "-e", fmt.Sprintf("YOLOBOX_HOST_UID=%d", stat.Uid))
				args = append(args, "-e", fmt.Sprintf("YOLOBOX_HOST_GID=%d", stat.Gid))
			}
		}
	}

	if cfg.NoYolo {
		args = append(args, "-e", "NO_YOLO=1")
	}
	if cfg.RTK {
		args = append(args, "-e", "YOLOBOX_RTK=1")
		if target := rtkTargetForCommand(command); target != "" {
			args = append(args, "-e", "YOLOBOX_RTK_TARGET="+target)
		}
	}
	if cfg.NoClaudeAuth {
		args = append(args, "-e", "YOLOBOX_NO_CLAUDE_AUTH=1")
	}
	if cfg.NoCopilotAuth {
		args = append(args, "-e", "YOLOBOX_NO_COPILOT_AUTH=1")
	}
	hostBridgeRuntimeArgsAdded := false
	if cfg.Clipboard {
		args = append(args,
			"-e", "YOLOBOX_CLIPBOARD=1",
			"-e", "YOLOBOX_CLIPBOARD_ENDPOINT="+cfg.ClipboardEndpoint,
			"-e", "YOLOBOX_CLIPBOARD_TOKEN="+cfg.ClipboardToken,
		)
		args = append(args, hostBridgeRuntimeArgs(cfg.Runtime)...)
		hostBridgeRuntimeArgsAdded = true
	}
	if cfg.OpenBridge {
		args = append(args,
			"-e", "YOLOBOX_OPEN_BRIDGE=1",
			"-e", "YOLOBOX_OPEN_BRIDGE_ENDPOINT="+cfg.OpenBridgeEndpoint,
			"-e", "YOLOBOX_OPEN_BRIDGE_TOKEN="+cfg.OpenBridgeToken,
		)
		if !hostBridgeRuntimeArgsAdded {
			args = append(args, hostBridgeRuntimeArgs(cfg.Runtime)...)
			hostBridgeRuntimeArgsAdded = true
		}
	}
	if len(cfg.gitLabEnv) > 0 && !hostBridgeRuntimeArgsAdded {
		args = append(args, hostBridgeRuntimeArgs(cfg.Runtime)...)
	}
	if !cfg.NoEnvPassthrough {
		if termEnv := os.Getenv("TERM"); termEnv != "" {
			args = append(args, "-e", "TERM="+termEnv)
		}
		if lang := os.Getenv("LANG"); lang != "" {
			args = append(args, "-e", "LANG="+lang)
		}
		if tz := detectTimezone(); tz != "" {
			args = append(args, "-e", "TZ="+tz)
		}
	}

	// Host env aliases own their container variable outright. Suppress any
	// competing automatic forwarding of the same key instead of relying on the
	// runtime's duplicate "-e" precedence, so a least-privilege alias cannot be
	// shadowed by the very variable it replaces.
	aliasedEnvKeys := envFromHostKeySet(cfg.EnvFromHost)

	// Auto-passthrough common API keys unless disabled for untrusted work.
	autoPassthroughEnvKeys := make([]string, 0, len(autoPassthroughEnvVars))
	if !cfg.NoEnvPassthrough {
		for _, key := range autoPassthroughEnvVars {
			if cfg.GitLabProxy != "" && isGitLabProxyEnv(key) {
				continue
			}
			if cfg.NoClaudeAuth && key == "CLAUDE_CODE_OAUTH_TOKEN" {
				continue
			}
			if cfg.NoCopilotAuth && key == "COPILOT_GITHUB_TOKEN" {
				continue
			}
			if aliasedEnvKeys[key] {
				continue
			}
			if val := os.Getenv(key); val != "" {
				autoPassthroughEnvKeys = append(autoPassthroughEnvKeys, key)
				args = append(args, "-e", key+"="+val)
			}
		}
	}

	// Forward GitHub CLI token (extracted from keychain/credential store)
	ghTokenForwarded := false
	forwardedGhToken := ""
	if cfg.GhToken && aliasedEnvKeys["GH_TOKEN"] {
		warn("Ignoring --gh-token because env_from_host sets GH_TOKEN.")
	}
	if cfg.GhToken && !aliasedEnvKeys["GH_TOKEN"] {
		started = time.Now()
		if token := getGhToken(); token != "" {
			args = append(args, "-e", "GH_TOKEN="+token)
			ghTokenForwarded = true
			forwardedGhToken = token
		}
		traceDuration("host: get GitHub token", started)
	}

	// User-specified env vars
	for _, env := range cfg.Env {
		args = append(args, "-e", env)
	}

	// Host variables aliased into the container under a different name
	aliasArgs, err := hostEnvAliasArgs(cfg.EnvFromHost)
	if err != nil {
		return nil, nil, err
	}
	args = append(args, aliasArgs...)

	// Forward the host Copilot login. Copilot stores OAuth tokens in the OS
	// keychain, which the container cannot reach, so hand the token over via
	// COPILOT_GITHUB_TOKEN unless the caller already supplied a login through
	// COPILOT_GITHUB_TOKEN, GH_TOKEN (including --gh-token), or GITHUB_TOKEN.
	if cfg.CopilotConfig && !cfg.NoCopilotAuth && !copilotAuthEnvProvided(cfg, autoPassthroughEnvKeys, forwardedGhToken) {
		started = time.Now()
		token, found := getCopilotToken()
		if token != "" {
			args = append(args, "-e", "COPILOT_GITHUB_TOKEN="+token)
		} else if !found {
			warn("No host Copilot login found to sync; run /login inside the box or set COPILOT_GITHUB_TOKEN.")
		}
		traceDuration("host: get Copilot token", started)
	}

	if !cfg.NoProject {
		started = time.Now()
		projectMountSource, overlayCleanupPaths, err := buildProjectFilterMounts(cfg, absProject)
		traceDuration("host: build project mounts", started)
		if err != nil {
			return nil, nil, err
		}
		cleanupPaths = append(cleanupPaths, overlayCleanupPaths...)

		// Project mount at its real container path (for session continuity).
		// A symlink /workspace -> real path is created by the entrypoint
		projectMount := projectMountSource + ":" + projectMountTarget
		if cfg.ReadonlyProject {
			projectMount += ":ro"
			// Create a writable output directory
			if cfg.Scratch {
				args = append(args, "-v", "/output") // anonymous volume, deleted with container
			} else {
				args = append(args, "-v", persistentVolumeMount(volumeNameForArch("yolobox-output", containerArch), "/output", rootlessPodman))
			}
		}
		args = append(args, "-v", projectMount)
	}

	// Named volumes for persistence (skip if --scratch).
	// Rootless Podman needs a shared SELinux label (:z) so starting another
	// container does not revoke existing containers' access to these volumes.
	// :U also repairs older keep-id volumes that were created with
	// subordinate-ID ownership and now appear as uid/gid 999 in-container.
	if !cfg.Scratch {
		homeVolume := cfg.HomeVolume
		if homeVolume == "" {
			homeVolume = volumeNameForArch("yolobox-home", containerArch)
		}
		args = append(args, "-v", persistentVolumeMount(homeVolume, "/home/yolo", rootlessPodman))
		args = append(args, "-v", persistentVolumeMount(volumeNameForArch("yolobox-cache", containerArch), "/var/cache", rootlessPodman))
	}

	// For Apple container, we need to collect files and mount via a temp directory
	// (Apple container only supports directory mounts, not file mounts)
	var appleContainerFiles map[string]string
	if appleContainer {
		appleContainerFiles = make(map[string]string)
	}

	// Mount Claude config from host to the entrypoint import area. Project
	// history is mounted live so resume state stays current without copying the
	// hottest part of ~/.claude on every start.
	if cfg.ClaudeConfig {
		started = time.Now()
		home, err := hostHomeDir()
		if err != nil {
			return nil, nil, err
		}
		claudeConfigDir := filepath.Join(home, ".claude")
		if _, err := os.Stat(claudeConfigDir); err == nil {
			stagingRootExclusions := map[string]bool{"debug": true}
			claudeProjectsDir := filepath.Join(claudeConfigDir, "projects")
			if info, err := os.Stat(claudeProjectsDir); err == nil && info.IsDir() {
				projectsMountSrc := claudeProjectsDir
				if resolved, err := filepath.EvalSymlinks(claudeProjectsDir); err == nil {
					projectsMountSrc = resolved
				}
				args = append(args, "-v", projectsMountSrc+":/host-claude-projects:rw")
				args = append(args, "-e", "YOLOBOX_CLAUDE_PROJECTS=1")
				stagingRootExclusions["projects"] = true
			}
			mountSrc := claudeConfigDir
			if cfg.NoClaudeAuth {
				staged, err := stageDirResolvingSymlinksExcludingRoot(claudeConfigDir, map[string]bool{
					".credentials.json":   true,
					".oauth_refresh.lock": true,
				}, stagingRootExclusions)
				if err != nil {
					return nil, nil, fmt.Errorf("failed to stage Claude config without host authentication: %w", err)
				}
				mountSrc = staged
				cleanupPaths = append(cleanupPaths, staged)
			} else if dirContainsSymlinksExcludingRoot(claudeConfigDir, stagingRootExclusions) {
				staged, err := stageDirResolvingSymlinksExcludingRoot(claudeConfigDir, nil, stagingRootExclusions)
				if err != nil {
					warn("Failed to resolve symlinks in %s: %s", claudeConfigDir, err)
				} else {
					mountSrc = staged
					cleanupPaths = append(cleanupPaths, staged)
				}
			}
			args = append(args, "-v", mountSrc+":/host-claude/.claude:ro")
		}
		claudeConfigFile := filepath.Join(home, ".claude.json")
		if _, err := os.Stat(claudeConfigFile); err == nil {
			// Preprocess to remove installMethod (host install method doesn't apply in container)
			var processedPath string
			if cfg.NoClaudeAuth {
				processedPath = preprocessClaudeConfigWithoutAuth(claudeConfigFile)
			} else {
				processedPath = preprocessClaudeConfig(claudeConfigFile)
			}
			if processedPath != "" {
				cleanupPaths = append(cleanupPaths, processedPath)
				if appleContainer {
					appleContainerFiles[processedPath] = "claude/.claude.json"
				} else {
					args = append(args, "-v", processedPath+":/host-claude/.claude.json:ro")
				}
			}
		}
		// On macOS, extract OAuth credentials from Keychain and mount as .credentials.json
		// Write to unique temp file in ~/.yolobox/tmp/ (unique per invocation to
		// avoid conflicts when multiple yolobox instances run concurrently)
		if !cfg.NoClaudeAuth {
			if creds := getClaudeCredentials(); creds != "" {
				// Staging stays on the process home, which the runtime can
				// see, even when config comes from YOLOBOX_HOST_HOME.
				stagingHome, _ := os.UserHomeDir()
				tmpDir := filepath.Join(stagingHome, ".yolobox", "tmp")
				if err := os.MkdirAll(tmpDir, 0700); err == nil {
					f, err := os.CreateTemp(tmpDir, "claude-credentials-*.json")
					if err == nil {
						if _, writeErr := f.Write([]byte(creds)); writeErr == nil {
							if closeErr := f.Close(); closeErr == nil {
								if chmodErr := os.Chmod(f.Name(), 0600); chmodErr == nil {
									credsPath := f.Name()
									cleanupPaths = append(cleanupPaths, credsPath)
									if appleContainer {
										appleContainerFiles[credsPath] = "claude/.credentials.json"
									} else {
										args = append(args, "-v", credsPath+":/host-claude/.credentials.json:ro")
									}
								} else {
									_ = os.Remove(f.Name())
								}
							} else {
								_ = os.Remove(f.Name())
							}
						} else {
							_ = f.Close()
							_ = os.Remove(f.Name())
						}
					}
				}
			}
		}
		traceDuration("host: mount Claude config", started)
	}

	// Mount Gemini/Antigravity config from host to staging area (copied to /home/yolo by entrypoint)
	if cfg.GeminiConfig {
		started = time.Now()
		home, err := hostHomeDir()
		if err != nil {
			return nil, nil, err
		}
		geminiConfigDir := filepath.Join(home, ".gemini")
		if _, err := os.Stat(geminiConfigDir); err == nil {
			mountSrc := geminiConfigDir
			if dirContainsSymlinks(geminiConfigDir) {
				staged, err := stageDirResolvingSymlinks(geminiConfigDir)
				if err != nil {
					warn("Failed to resolve symlinks in %s: %s", geminiConfigDir, err)
				} else {
					mountSrc = staged
					cleanupPaths = append(cleanupPaths, staged)
				}
			}
			args = append(args, "-v", mountSrc+":/host-gemini/.gemini:ro")
		}
		traceDuration("host: mount Gemini/Antigravity config", started)
	}

	// Mount Kimi Code config from host to staging area (synced to /home/yolo by entrypoint)
	if cfg.KimiConfig {
		started = time.Now()
		home, err := hostHomeDir()
		if err != nil {
			return nil, nil, err
		}
		kimiConfigDir := filepath.Join(home, ".kimi-code")
		if _, err := os.Stat(kimiConfigDir); err == nil {
			args = append(args, "-v", kimiConfigDir+":/host-kimi/.kimi-code:ro")
		}
		traceDuration("host: mount Kimi Code config", started)
	}

	// Mount OpenCode config from host to staging area (copied to /home/yolo by entrypoint)
	if cfg.OpencodeConfig {
		started = time.Now()
		home, err := hostHomeDir()
		if err != nil {
			return nil, nil, err
		}
		opencodeConfigDir := filepath.Join(home, ".config", "opencode")
		if _, err := os.Stat(opencodeConfigDir); err == nil {
			mountSrc := opencodeConfigDir
			if dirContainsSymlinks(opencodeConfigDir) {
				staged, err := stageDirResolvingSymlinks(opencodeConfigDir)
				if err != nil {
					warn("Failed to resolve symlinks in %s: %s", opencodeConfigDir, err)
				} else {
					mountSrc = staged
					cleanupPaths = append(cleanupPaths, staged)
				}
			}
			args = append(args, "-v", mountSrc+":/host-opencode/.config/opencode:ro")
		}
		traceDuration("host: mount OpenCode config", started)
	}

	// Mount Pi config from host to staging area (copied to /home/yolo by entrypoint)
	if cfg.PiConfig {
		started = time.Now()
		home, err := hostHomeDir()
		if err != nil {
			return nil, nil, err
		}
		piConfigDir := filepath.Join(home, ".pi", "agent")
		if _, err := os.Stat(piConfigDir); err == nil {
			mountSrc := piConfigDir
			if dirContainsSymlinks(piConfigDir) {
				staged, err := stageDirResolvingSymlinks(piConfigDir)
				if err != nil {
					warn("Failed to resolve symlinks in %s: %s", piConfigDir, err)
				} else {
					mountSrc = staged
					cleanupPaths = append(cleanupPaths, staged)
				}
			}
			args = append(args, "-v", mountSrc+":/host-pi/.pi/agent:ro")
		}
		traceDuration("host: mount Pi config", started)
	}

	// Mount Codex config from host to the entrypoint import area. Do not
	// pre-stage it: ~/.codex can be large, and the entrypoint sync is incremental.
	// Sessions are mounted live so resume history stays current without copying
	// the hottest part of the Codex tree.
	if cfg.CodexConfig {
		started = time.Now()
		home, err := hostHomeDir()
		if err != nil {
			return nil, nil, err
		}
		codexConfigDir := filepath.Join(home, ".codex")
		if _, err := os.Stat(codexConfigDir); err == nil {
			args = append(args, "-v", codexConfigDir+":/host-codex/.codex:ro")
			codexSessionsDir := filepath.Join(codexConfigDir, "sessions")
			if info, err := os.Stat(codexSessionsDir); err == nil && info.IsDir() {
				args = append(args, "-v", codexSessionsDir+":/host-codex-sessions:rw")
			}
		}
		traceDuration("host: mount Codex config", started)
	}

	// Mount Copilot config from host to the entrypoint import area. Session
	// state is mounted live so resume history stays current, and config.json
	// is preprocessed separately so auth can be stripped or merged.
	if cfg.CopilotConfig {
		started = time.Now()
		copilotArgs, copilotCleanup, copilotFiles, err := copilotConfigMounts(cfg.NoCopilotAuth, appleContainer)
		if err != nil {
			return nil, nil, err
		}
		cleanupPaths = append(cleanupPaths, copilotCleanup...)
		args = append(args, copilotArgs...)
		for src, dst := range copilotFiles {
			appleContainerFiles[src] = dst
		}
		traceDuration("host: mount Copilot config", started)
	}

	// Mount git config from host to staging area (copied to /home/yolo by entrypoint)
	if cfg.GitConfig {
		started = time.Now()
		home, err := hostHomeDir()
		if err != nil {
			return nil, nil, err
		}
		gitConfigFile := filepath.Join(home, ".gitconfig")
		if _, err := os.Stat(gitConfigFile); err == nil {
			if appleContainer {
				appleContainerFiles[gitConfigFile] = "git/.gitconfig"
			} else {
				args = append(args, "-v", gitConfigFile+":/host-git/.gitconfig:ro")
			}
		}
		traceDuration("host: mount git config", started)
	}

	// Mount global agent instruction files from host to staging area (copied by entrypoint)
	// These are the global/user-level instruction files, not project-level ones
	if cfg.CopyAgentInstructions {
		started = time.Now()
		home, err := hostHomeDir()
		if err != nil {
			return nil, nil, err
		}
		// Claude: ~/.claude/CLAUDE.md
		claudeMd := filepath.Join(home, ".claude", "CLAUDE.md")
		if _, err := os.Stat(claudeMd); err == nil {
			if appleContainer {
				appleContainerFiles[claudeMd] = "agent-instructions/claude/CLAUDE.md"
			} else {
				args = append(args, "-v", claudeMd+":/host-agent-instructions/claude/CLAUDE.md:ro")
			}
		}
		// Claude: ~/.claude/skills/ directory
		claudeSkills := filepath.Join(home, ".claude", "skills")
		if info, err := os.Stat(claudeSkills); err == nil && info.IsDir() {
			mountSrc := claudeSkills
			if dirContainsSymlinks(claudeSkills) {
				staged, err := stageDirResolvingSymlinks(claudeSkills)
				if err != nil {
					warn("Failed to resolve symlinks in %s: %s", claudeSkills, err)
				} else {
					mountSrc = staged
					cleanupPaths = append(cleanupPaths, staged)
				}
			}
			args = append(args, "-v", mountSrc+":/host-agent-instructions/claude/skills:ro")
		}
		// Gemini: ~/.gemini/GEMINI.md
		geminiMd := filepath.Join(home, ".gemini", "GEMINI.md")
		if _, err := os.Stat(geminiMd); err == nil {
			if appleContainer {
				appleContainerFiles[geminiMd] = "agent-instructions/gemini/GEMINI.md"
			} else {
				args = append(args, "-v", geminiMd+":/host-agent-instructions/gemini/GEMINI.md:ro")
			}
		}
		// Codex: ~/.codex/AGENTS.md
		codexMd := filepath.Join(home, ".codex", "AGENTS.md")
		if _, err := os.Stat(codexMd); err == nil {
			if appleContainer {
				appleContainerFiles[codexMd] = "agent-instructions/codex/AGENTS.md"
			} else {
				args = append(args, "-v", codexMd+":/host-agent-instructions/codex/AGENTS.md:ro")
			}
		}
		// Codex: ~/.codex/skills/ directory
		codexSkills := filepath.Join(home, ".codex", "skills")
		if info, err := os.Stat(codexSkills); err == nil && info.IsDir() {
			mountSrc := codexSkills
			if dirContainsSymlinks(codexSkills) {
				staged, err := stageDirResolvingSymlinks(codexSkills)
				if err != nil {
					warn("Failed to resolve symlinks in %s: %s", codexSkills, err)
				} else {
					mountSrc = staged
					cleanupPaths = append(cleanupPaths, staged)
				}
			}
			args = append(args, "-v", mountSrc+":/host-agent-instructions/codex/skills:ro")
		}
		// Kimi Code: ~/.kimi-code/AGENTS.md
		kimiMd := filepath.Join(home, ".kimi-code", "AGENTS.md")
		if _, err := os.Stat(kimiMd); err == nil {
			if appleContainer {
				appleContainerFiles[kimiMd] = "agent-instructions/kimi/AGENTS.md"
			} else {
				args = append(args, "-v", kimiMd+":/host-agent-instructions/kimi/AGENTS.md:ro")
			}
		}
		// Kimi Code: ~/.kimi-code/skills/ directory
		kimiSkills := filepath.Join(home, ".kimi-code", "skills")
		if info, err := os.Stat(kimiSkills); err == nil && info.IsDir() {
			mountSrc := kimiSkills
			if dirContainsSymlinks(kimiSkills) {
				staged, err := stageDirResolvingSymlinks(kimiSkills)
				if err != nil {
					warn("Failed to resolve symlinks in %s: %s", kimiSkills, err)
				} else {
					mountSrc = staged
					cleanupPaths = append(cleanupPaths, staged)
				}
			}
			args = append(args, "-v", mountSrc+":/host-agent-instructions/kimi/skills:ro")
		}
		// Pi: ~/.pi/agent/AGENTS.md
		piMd := filepath.Join(home, ".pi", "agent", "AGENTS.md")
		if _, err := os.Stat(piMd); err == nil {
			if appleContainer {
				appleContainerFiles[piMd] = "agent-instructions/pi/AGENTS.md"
			} else {
				args = append(args, "-v", piMd+":/host-agent-instructions/pi/AGENTS.md:ro")
			}
		}
		// Pi: ~/.pi/agent/skills/ directory
		piSkills := filepath.Join(home, ".pi", "agent", "skills")
		if info, err := os.Stat(piSkills); err == nil && info.IsDir() {
			mountSrc := piSkills
			if dirContainsSymlinks(piSkills) {
				staged, err := stageDirResolvingSymlinks(piSkills)
				if err != nil {
					warn("Failed to resolve symlinks in %s: %s", piSkills, err)
				} else {
					mountSrc = staged
					cleanupPaths = append(cleanupPaths, staged)
				}
			}
			args = append(args, "-v", mountSrc+":/host-agent-instructions/pi/skills:ro")
		}
		// Copilot: ~/.copilot/agents/ directory (this is already a directory, works with Apple container)
		copilotAgents := filepath.Join(home, ".copilot", "agents")
		if info, err := os.Stat(copilotAgents); err == nil && info.IsDir() {
			mountSrc := copilotAgents
			if dirContainsSymlinks(copilotAgents) {
				staged, err := stageDirResolvingSymlinks(copilotAgents)
				if err != nil {
					warn("Failed to resolve symlinks in %s: %s", copilotAgents, err)
				} else {
					mountSrc = staged
					cleanupPaths = append(cleanupPaths, staged)
				}
			}
			args = append(args, "-v", mountSrc+":/host-agent-instructions/copilot/agents:ro")
		}
		traceDuration("host: mount agent instructions", started)
	}

	// For Apple container: create temp dir with collected files and mount it
	if appleContainer && len(appleContainerFiles) > 0 {
		tmpDir, err := prepareFileMountDir(appleContainerFiles)
		if err != nil {
			return nil, nil, err
		}
		cleanupPaths = append(cleanupPaths, tmpDir)
		// Mount the temp dir; entrypoint will need to handle the different paths
		args = append(args, "-v", tmpDir+":/host-files:ro")
		args = append(args, "-e", "YOLOBOX_HOST_FILES=/host-files")
	}

	// Extra mounts
	for _, mount := range cfg.Mounts {
		resolved, err := resolveMount(mount, absProject)
		if err != nil {
			return nil, nil, err
		}
		args = append(args, "-v", resolved)
	}

	// Resource & security controls
	args = appendRunFlag(args, "cpus", cfg.CPUs)
	args = appendRunFlag(args, "memory", cfg.Memory)
	args = appendRunFlag(args, "shm-size", cfg.ShmSize)
	args = appendRunFlag(args, "gpus", cfg.GPUs)
	for _, d := range cfg.Devices {
		args = append(args, "--device", d)
	}
	for _, c := range cfg.CapAdd {
		args = append(args, "--cap-add", c)
	}
	for _, c := range cfg.CapDrop {
		args = append(args, "--cap-drop", c)
	}

	// SSH agent forwarding
	if cfg.SSHAgent {
		started = time.Now()
		if appleContainer {
			// Apple container uses --ssh flag instead of socket mounts
			args = append(args, "--ssh")
		} else {
			runtimePath, err := resolveRuntime(cfg.Runtime)
			if err != nil {
				return nil, nil, err
			}
			sock, err := findSSHAgentSocket(runtimePath)
			if err != nil {
				return nil, nil, err
			}
			args = append(args, "-v", sock+":/ssh-agent")
			args = append(args, "-e", "SSH_AUTH_SOCK=/ssh-agent")
		}
		traceDuration("host: configure SSH agent", started)
	}

	// Docker socket forwarding
	if cfg.Docker {
		started = time.Now()
		sock, err := findDockerSocket()
		traceDuration("host: configure Docker socket", started)
		if err != nil {
			return nil, nil, err
		}
		args = append(args, "-v", sock+":/var/run/docker.sock")
		// Default to yolobox-net if no explicit network is set
		if cfg.Network == "" {
			cfg.Network = "yolobox-net"
		}
		args = append(args, "-e", "YOLOBOX_NETWORK="+cfg.Network)
	}

	// Network configuration
	if cfg.Pod != "" {
		args = append(args, "--pod", cfg.Pod)
	} else {
		if cfg.NoNetwork {
			args = append(args, "--network", "none")
		} else if cfg.Network != "" {
			args = append(args, "--network", cfg.Network)
		}
	}

	started = time.Now()
	contextPayload, err := encodeContextManifest(cfg, containerWorkingDir, command, interactive, autoPassthroughEnvKeys, ghTokenForwarded)
	traceDuration("host: encode context manifest", started)
	if err != nil {
		return nil, nil, err
	}
	args = append(args, "-e", yoloboxContextPayloadEnv+"="+contextPayload)
	args = append(args, "-e", "YOLOBOX_CONTEXT_FILE="+yoloboxContextFile)
	if instructionsPayload != "" {
		args = append(args, "-e", "YOLOBOX_SESSION_INSTRUCTIONS_B64="+instructionsPayload)
	}

	if len(cfg.RuntimeArgs) > 0 {
		// The effective platform is already emitted, normalized, above; a raw
		// --platform here would override it (last flag wins).
		args = append(args, stripPlatformFromRuntimeArgs(cfg.RuntimeArgs)...)
	}
	for _, env := range cfg.gitLabEnv {
		args = append(args, "-e", env)
	}
	if cfg.scratchLogin != "" {
		args = append(args, "-e", scratchLoginEnv)
	}

	args = append(args, cfg.Image)
	if instructionsPayload != "" {
		args = append(args, "yolobox-session-instructions")
	}
	args = append(args, command...)
	return args, cleanupPaths, nil
}

func resolveMount(mount string, projectDir string) (string, error) {
	parts := strings.SplitN(mount, ":", 3)
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid mount %q; expected src:dst", mount)
	}
	src := parts[0]
	dst := parts[1]
	var opts string
	if len(parts) == 3 {
		opts = parts[2]
	}

	resolved, err := resolvePath(src, projectDir)
	if err != nil {
		return "", err
	}
	if opts != "" {
		return fmt.Sprintf("%s:%s:%s", resolved, dst, opts), nil
	}
	return fmt.Sprintf("%s:%s", resolved, dst), nil
}

func resolvePath(path string, projectDir string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("empty path")
	}
	if strings.HasPrefix(path, "~") {
		home, err := hostHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			path = home
		} else if strings.HasPrefix(path, "~/") {
			path = filepath.Join(home, path[2:])
		}
	}
	if strings.HasPrefix(path, ".") || strings.HasPrefix(path, "/") {
		if !filepath.IsAbs(path) {
			path = filepath.Join(projectDir, path)
		}
		return filepath.Clean(path), nil
	}
	return path, nil
}

func resolvedRuntimeName(name string) string {
	if name == "" {
		return "auto"
	}
	if name == "colima" {
		return "docker"
	}
	return name
}

func parseCommaSeparatedValues(input string) []string {
	parts := strings.Split(input, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		values = append(values, part)
	}
	return values
}

func resolveRuntime(name string) (string, error) {
	if name == "" {
		if path, err := exec.LookPath("docker"); err == nil && !isWindowsDockerStub(path) {
			return path, nil
		}
		if path, err := exec.LookPath("podman"); err == nil {
			return path, nil
		}
		if path, err := exec.LookPath("container"); err == nil {
			return path, nil
		}
		return "", fmt.Errorf("no container runtime found. Install docker, podman, or Apple container and try again")
	}
	if name == "colima" {
		name = "docker"
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("runtime %q not found in PATH", name)
	}
	return path, nil
}

func execRuntime(runtime string, args []string, env ...string) error {
	runtimePath, err := resolveRuntime(runtime)
	if err != nil {
		return err
	}
	return execCommand(runtimePath, args, env...)
}

// getGhToken extracts the GitHub CLI token from the host's credential store
// Returns empty string if gh is not installed or not logged in
func getGhToken() string {
	cmd := exec.Command("gh", "auth", "token")
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

// getClaudeCredentials extracts Claude Code OAuth credentials from macOS Keychain
// Returns empty string on non-macOS or if not logged in
func getClaudeCredentials() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	cmd := exec.Command("security", "find-generic-password", "-s", "Claude Code-credentials", "-w")
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

// preprocessClaudeConfig reads ~/.claude.json, removes installMethod (which is
// host-specific and causes issues in the container), and writes to a temp file.
// Returns the temp file path, or empty string on error.
func preprocessClaudeConfig(srcPath string) string {
	return preprocessClaudeConfigForContainer(srcPath, false)
}

func preprocessClaudeConfigWithoutAuth(srcPath string) string {
	return preprocessClaudeConfigForContainer(srcPath, true)
}

func preprocessClaudeConfigForContainer(srcPath string, stripAuth bool) string {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return ""
	}

	var config map[string]interface{}
	if err := json.Unmarshal(data, &config); err != nil {
		return ""
	}

	// Remove installMethod - let Claude detect it fresh in the container
	// The host's installMethod (e.g., "native") doesn't apply inside the container
	delete(config, "installMethod")
	if stripAuth {
		delete(config, "oauthAccount")
		delete(config, "userID")
	}

	processed, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return ""
	}

	// Write to unique temp file in ~/.yolobox/tmp/ (unique per invocation to
	// avoid conflicts when multiple yolobox instances run concurrently)
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	tmpDir := filepath.Join(home, ".yolobox", "tmp")
	if err := os.MkdirAll(tmpDir, 0700); err != nil {
		return ""
	}
	f, err := os.CreateTemp(tmpDir, "claude-config-*.json")
	if err != nil {
		return ""
	}

	if _, err := f.Write(processed); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return ""
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return ""
	}

	return f.Name()
}

// detectTimezone returns the host's IANA timezone (e.g., "America/New_York").
// Returns empty string if detection fails.
func detectTimezone() string {
	// Check TZ env var first
	if tz := os.Getenv("TZ"); tz != "" {
		return tz
	}

	// Try reading /etc/localtime symlink (works on macOS and Linux)
	target, err := os.Readlink("/etc/localtime")
	if err != nil {
		return ""
	}

	// Extract timezone from path like /var/db/timezone/zoneinfo/America/New_York
	// or /usr/share/zoneinfo/America/New_York
	const marker = "zoneinfo/"
	if idx := strings.LastIndex(target, marker); idx != -1 {
		return target[idx+len(marker):]
	}

	return ""
}

// checkDockerMemory warns if Docker has less than 4GB RAM available
func checkDockerMemory(runtime string) {
	runtimePath, err := resolveRuntime(runtime)
	if err != nil {
		return
	}

	// Skip memory check for Apple container (uses native VM with dynamic memory)
	if strings.HasSuffix(runtimePath, "/container") {
		return
	}

	cmd := exec.Command(runtimePath, "info", "--format", "{{.MemTotal}}")
	output, err := cmd.Output()
	if err != nil {
		return
	}

	memBytes, err := strconv.ParseInt(strings.TrimSpace(string(output)), 10, 64)
	if err != nil {
		return
	}

	memGB := float64(memBytes) / (1024 * 1024 * 1024)
	if memGB < 3.5 {
		warn("Docker has only %.1fGB RAM. Claude Code may get OOM killed.", memGB)
		warn("Increase Docker/Colima memory to 4GB+ for best results.")
	}
}

// Output helpers with colors
func success(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, colorGreen+"✓ "+colorReset+format+"\n", args...)
}

func info(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, colorBlue+"→ "+colorReset+format+"\n", args...)
}

func warn(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, colorYellow+"⚠ "+colorReset+format+"\n", args...)
}

func errorf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, colorRed+"✗ "+colorReset+format+"\n", args...)
}
