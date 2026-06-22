package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/Elsayed91/yara/internal/config"
	"github.com/Elsayed91/yara/internal/version"
)

// ParseResult holds the result of parsing command-line arguments.
type ParseResult struct {
	Options     config.RuntimeOptions
	Task        string
	InitMode    bool
	ShowConfig  bool
	AddRule     string
	CleanAll    bool
	CleanTarget string
	ServerPort  int
	NoUI        bool
}

// CreateCommand creates the root Cobra command with all flags.
// Mirrors createProgram() from cli/src/cli/args.ts.
func CreateCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "yara [task]",
		Short: "Autonomous AI coding loop, powered by Claude Code",
		Long: `Autonomous AI coding loop, powered by Claude Code.

Arguments:
  task    Single task to execute (brownfield mode)`,
		Version: version.VERSION,
		// Don't show usage on errors
		SilenceUsage: true,
		// We'll handle errors ourselves
		SilenceErrors: true,
		// Disable automatic version flag behavior - we'll handle it in ParseArgs
		DisableFlagParsing: false,
	}

	// Customize version template to match TypeScript format exactly
	cmd.SetVersionTemplate("{{.Version}}\n")

	// Single positional argument: task (optional), or subcommand + arg
	cmd.Args = cobra.ArbitraryArgs

	// Define all flags matching the TypeScript implementation exactly
	cmd.Flags().Bool("init", false, "Initialize .yara/ configuration")
	cmd.Flags().Bool("config", false, "Show current configuration")
	cmd.Flags().String("add-rule", "", "Add a rule to config")
	cmd.Flags().Bool("claude", false, "Use Claude Code (default)")
	// Demoted engines: registered + still wired, but hidden from help and
	// rejected at selection (see engine.CheckEngineEnabled). Unhide to re-add.
	cmd.Flags().Bool("ccs", false, "Use Claude Code via CCS (work profile)")
	cmd.Flags().Bool("opencode", false, "Use OpenCode")
	cmd.Flags().Bool("cursor", false, "Use Cursor Agent")
	cmd.Flags().Bool("codex", false, "Use Codex")
	cmd.Flags().Bool("qwen", false, "Use Qwen-Code")
	cmd.Flags().Bool("droid", false, "Use Factory Droid")
	cmd.Flags().Bool("copilot", false, "Use GitHub Copilot")
	cmd.Flags().Bool("gemini", false, "Use Gemini CLI")
	for _, name := range []string{"ccs", "opencode", "cursor", "codex", "qwen", "droid", "copilot", "gemini"} {
		_ = cmd.Flags().MarkHidden(name)
	}
	cmd.Flags().Bool("dry-run", false, "Show what would be done without executing")
	cmd.Flags().String("max-iterations", "0", "Maximum iterations (0 = unlimited)")
	cmd.Flags().String("max-retries", "3", "Maximum retries per task")
	cmd.Flags().String("retry-delay", "5", "Delay between retries in seconds")
	cmd.Flags().Bool("quota-wait", true, "Wait indefinitely on provider quota/rate-limit errors (bypasses --max-retries for quota errors only). Pass --quota-wait=false to disable.")
	cmd.Flags().String("quota-check-interval", "1800", "Seconds between quota-wait retries (default: 1800 = 30 minutes)")
	cmd.Flags().Bool("parallel", false, "Run tasks in parallel using worktrees")
	cmd.Flags().Bool("all", false, "Remove all worktrees (for clean-worktrees command)")
	cmd.Flags().String("max-parallel", "3", "Maximum parallel agents")
	cmd.Flags().Bool("worktree", false, "Run sequential tasks in an isolated git worktree")
	cmd.Flags().Bool("branch-per-task", false, "Create a branch for each task")
	cmd.Flags().String("base-branch", "", "Base branch for PRs")
	cmd.Flags().Bool("create-pr", false, "Create pull request after each task")
	cmd.Flags().Bool("draft-pr", false, "Create PRs as draft")
	cmd.Flags().String("tasks", "", "Task file (auto-detects format from extension: .md, .yaml, .json)")
	cmd.Flags().String("github", "", "GitHub repo for issues (owner/repo)")
	cmd.Flags().String("github-label", "", "Filter GitHub issues by label")
	cmd.Flags().String("sync-issue", "", "Sync PRD file to GitHub issue body on each iteration")
	cmd.Flags().Bool("no-commit", false, "Don't auto-commit changes")
	cmd.Flags().Bool("browser", false, "Enable browser automation (agent-browser)")
	cmd.Flags().Bool("no-browser", false, "Disable browser automation")
	cmd.Flags().String("model", "", "Override default model for the engine")
	cmd.Flags().Bool("sonnet", false, "Shortcut for --claude --model sonnet")
	cmd.Flags().Bool("no-merge", false, "Skip automatic branch merging after parallel execution")
	cmd.Flags().BoolP("verbose", "v", false, "Verbose output")
	cmd.Flags().Int("port", 0, "Dashboard server port (default 9876)")
	cmd.Flags().String("max-cost", "", "Max session cost in USD (hard stop)")
	cmd.Flags().String("max-cost-task", "", "Max cost per task in USD (hard stop)")
	cmd.Flags().String("max-tokens-in", "", "Max input tokens per session")
	cmd.Flags().String("max-tokens-out", "", "Max output tokens per session")
	cmd.Flags().Bool("no-ui", false, "Don't auto-start the dashboard server")

	return cmd
}

