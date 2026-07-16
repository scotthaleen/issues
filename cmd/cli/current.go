package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/scotthaleen/issues/internal/ui"

	"github.com/spf13/cobra"
)

func currentCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "current",
		Short: "Show the issue for the current worktree",
		Long: `Show the issue you're currently working on.

Reads the .issue file from cwd (or nearest parent). Falls back to
querying the server by the current git branch name.

This is the agent entry point: "what am I supposed to be doing?"`,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runCurrent()
		},
	}
}

func runCurrent() error {
	c, cfg, err := getClientAndConfig()
	if err != nil {
		return err
	}

	// Try reading .issue file (walk up from cwd).
	issueID, err := findIssueFile()
	if err == nil && issueID != "" {
		issue, err := c.GetIssue(issueID)
		if err != nil {
			return fmt.Errorf("getting issue %s: %w", issueID, err)
		}
		if jsonOutput {
			return printJSON(issue)
		}
		fmt.Print(ui.FormatIssueDetail(issue))
		return nil
	}

	// Fallback: query server by current git branch.
	branch, err := gitCurrentBranch()
	if err != nil {
		return fmt.Errorf("no .issue file found and could not detect git branch: %w", err)
	}

	issue, err := c.GetCurrentIssue(cfg.Project, branch)
	if err != nil {
		return fmt.Errorf("no issue found for branch %s", branch)
	}

	if jsonOutput {
		return printJSON(issue)
	}
	fmt.Print(ui.FormatIssueDetail(issue))
	return nil
}

// findIssueFile walks up from cwd looking for a .issue file and returns
// the issue ID contained within it.
func findIssueFile() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		candidate := filepath.Join(dir, ".issue")
		content, err := os.ReadFile(candidate)
		if err == nil {
			id := strings.TrimSpace(string(content))
			if id != "" {
				return id, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("no .issue file found")
}

// gitCurrentBranch returns the current git branch name.
func gitCurrentBranch() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
