package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

// initCmd returns the cobra command for `issues init`.
func initCmd() *cobra.Command {
	var (
		flagServer      string
		flagProject     string
		flagBaseBranch  string
		flagWorktreeDir string
		flagForce       bool
	)

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize issue tracking for this repo",
		Long: `Set up .issues/config.yaml and update .gitignore for this repository.

Interactive by default. For non-interactive use (scripts, AI agents),
pass --server and --project:

  issues init --server http://localhost:4747 --project myapp
  issues init --server http://host:4747 --project foo --base-branch main -f`,
		RunE: func(_ *cobra.Command, _ []string) error {
			nonInteractive := flagServer != "" && flagProject != ""
			if nonInteractive {
				return runInitHeadless(flagServer, flagProject, flagBaseBranch, flagWorktreeDir, flagForce)
			}
			return runInitInteractive(flagServer, flagProject, flagBaseBranch, flagWorktreeDir, flagForce)
		},
	}

	cmd.Flags().StringVar(&flagServer, "server", "", "server URL (non-interactive)")
	cmd.Flags().StringVar(&flagProject, "project", "", "project name (non-interactive)")
	cmd.Flags().StringVar(&flagBaseBranch, "base-branch", "", "base branch (default: master)")
	cmd.Flags().StringVar(&flagWorktreeDir, "worktree-dir", "", "worktree directory (default: sibling of repo)")
	cmd.Flags().BoolVarP(&flagForce, "force", "f", false, "overwrite existing config")

	return cmd
}

// --- styles ---

var (
	initSuccess = lipgloss.NewStyle().Foreground(lipgloss.Color("#98c379")).Bold(true)
	initDim     = lipgloss.NewStyle().Foreground(lipgloss.Color("#5c6370"))
	initCyan    = lipgloss.NewStyle().Foreground(lipgloss.Color("#56b6c2")).Bold(true)
	initWarn    = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffbd2e"))
)

// --- Non-interactive (headless) init ---

func runInitHeadless(serverURL, project, baseBranch, worktreeDir string, force bool) error {
	if baseBranch == "" {
		baseBranch = "master"
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}

	configPath := filepath.Join(cwd, ".issues", "config.yaml")
	if !force {
		if _, err := os.Stat(configPath); err == nil {
			return fmt.Errorf(".issues/config.yaml already exists (use -f to overwrite)")
		}
	}

	if err := writeConfig(cwd, serverURL, project, baseBranch, worktreeDir); err != nil {
		return err
	}
	fmt.Println(initSuccess.Render("✓") + " Wrote " + initCyan.Render(".issues/config.yaml"))

	gitignorePath := filepath.Join(cwd, ".gitignore")
	for _, entry := range []string{".issue", ".issues/config.yaml"} {
		if _, err := ensureGitignore(gitignorePath, entry); err != nil {
			fmt.Println(initWarn.Render("! Could not update .gitignore: " + err.Error()))
		}
	}

	if err := ensureWorkflowMD(filepath.Join(cwd, ".issues", "workflow.md")); err != nil {
		fmt.Println(initWarn.Render("! Could not write .issues/workflow.md: " + err.Error()))
	} else {
		fmt.Println(initSuccess.Render("✓") + " Wrote " + initCyan.Render(".issues/workflow.md"))
	}

	// --- Update AGENTS.md ---
	agentsUpdated, err := ensureAgentsMD(filepath.Join(cwd, "AGENTS.md"), serverURL, project)
	switch {
	case err != nil:
		fmt.Println(initWarn.Render("! Could not update AGENTS.md: " + err.Error()))
	case agentsUpdated:
		fmt.Println(initSuccess.Render("✓") + " Updated " + initCyan.Render("AGENTS.md") + " with issue tracking instructions")
	default:
		fmt.Println(initDim.Render("- AGENTS.md already has issue tracking section"))
	}

	serverOK := testServer(serverURL)
	if serverOK {
		fmt.Println(initSuccess.Render("✓") + " Server reachable at " + initDim.Render(serverURL))
	} else {
		fmt.Println(initWarn.Render("! Server unreachable at " + serverURL))
	}

	return nil
}

// --- Interactive (TUI) init ---

