package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/scotthaleen/issues/internal/client"
	"github.com/scotthaleen/issues/internal/config"
	"github.com/scotthaleen/issues/internal/store"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

func doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check your issues setup for problems",
		Long:  "Runs diagnostic checks on config, server connectivity, shell integration, and git repo.",
		RunE: func(_ *cobra.Command, _ []string) error {
			return runDoctor()
		},
	}
}

// --- styles ---

var (
	docPass = lipgloss.NewStyle().Foreground(lipgloss.Color("#98c379")).Bold(true)
	docFail = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff5f56")).Bold(true)
	docWarn = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffbd2e")).Bold(true)
	docDim  = lipgloss.NewStyle().Foreground(lipgloss.Color("#5c6370"))
	docCyan = lipgloss.NewStyle().Foreground(lipgloss.Color("#56b6c2"))
)

type checkResult struct {
	name   string
	pass   bool
	warn   bool
	detail string
	fix    string
}

func (r checkResult) String() string {
	var icon string
	switch {
	case r.pass:
		icon = docPass.Render("  ✓")
	case r.warn:
		icon = docWarn.Render("  !")
	default:
		icon = docFail.Render("  ✗")
	}

	line := icon + " " + r.name
	if r.detail != "" {
		line += "  " + docDim.Render(r.detail)
	}
	if r.fix != "" && !r.pass {
		line += "\n    " + docDim.Render("fix: "+r.fix)
	}
	return line
}

func runDoctor() error {
	fmt.Println(docCyan.Render("  Issues Doctor"))
	fmt.Println()

	checks := []checkResult{
		checkGitRepo(),
		checkConfig(),
		checkServer(),
		checkProject(),
		checkBaseBranch(),
		checkAlias(),
		checkCompletions(),
	}

	passes, fails, warns := 0, 0, 0
	for _, c := range checks {
		fmt.Println(c.String())
		switch {
		case c.pass:
			passes++
		case c.warn:
			warns++
		default:
			fails++
		}
	}

	// --- Runtime checks (require server) ---
	cl, cfg, clientErr := getClientAndConfig()
	if clientErr == nil {
		fmt.Println()
		fmt.Println(docCyan.Render("  Runtime"))
		fmt.Println()

		runtimeChecks := checkRuntime(cl, cfg)
		for _, rc := range runtimeChecks {
			fmt.Println(rc.String())
			switch {
			case rc.pass:
				passes++
			case rc.warn:
				warns++
			default:
				fails++
			}
		}
	}

	fmt.Println()
	summary := fmt.Sprintf("  %d passed", passes)
	if warns > 0 {
		summary += fmt.Sprintf(", %d warnings", warns)
	}
	if fails > 0 {
		summary += fmt.Sprintf(", %d failed", fails)
	}

	switch {
	case fails > 0:
		fmt.Println(docFail.Render(summary))
	case warns > 0:
		fmt.Println(docWarn.Render(summary))
	default:
		fmt.Println(docPass.Render(summary))
	}

	return nil
}

func checkGitRepo() checkResult {
	cmd := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	if err := cmd.Run(); err != nil {
		return checkResult{
			name: "Git repository",
			pass: false,
			fix:  "Run 'git init' to create a repository",
		}
	}
	return checkResult{
		name:   "Git repository",
		pass:   true,
		detail: "inside work tree",
	}
}

func checkConfig() checkResult {
	cwd, err := os.Getwd()
	if err != nil {
		return checkResult{
			name:   ".issues/config.yaml",
			pass:   false,
			detail: err.Error(),
		}
	}

	configPath := filepath.Join(cwd, ".issues", "config.yaml")
	if _, err := os.Stat(configPath); err != nil {
		// Walk up to see if a parent has it.
		cfg, loadErr := config.LoadClient()
		if loadErr != nil || cfg.Server == "" {
			return checkResult{
				name: ".issues/config.yaml",
				pass: false,
				fix:  "Run 'issues init' to create config",
			}
		}
		return checkResult{
			name:   ".issues/config.yaml",
			pass:   true,
			warn:   true,
			detail: "found in parent directory (not in cwd)",
		}
	}

	cfg, err := config.LoadClient()
	if err != nil {
		return checkResult{
			name:   ".issues/config.yaml",
			pass:   false,
			detail: "exists but failed to parse: " + err.Error(),
			fix:    "Check YAML syntax",
		}
	}

	details := []string{}
	if cfg.Server != "" {
		details = append(details, "server="+cfg.Server)
	}
	if cfg.Project != "" {
		details = append(details, "project="+cfg.Project)
	}

	return checkResult{
		name:   ".issues/config.yaml",
		pass:   true,
		detail: strings.Join(details, ", "),
	}
}