// ParseArgs parses command-line arguments into RuntimeOptions.
// Mirrors parseArgs() from cli/src/cli/args.ts.
func ParseArgs(args []string) (*ParseResult, error) {
	// Find the -- separator and extract engine-specific arguments
	separatorIndex := -1
	for i, arg := range args {
		if arg == "--" {
			separatorIndex = i
			break
		}
	}

	var engineArgs []string
	yarArgs := args
	if separatorIndex != -1 {
		engineArgs = args[separatorIndex+1:]
		yarArgs = args[:separatorIndex]
	}

	cmd := CreateCommand()
	cmd.SetArgs(yarArgs)

	// Check for --version or --help before parsing to handle them specially
	for _, arg := range yarArgs {
		if arg == "--version" {
			// stdout (not cobra's cmd.Printf, which writes to stderr) so that
			// `v=$(yara --version)` and the installer's success message work.
			_, _ = fmt.Fprintln(os.Stdout, cmd.Version)
			os.Exit(0)
		}
		if arg == "--help" || arg == "-h" {
			// Print usage information matching TypeScript format
			_, _ = fmt.Fprintln(os.Stdout, "Usage: yara [options] [task]")
			_, _ = fmt.Fprintln(os.Stdout, "")
			_, _ = fmt.Fprintln(os.Stdout, cmd.Long)
			_, _ = fmt.Fprintln(os.Stdout, "")
			_, _ = fmt.Fprintln(os.Stdout, "Options:")
			_, _ = fmt.Fprintln(os.Stdout, "  -V, --version             output the version number")
			cmd.Flags().VisitAll(func(flag *pflag.Flag) {
				if flag.Hidden {
					return
				}
				flagUsage := fmt.Sprintf("  --%s", flag.Name)
				if flag.Shorthand != "" && flag.Shorthand != "v" {
					flagUsage = fmt.Sprintf("  -%s, --%s", flag.Shorthand, flag.Name)
				}
				if flag.Value.Type() != "bool" {
					flagUsage += fmt.Sprintf(" <%s>", flag.Value.Type())
				}
				// Pad to column 30
				for len(flagUsage) < 30 {
					flagUsage += " "
				}
				flagUsage += flag.Usage
				if flag.DefValue != "" && flag.DefValue != "false" && flag.DefValue != "0" {
					flagUsage += fmt.Sprintf(" (default: \"%s\")", flag.DefValue)
				}
				_, _ = fmt.Fprintln(os.Stdout, flagUsage)
			})
			_, _ = fmt.Fprintln(os.Stdout, "  -h, --help                display help for command")
			os.Exit(0)
		}
	}

	// Parse the flags only (don't execute RunE)
	if err := cmd.ParseFlags(yarArgs); err != nil {
		return nil, err
	}

	flags := cmd.Flags()

	// Get the task argument (if provided) - extract from remaining args after flags
	remainingArgs := flags.Args()
	task := ""
	if len(remainingArgs) > 0 {
		task = strings.TrimSpace(remainingArgs[0])
	}

	// For clean-worktrees: second positional arg is the target worktree
	cleanTarget := ""
	if task == "clean-worktrees" && len(remainingArgs) > 1 {
		cleanTarget = remainingArgs[1]
	}
	cleanAll := getFlagBool(flags, "all")

	// Determine AI engine (--sonnet implies --claude)
	aiEngine := "claude"
	if sonnet, _ := flags.GetBool("sonnet"); sonnet {
		aiEngine = "claude"
	} else if ccs, _ := flags.GetBool("ccs"); ccs {
		aiEngine = "ccs-claude"
	} else if opencode, _ := flags.GetBool("opencode"); opencode {
		aiEngine = "opencode"
	} else if cursor, _ := flags.GetBool("cursor"); cursor {
		aiEngine = "cursor"
	} else if codex, _ := flags.GetBool("codex"); codex {
		aiEngine = "codex"
	} else if qwen, _ := flags.GetBool("qwen"); qwen {
		aiEngine = "qwen"
	} else if droid, _ := flags.GetBool("droid"); droid {
		aiEngine = "droid"
	} else if copilot, _ := flags.GetBool("copilot"); copilot {
		aiEngine = "copilot"
	} else if gemini, _ := flags.GetBool("gemini"); gemini {
		aiEngine = "gemini"
	}

	// Determine model override (--sonnet is shortcut for --model sonnet)
	var modelOverride *string
	if sonnet, _ := flags.GetBool("sonnet"); sonnet {
		s := "sonnet"
		modelOverride = &s
	} else if model, _ := flags.GetString("model"); model != "" {
		modelOverride = &model
	}

	// Get task file flags
	tasksFlag, _ := flags.GetString("tasks")
	taskFile := tasksFlag
	taskIsFolder := false

	if taskFile != "" {
		if stat, err := os.Stat(taskFile); err == nil && stat.IsDir() {
			taskIsFolder = true
		}
	}

	// Parse integer flags
	maxIterationsStr, _ := flags.GetString("max-iterations")
	maxIterations, _ := strconv.Atoi(maxIterationsStr)
	if maxIterations < 0 {
		maxIterations = 0 // negative means unlimited, same as 0
	}

	maxRetriesStr, _ := flags.GetString("max-retries")
	maxRetries, _ := strconv.Atoi(maxRetriesStr)
	if maxRetries <= 0 {
		maxRetries = 3
	}

	maxRetryDelayStr, _ := flags.GetString("retry-delay")
	retryDelay, _ := strconv.Atoi(maxRetryDelayStr)
	if retryDelay <= 0 {
		retryDelay = 5
	}

	quotaWait, _ := flags.GetBool("quota-wait")
	quotaCheckIntervalStr, _ := flags.GetString("quota-check-interval")
	quotaCheckInterval, _ := strconv.ParseFloat(quotaCheckIntervalStr, 64)
	if quotaCheckInterval <= 0 {
		quotaCheckInterval = 1800 // 30 minutes
	}

	maxParallelStr, _ := flags.GetString("max-parallel")
	maxParallel, _ := strconv.Atoi(maxParallelStr)
	if maxParallel < 0 {
		maxParallel = 0 // let run.go handle 0 → sequential fallback
	}

	// Parse syncIssue
	var syncIssue *int
	syncIssueStr, _ := flags.GetString("sync-issue")
	if syncIssueStr != "" {
		if val, err := strconv.Atoi(syncIssueStr); err == nil && val > 0 {
			syncIssue = &val
		}
	}

	// Handle --no-commit (opts.commit !== false)
	noCommit, _ := flags.GetBool("no-commit")
	autoCommit := !noCommit

	// Handle browser flags
	browser, _ := flags.GetBool("browser")
	noBrowser, _ := flags.GetBool("no-browser")
	browserEnabled := config.BrowserModeAuto
	if browser {
		browserEnabled = config.BrowserModeTrue
	} else if noBrowser {
		browserEnabled = config.BrowserModeFalse
	}

	// Handle --no-merge (opts.merge === false)
	noMerge, _ := flags.GetBool("no-merge")
	var skipMerge *bool
	if noMerge {
		b := true
		skipMerge = &b
	}

	// Parse cost limit flags
	var costLimits config.CostLimits
	if s, _ := flags.GetString("max-cost"); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
			costLimits.MaxCostPerSession = &v
		}
	}
	if s, _ := flags.GetString("max-cost-task"); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
			costLimits.MaxCostPerTask = &v
		}
	}
	if s, _ := flags.GetString("max-tokens-in"); s != "" {
		if v, err := strconv.Atoi(s); err == nil && v > 0 {
			costLimits.MaxTokensIn = &v
		}
	}
	if s, _ := flags.GetString("max-tokens-out"); s != "" {
		if v, err := strconv.Atoi(s); err == nil && v > 0 {
			costLimits.MaxTokensOut = &v
		}
	}

	// Build ChangedFlags map for flags where default-value detection is ambiguous.
	changedFlags := make(map[string]bool)
	for _, name := range []string{
		"claude", "ccs", "opencode", "cursor", "codex", "qwen", "droid", "copilot", "gemini", "sonnet",
		"max-parallel", "max-retries", "retry-delay",
		"quota-wait", "quota-check-interval",
	} {
		if flags.Changed(name) {
			changedFlags[name] = true
		}
	}

	// Build RuntimeOptions
	options := config.RuntimeOptions{
		AIEngine:           aiEngine,
		DryRun:             getFlagBool(flags, "dry-run"),
		MaxIterations:      maxIterations,
		MaxRetries:         maxRetries,
		RetryDelay:         retryDelay,
		QuotaWait:          quotaWait,
		QuotaCheckInterval: quotaCheckInterval,
		Verbose:            getFlagBool(flags, "verbose"),
		Worktree:           getFlagBool(flags, "worktree"),
		BranchPerTask:      getFlagBool(flags, "branch-per-task"),
		BaseBranch:         getFlagString(flags, "base-branch"),
		CreatePR:           getFlagBool(flags, "create-pr"),
		DraftPR:            getFlagBool(flags, "draft-pr"),
		Parallel:           getFlagBool(flags, "parallel"),
		MaxParallel:        maxParallel,
		TaskFile:           taskFile,
		TaskIsFolder:       taskIsFolder,
		GitHubRepo:         getFlagString(flags, "github"),
		GitHubLabel:        getFlagString(flags, "github-label"),
		SyncIssue:          syncIssue,
		AutoCommit:         autoCommit,
		BrowserEnabled:     browserEnabled,
		ModelOverride:      modelOverride,
		SkipMerge:          skipMerge,
		EngineArgs:         engineArgs,
		CostLimits:         costLimits,
		ChangedFlags:       changedFlags,
	}

	serverPort, _ := flags.GetInt("port")

	return &ParseResult{
		Options:     options,
		Task:        task,
		InitMode:    getFlagBool(flags, "init"),
		ShowConfig:  getFlagBool(flags, "config"),
		AddRule:     getFlagString(flags, "add-rule"),
		CleanAll:    cleanAll,
		CleanTarget: cleanTarget,
		ServerPort:  serverPort,
		NoUI:        getFlagBool(flags, "no-ui"),
	}, nil
}

// PrintVersion prints the version information.
// Mirrors printVersion() from cli/src/cli/args.ts.
func PrintVersion() {
	println("yara v" + version.VERSION)
}

// PrintHelp prints the help message.
// Mirrors printHelp() from cli/src/cli/args.ts.
func PrintHelp() {
	cmd := CreateCommand()
	_ = cmd.Help()
}

// Helper functions to safely get flag values
func getFlagBool(flags *pflag.FlagSet, name string) bool {
	val, _ := flags.GetBool(name)
	return val
}

func getFlagString(flags *pflag.FlagSet, name string) string {
	val, _ := flags.GetString(name)
	return val
}