func runInitInteractive(flagServer, flagProject, flagBaseBranch, flagWorktreeDir string, force bool) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}

	configPath := filepath.Join(cwd, ".issues", "config.yaml")

	// Check for existing config.
	if _, err := os.Stat(configPath); err == nil && !force {
		var overwrite bool
		err := huh.NewConfirm().
			Title("  .issues/config.yaml already exists. Overwrite?").
			Affirmative("Yes").
			Negative("No").
			Value(&overwrite).
			Run()
		if err != nil {
			return err
		}
		if !overwrite {
			fmt.Println(initDim.Render("Aborted."))
			return nil
		}
	}

	// Defaults — flags override if set.
	serverURL := "http://localhost:4747"
	if flagServer != "" {
		serverURL = flagServer
	}
	project := filepath.Base(cwd)
	if flagProject != "" {
		project = flagProject
	}
	baseBranch := "master"
	if flagBaseBranch != "" {
		baseBranch = flagBaseBranch
	}
	worktreeDir := ""
	if flagWorktreeDir != "" {
		worktreeDir = flagWorktreeDir
	}

	// --- TUI form ---
	err = huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Server URL").
				Description("Address of your issue-server").
				Placeholder("http://localhost:4747").
				Value(&serverURL).
				Validate(func(s string) error {
					if s == "" {
						return fmt.Errorf("server URL is required")
					}
					if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
						return fmt.Errorf("must start with http:// or https://")
					}
					return nil
				}),
			huh.NewInput().
				Title("Project name").
				Description("Identifies this repo's issues on the server").
				Placeholder(filepath.Base(cwd)).
				Value(&project).
				Validate(func(s string) error {
					if s == "" {
						return fmt.Errorf("project name is required")
					}
					return nil
				}),
			huh.NewInput().
				Title("Base branch").
				Description("Default branch for worktree operations").
				Placeholder("master").
				Value(&baseBranch),
			huh.NewInput().
				Title("Worktree directory").
				Description("Where to create worktrees (blank = sibling of repo)").
				Placeholder("(default: ../<repo>-<id>/)").
				Value(&worktreeDir),
		).Title("  Issue Tracker Setup"),
	).Run()
	if err != nil {
		return err
	}

	// --- Test server connectivity ---
	fmt.Print(initDim.Render("  Testing connection to " + serverURL + "... "))

	serverOK := testServer(serverURL)
	if serverOK {
		fmt.Println(initSuccess.Render("connected"))
	} else {
		fmt.Println(initWarn.Render("unreachable (config will be written anyway)"))
	}

	// --- Write config ---
	if err := writeConfig(cwd, serverURL, project, baseBranch, worktreeDir); err != nil {
		return err
	}
	fmt.Println(initSuccess.Render("  ✓") + " Wrote " + initCyan.Render(".issues/config.yaml"))

	// --- Update .gitignore ---
	gitignorePath := filepath.Join(cwd, ".gitignore")
	var gitignoreUpdated bool
	for _, entry := range []string{".issue", ".issues/config.yaml"} {
		updated, err := ensureGitignore(gitignorePath, entry)
		if err != nil {
			fmt.Println(initWarn.Render("  ! Could not update .gitignore: " + err.Error()))
		}
		if updated {
			gitignoreUpdated = true
		}
	}
	if gitignoreUpdated {
		fmt.Println(initSuccess.Render("  ✓") + " Updated " + initCyan.Render(".gitignore"))
	} else {
		fmt.Println(initDim.Render("  - .gitignore already up to date"))
	}

	// --- Write .issues/workflow.md ---
	if err := ensureWorkflowMD(filepath.Join(cwd, ".issues", "workflow.md")); err != nil {
		fmt.Println(initWarn.Render("  ! Could not write .issues/workflow.md: " + err.Error()))
	} else {
		fmt.Println(initSuccess.Render("  ✓") + " Wrote " + initCyan.Render(".issues/workflow.md"))
	}

	// --- Update AGENTS.md ---
	agentsUpdated, err := ensureAgentsMD(filepath.Join(cwd, "AGENTS.md"), serverURL, project)
	switch {
	case err != nil:
		fmt.Println(initWarn.Render("  ! Could not update AGENTS.md: " + err.Error()))
	case agentsUpdated:
		fmt.Println(initSuccess.Render("  ✓") + " Updated " + initCyan.Render("AGENTS.md") + " with issue tracking instructions")
	default:
		fmt.Println(initDim.Render("  - AGENTS.md already has issue tracking section"))
	}

	// --- Shell alias ---
	var installAlias bool
	err = huh.NewConfirm().
		Title("  Install shell alias i=issues?").
		Description("Adds alias to your shell RC file").
		Affirmative("Yes").
		Negative("No").
		Value(&installAlias).
		Run()
	if err != nil {
		return err
	}

	if installAlias {
		fmt.Println(installShellAlias())
	}

	// --- Shell completions ---
	var installCompletions bool
	err = huh.NewConfirm().
		Title("  Install shell completions?").
		Description("Enables tab-completion for issues commands").
		Affirmative("Yes").
		Negative("No").
		Value(&installCompletions).
		Run()
	if err != nil {
		return err
	}

	if installCompletions {
		fmt.Println(installShellCompletions())
	}

	// --- Summary ---
	fmt.Println()
	fmt.Println(initSuccess.Render("  ✓ Initialized issue tracking for ") + initCyan.Render(project))
	if serverOK {
		fmt.Println(initDim.Render("  Run 'issues list' to see your issues."))
	} else {
		fmt.Println(initDim.Render("  Start the server with 'issue-server start', then run 'issues list'."))
	}

	return nil
}