func checkServer() checkResult {
	cfg, err := config.LoadClient()
	if err != nil || cfg.Server == "" {
		return checkResult{
			name:   "Server connectivity",
			pass:   false,
			detail: "no server configured",
			fix:    "Run 'issues init' or set ISSUE_SERVER",
		}
	}

	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get(cfg.Server + "/health")
	if err != nil {
		return checkResult{
			name:   "Server connectivity",
			pass:   false,
			detail: cfg.Server + " — " + err.Error(),
			fix:    "Start the server with 'issue-server start' or 'systemctl --user start issue-server'",
		}
	}
	resp.Body.Close() //nolint:errcheck

	if resp.StatusCode != http.StatusOK {
		return checkResult{
			name:   "Server connectivity",
			pass:   false,
			detail: fmt.Sprintf("%s — HTTP %d", cfg.Server, resp.StatusCode),
		}
	}

	return checkResult{
		name:   "Server connectivity",
		pass:   true,
		detail: cfg.Server,
	}
}

func checkProject() checkResult {
	cfg, err := config.LoadClient()
	if err != nil || cfg.Project == "" {
		return checkResult{
			name: "Project configured",
			pass: false,
			fix:  "Set 'project' in .issues/config.yaml or run 'issues init'",
		}
	}

	return checkResult{
		name:   "Project configured",
		pass:   true,
		detail: cfg.Project,
	}
}

func checkBaseBranch() checkResult {
	cfg, err := config.LoadClient()
	if err != nil || cfg.BaseBranch == "" {
		return checkResult{
			name:   "Base branch clean",
			warn:   true,
			detail: "could not determine base branch",
		}
	}

	// Check if the base branch has uncommitted changes.
	cmd := exec.Command("git", "status", "--porcelain")
	out, err := cmd.Output()
	if err != nil {
		return checkResult{
			name:   "Base branch clean",
			warn:   true,
			detail: "could not check git status",
		}
	}

	// Check if we're even on the base branch.
	branchCmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	branchOut, err := branchCmd.Output()
	if err != nil {
		return checkResult{
			name:   "Base branch clean",
			warn:   true,
			detail: "could not determine current branch",
		}
	}
	currentBranch := strings.TrimSpace(string(branchOut))

	if currentBranch != cfg.BaseBranch {
		return checkResult{
			name:   "Base branch clean",
			pass:   true,
			detail: fmt.Sprintf("on %s (not %s)", currentBranch, cfg.BaseBranch),
		}
	}

	if len(strings.TrimSpace(string(out))) > 0 {
		return checkResult{
			name:   "Base branch clean",
			warn:   true,
			detail: cfg.BaseBranch + " has uncommitted changes",
			fix:    "Commit or stash changes before 'issues start' (worktrees branch from here)",
		}
	}

	return checkResult{
		name:   "Base branch clean",
		pass:   true,
		detail: cfg.BaseBranch,
	}
}

func checkAlias() checkResult {
	// Check if 'i' resolves to 'issues' via shell alias or binary.
	// We can't reliably detect aliases from a subprocess, so check
	// if there's an 'i' binary in PATH or if the RC file has the alias.
	shell := detectShell()
	rcFile := shellRCFile(shell)
	if rcFile == "" {
		return checkResult{
			name:   "Shell alias (i=issues)",
			warn:   true,
			detail: "could not detect shell",
		}
	}

	content, err := os.ReadFile(rcFile)
	if err != nil {
		return checkResult{
			name:   "Shell alias (i=issues)",
			warn:   true,
			detail: "could not read " + rcFile,
		}
	}

	if strings.Contains(string(content), "alias i=issues") {
		return checkResult{
			name:   "Shell alias (i=issues)",
			pass:   true,
			detail: rcFile,
		}
	}

	return checkResult{
		name: "Shell alias (i=issues)",
		warn: true,
		fix:  "Run 'issues init' or add 'alias i=issues' to " + rcFile,
	}
}

func checkCompletions() checkResult {
	shell := detectShell()
	home, err := os.UserHomeDir()
	if err != nil {
		return checkResult{
			name:   "Shell completions",
			warn:   true,
			detail: "could not determine home directory",
		}
	}

	var path string
	switch shell {
	case "bash":
		path = filepath.Join(home, ".local", "share", "bash-completion", "completions", "issues")
	case "zsh":
		path = filepath.Join(home, ".local", "share", "zsh", "site-functions", "_issues")
	case "fish":
		path = filepath.Join(home, ".config", "fish", "completions", "issues.fish")
	default:
		return checkResult{
			name:   "Shell completions",
			warn:   true,
			detail: "unknown shell: " + shell,
		}
	}

	if _, err := os.Stat(path); err == nil {
		return checkResult{
			name:   "Shell completions",
			pass:   true,
			detail: path,
		}
	}

	// Also check standard system paths.
	if shell == "bash" || shell == "zsh" {
		if checkSystemCompletions(shell) {
			return checkResult{
				name:   "Shell completions",
				pass:   true,
				detail: "found in system path",
			}
		}
	}

	return checkResult{
		name: "Shell completions",
		warn: true,
		fix:  "Run 'issues init' or 'issues completion " + shell + " > " + path + "'",
	}
}

// --- Runtime checks ---

// worktreeInfo represents a parsed git worktree entry.
type worktreeInfo struct {
	path   string
	branch string
}