// --- Shared helpers ---

// writeConfig writes .issues/config.yaml.
func writeConfig(cwd, serverURL, project, baseBranch, worktreeDir string) error {
	configDir := filepath.Join(cwd, ".issues")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return fmt.Errorf("creating .issues directory: %w", err)
	}

	content := fmt.Sprintf("server: %s\nproject: %s\nbase_branch: %s\n", serverURL, project, baseBranch)
	if worktreeDir != "" {
		content += fmt.Sprintf("worktree_dir: %s\n", worktreeDir)
	}
	configPath := filepath.Join(configDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("writing config: %w", err)
	}
	return nil
}

// testServer checks if the server health endpoint responds.
func testServer(baseURL string) bool {
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get(baseURL + "/health")
	if err != nil {
		return false
	}
	resp.Body.Close() //nolint:errcheck
	return resp.StatusCode == http.StatusOK
}

// ensureGitignore adds an entry to .gitignore if not already present.
// Returns true if the file was modified.
func ensureGitignore(path, entry string) (bool, error) {
	content, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}

	lines := strings.Split(string(content), "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == entry {
			return false, nil
		}
	}

	var newContent string
	if len(content) == 0 {
		newContent = entry + "\n"
	} else {
		s := string(content)
		if !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		newContent = s + entry + "\n"
	}

	if err := os.WriteFile(path, []byte(newContent), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// --- AGENTS.md injection ---

const (
	agentsMarkerStart = "<!-- issues:start -->"
	agentsMarkerEnd   = "<!-- issues:end -->"
)

// issuesAgentsSection generates the markdown section injected into AGENTS.md.
func issuesAgentsSection(serverURL, project string) string {
	return agentsMarkerStart + `
## Issue Tracking

This project uses ` + "`issues`" + ` for issue tracking.
The server runs at ` + "`" + serverURL + "`" + `. Project: ` + "`" + project + "`" + `.

**Read ` + "`.issues/workflow.md`" + ` for the full workflow** (worktrees, branching, merge protocol).

### Quick reference

` + "```" + `sh
issues list                          # open issues (default)
issues show <id>                     # full detail
issues next                          # highest-priority ready issue
issues start <id>                    # create worktree + branch, set in_progress
issues done <id> --rm               # close + remove worktree and branch
issues context                       # session orientation (current issue + handoff)
issues create "title" -d "desc"      # create new issue
issues comment <id> "body"           # add a comment
issues doctor                        # check setup health
` + "```" + `

All commands support ` + "`--json`" + ` for machine-readable output.
` + agentsMarkerEnd
}

// ensureAgentsMD injects or updates the issues section in AGENTS.md using
// marker comments for idempotent updates. Returns true if the file was modified.
func ensureAgentsMD(path, serverURL, project string) (bool, error) {
	section := issuesAgentsSection(serverURL, project)

	content, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}

	s := string(content)

	// Case 1: markers exist — replace between them.
	startIdx := strings.Index(s, agentsMarkerStart)
	endIdx := strings.Index(s, agentsMarkerEnd)
	if startIdx >= 0 && endIdx >= 0 {
		endIdx += len(agentsMarkerEnd)
		existing := s[startIdx:endIdx]
		if existing == section {
			return false, nil // already up to date
		}
		newContent := s[:startIdx] + section + s[endIdx:]
		if err := os.WriteFile(path, []byte(newContent), 0o644); err != nil {
			return false, err
		}
		return true, nil
	}

	// Case 2: file exists but no markers — append.
	if len(content) > 0 {
		if !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		s += "\n" + section + "\n"
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			return false, err
		}
		return true, nil
	}

	// Case 3: no file — create with just the section.
	if err := os.WriteFile(path, []byte(section+"\n"), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// --- .issues/workflow.md ---

const workflowMDContent = `# Issue Workflow

This file describes the intended workflow for working on issues in this project.
It is tracked in git so all contributors and agents share the same process.

## Starting work

1. Run ` + "`issues next`" + ` to see the highest-priority ready issue, or pick one from ` + "`issues list`" + `.
2. Run ` + "`issues start <id>`" + ` — this creates a **git worktree** and branch, and sets the issue to in_progress.
3. **cd into the worktree directory** (printed by start). All work happens there, never on the base branch.
4. The worktree root contains a ` + "`.issue`" + ` file that links it to the issue ID.

## While working

- ` + "`issues current`" + ` — shows which issue the current worktree is for.
- ` + "`issues context`" + ` — full session orientation: current issue, latest handoff, and recent comments.
- Commit and test normally inside the worktree.

## Finishing work

1. Ensure all tests pass and code is clean.
2. Commit your changes on the issue branch (inside the worktree).
3. Switch to the base branch (in the main checkout) and merge: ` + "`git merge <branch>`" + `.
4. Run ` + "`issues done <id> --rm`" + ` — this closes the issue, removes the worktree, and deletes the branch.
5. Push the base branch to the remote.

## Lightweight alternative

For small fixes that don't need worktree isolation:

- ` + "`issues start <id> --no-worktree`" + ` — sets in_progress and records the branch, but no worktree.
- ` + "`issues claim <id>`" + ` — just sets in_progress, no branch or worktree.

## Handoffs

When stopping work mid-issue, leave a handoff for the next agent/session:

` + "```" + `sh
issues handoff <id> -d "what was done" -r "what remains" --decisions "key choices made"
` + "```" + `

The next agent runs ` + "`issues context`" + ` to pick up where you left off.

## Key rules

- **Never commit directly to the base branch** — always work in a worktree.
- One issue at a time. Finish or hand off before starting another.
- Use ` + "`issues comment <id> \"note\"`" + ` to leave notes for future reference.
`

// ensureWorkflowMD writes .issues/workflow.md if it does not already exist.
// It never overwrites — the file is meant to be customized per-project.
func ensureWorkflowMD(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil // already exists, don't overwrite
	}
	return os.WriteFile(path, []byte(workflowMDContent), 0o644)
}

// --- Shell integration helpers (interactive only) ---

func installShellAlias() string {
	shell := detectShell()
	rcFile := shellRCFile(shell)
	if rcFile == "" {
		return initWarn.Render("  ! Could not detect shell RC file. Add manually: alias i=issues")
	}

	aliasLine := "alias i=issues"

	content, err := os.ReadFile(rcFile)
	if err == nil && strings.Contains(string(content), aliasLine) {
		return initDim.Render("  - Alias already in " + rcFile)
	}

	f, err := os.OpenFile(rcFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return initWarn.Render("  ! Could not write to " + rcFile + ": " + err.Error())
	}
	defer f.Close() //nolint:errcheck

	_, err = f.WriteString("\n# issues CLI alias\n" + aliasLine + "\n")
	if err != nil {
		return initWarn.Render("  ! Failed to write alias: " + err.Error())
	}

	return initSuccess.Render("  ✓") + " Added " + initCyan.Render(aliasLine) + " to " + initDim.Render(rcFile)
}

func installShellCompletions() string {
	shell := detectShell()

	switch shell {
	case "bash":
		return installBashCompletions()
	case "zsh":
		return installZshCompletions()
	case "fish":
		return installFishCompletions()
	default:
		return initWarn.Render("  ! Unknown shell. Run 'issues completion --help' for manual setup.")
	}
}