// checkRuntime performs runtime health checks that require a server connection.
func checkRuntime(c *client.Client, cfg *config.ClientConfig) []checkResult {
	var results []checkResult

	// Parse git worktrees.
	worktrees := listWorktrees()

	// Get in_progress issues from server.
	inProgress, err := c.ListIssues(cfg.Project, "in_progress", "", "")
	if err != nil {
		results = append(results, checkResult{
			name:   "Issue sync",
			warn:   true,
			detail: "could not fetch in_progress issues",
		})
		return results
	}

	// Build lookup maps.
	worktreeByBranch := map[string]worktreeInfo{}
	for _, wt := range worktrees {
		if wt.branch != "" {
			worktreeByBranch[wt.branch] = wt
		}
	}

	issueByBranch := map[string]*store.Issue{}
	for i := range inProgress {
		if inProgress[i].Branch != nil && *inProgress[i].Branch != "" {
			issueByBranch[*inProgress[i].Branch] = &inProgress[i]
		}
	}

	// Check 1: Stale worktrees (worktree exists but issue is closed/not in_progress).
	staleCount := 0
	for _, wt := range worktrees {
		if wt.branch == "" || wt.branch == cfg.BaseBranch {
			continue // skip main worktree
		}
		if _, found := issueByBranch[wt.branch]; !found {
			// Worktree exists but no matching in_progress issue.
			staleCount++
		}
	}
	switch {
	case staleCount > 0:
		results = append(results, checkResult{
			name:   "Stale worktrees",
			warn:   true,
			detail: fmt.Sprintf("%d worktree(s) with no matching in_progress issue", staleCount),
			fix:    "Run 'issues done <id> --rm' to clean up",
		})
	case len(worktrees) > 1:
		results = append(results, checkResult{
			name:   "Stale worktrees",
			pass:   true,
			detail: fmt.Sprintf("%d active worktree(s)", len(worktrees)-1),
		})
	default:
		results = append(results, checkResult{
			name:   "Stale worktrees",
			pass:   true,
			detail: "no worktrees",
		})
	}

	// Check 2: Ghost in_progress (issue is in_progress with worktree set but dir is missing).
	ghostCount := 0
	for _, issue := range inProgress {
		if issue.Worktree != nil && *issue.Worktree != "" {
			if _, err := os.Stat(*issue.Worktree); os.IsNotExist(err) {
				ghostCount++
			}
		}
	}
	if ghostCount > 0 {
		results = append(results, checkResult{
			name:   "Ghost in_progress",
			warn:   true,
			detail: fmt.Sprintf("%d issue(s) in_progress but worktree dir missing", ghostCount),
			fix:    "Run 'issues close <id>' or 'issues start <id>' to fix",
		})
	} else if len(inProgress) > 0 {
		results = append(results, checkResult{
			name:   "Ghost in_progress",
			pass:   true,
			detail: fmt.Sprintf("%d in_progress issue(s) healthy", len(inProgress)),
		})
	}

	// Check 3: Missing .issue files in worktrees.
	missingIssueFile := 0
	for _, wt := range worktrees {
		if wt.branch == "" || wt.branch == cfg.BaseBranch {
			continue
		}
		issueFile := filepath.Join(wt.path, ".issue")
		if _, err := os.Stat(issueFile); os.IsNotExist(err) {
			missingIssueFile++
		}
	}
	if missingIssueFile > 0 {
		results = append(results, checkResult{
			name:   "Worktree .issue files",
			warn:   true,
			detail: fmt.Sprintf("%d worktree(s) missing .issue marker file", missingIssueFile),
			fix:    "'issues current' won't detect the issue without it",
		})
	} else if len(worktrees) > 1 {
		results = append(results, checkResult{
			name:   "Worktree .issue files",
			pass:   true,
			detail: "all worktrees have .issue files",
		})
	}

	return results
}

// listWorktrees parses `git worktree list --porcelain` output.
func listWorktrees() []worktreeInfo {
	out, err := exec.Command("git", "worktree", "list", "--porcelain").Output()
	if err != nil {
		return nil
	}

	var worktrees []worktreeInfo
	var current worktreeInfo
	for _, line := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			current.path = strings.TrimPrefix(line, "worktree ")
		case strings.HasPrefix(line, "branch refs/heads/"):
			current.branch = strings.TrimPrefix(line, "branch refs/heads/")
		case line == "":
			if current.path != "" {
				worktrees = append(worktrees, current)
			}
			current = worktreeInfo{}
		}
	}
	if current.path != "" {
		worktrees = append(worktrees, current)
	}
	return worktrees
}

func checkSystemCompletions(shell string) bool {
	switch shell {
	case "bash":
		paths := []string{"/etc/bash_completion.d/issues", "/usr/share/bash-completion/completions/issues"}
		for _, p := range paths {
			if _, err := os.Stat(p); err == nil {
				return true
			}
		}
	case "zsh":
		// Check common zsh site-functions paths.
		paths := []string{"/usr/local/share/zsh/site-functions/_issues", "/usr/share/zsh/site-functions/_issues"}
		for _, p := range paths {
			if _, err := os.Stat(p); err == nil {
				return true
			}
		}
	}
	return false
}