func installBashCompletions() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return initWarn.Render("  ! Could not determine home directory")
	}

	dirs := []string{
		filepath.Join(home, ".local", "share", "bash-completion", "completions"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			continue
		}
		dest := filepath.Join(dir, "issues")
		if err := generateCompletionFile("bash", dest); err != nil {
			continue
		}
		aliasLine := "\ncomplete -o default -F __start_issues i\n"
		if err := appendToFile(dest, aliasLine); err != nil {
			return initWarn.Render("  ! Wrote completions but failed to add alias completion")
		}
		return initSuccess.Render("  ✓") + " Installed bash completions to " + initDim.Render(dest)
	}

	return initWarn.Render("  ! Could not install bash completions. Run 'issues completion bash > ~/.local/share/bash-completion/completions/issues'")
}

func installZshCompletions() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return initWarn.Render("  ! Could not determine home directory")
	}

	dir := filepath.Join(home, ".local", "share", "zsh", "site-functions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return initWarn.Render("  ! Could not create " + dir + ": " + err.Error())
	}

	dest := filepath.Join(dir, "_issues")
	if err := generateCompletionFile("zsh", dest); err != nil {
		return initWarn.Render("  ! " + err.Error())
	}

	rcFile := shellRCFile("zsh")
	advice := ""
	if rcFile != "" {
		content, err := os.ReadFile(rcFile)
		if err == nil && !strings.Contains(string(content), dir) {
			advice = "\n" + initDim.Render("    Add to "+rcFile+": fpath=("+dir+" $fpath)")
		}
	}

	return initSuccess.Render("  ✓") + " Installed zsh completions to " + initDim.Render(dest) + advice
}

func installFishCompletions() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return initWarn.Render("  ! Could not determine home directory")
	}

	dir := filepath.Join(home, ".config", "fish", "completions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return initWarn.Render("  ! Could not create " + dir)
	}

	dest := filepath.Join(dir, "issues.fish")
	if err := generateCompletionFile("fish", dest); err != nil {
		return initWarn.Render("  ! " + err.Error())
	}

	return initSuccess.Render("  ✓") + " Installed fish completions to " + initDim.Render(dest)
}

func generateCompletionFile(shell, dest string) error {
	tmpRoot := buildRootCmd()
	f, err := os.Create(dest)
	if err != nil {
		return fmt.Errorf("creating %s: %w", dest, err)
	}
	defer f.Close() //nolint:errcheck

	switch shell {
	case "bash":
		return tmpRoot.GenBashCompletion(f)
	case "zsh":
		return tmpRoot.GenZshCompletion(f)
	case "fish":
		return tmpRoot.GenFishCompletion(f, true)
	default:
		return fmt.Errorf("unsupported shell: %s", shell)
	}
}

func appendToFile(path, content string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck
	_, err = f.WriteString(content)
	return err
}

func detectShell() string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		if runtime.GOOS == "windows" {
			return ""
		}
		return "bash"
	}
	base := filepath.Base(shell)
	switch base {
	case "bash", "zsh", "fish":
		return base
	default:
		return base
	}
}

func shellRCFile(shell string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	switch shell {
	case "bash":
		bashrc := filepath.Join(home, ".bashrc")
		if _, err := os.Stat(bashrc); err == nil {
			return bashrc
		}
		if runtime.GOOS == "darwin" {
			return filepath.Join(home, ".bash_profile")
		}
		return bashrc
	case "zsh":
		return filepath.Join(home, ".zshrc")
	case "fish":
		return filepath.Join(home, ".config", "fish", "config.fish")
	default:
		return ""
	}
}
