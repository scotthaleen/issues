package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

func startCmd() *cobra.Command {
	var noWorktree bool

	cmd := &cobra.Command{
		Use:   "start <id>",
		Short: "Start working on an issue",
		Long: `Begin work on an issue. By default creates a git worktree and branch:

  1. Creates branch <id> from base_branch (e.g. issues-2 from master)
  2. Creates worktree at ../<repo>-<id>/ (sibling of main clone)
  3. Writes .issue file in worktree root
  4. Sets status=in_progress, records branch + worktree on issue

Use --no-worktree to just set status and branch without creating a worktree.`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			id, err := resolveID(args[0])
			if err != nil {
				return err
			}
			return runStart(id, noWorktree)
		},
	}

	cmd.Flags().BoolVar(&noWorktree, "no-worktree", false, "skip worktree creation, just set status + branch")
	return cmd
}

func runStart(issueID string, noWorktree bool) error {
	c, cfg, err := getClientAndConfig()
	if err != nil {
		return err
	}

	// Verify issue exists and get current state.
	issue, err := c.GetIssue(issueID)
	if err != nil {
		return fmt.Errorf("getting issue: %w", err)
	}

	// Reject if closed.
	if issue.Status == "closed" {
		return fmt.Errorf("issue %s is closed (reopen it first)", issueID)
	}

	// Find the git repo root.
	repoRoot, err := gitRepoRoot()
	if err != nil {
		return fmt.Errorf("not in a git repository: %w", err)
	}
	repoName := filepath.Base(repoRoot)
	baseBranch := cfg.BaseBranch
	branchName := issueID

	if noWorktree {
		// Already in_progress with no-worktree is a no-op.
		if issue.Status == "in_progress" {
			if jsonOutput {
				return printJSON(issue)
			}
			fmt.Printf("✓ Already started %s\n", issueID)
			fmt.Printf("  Branch: %s\n", branchName)
			return nil
		}
		updated, err := c.StartIssue(issueID, branchName, "")
		if err != nil {
			return fmt.Errorf("updating issue: %w", err)
		}
		if jsonOutput {
			return printJSON(updated)
		}
		fmt.Printf("✓ Started %s (no worktree)\n", issueID)
		fmt.Printf("  Branch: %s\n", branchName)
		return nil
	}

	// Compute worktree path.
	var worktreeDir string
	if cfg.WorktreeDir != "" {
		worktreeDir = filepath.Join(expandTilde(cfg.WorktreeDir), issueID)
	} else {
		worktreeDir = filepath.Join(filepath.Dir(repoRoot), repoName+"-"+issueID)
	}

	// Check if worktree directory already exists.
	dirExists := false
	if _, err := os.Stat(worktreeDir); err == nil {
		dirExists = true
	}

	if issue.Status == "in_progress" {
		// Issue already started — handle idempotently.
		if dirExists {
			// Worktree dir exists, ensure .issue file is there, update server.
			if err := ensureIssueFile(worktreeDir, issueID); err != nil {
				return err
			}
			if _, err := c.StartIssue(issueID, branchName, worktreeDir); err != nil {
				return fmt.Errorf("updating issue: %w", err)
			}
			if jsonOutput {
				return printJSON(issue)
			}
			fmt.Printf("✓ Already started %s\n", issueID)
			fmt.Printf("  Worktree: %s\n", worktreeDir)
			return nil
		}
		// Worktree was removed but issue still in_progress — recreate it.
	}

	if dirExists {
		// Directory exists for an issue that isn't in_progress — check if
		// it's a valid worktree on the right branch we can reclaim.
		wtBranch := gitWorktreeBranch(worktreeDir)
		if wtBranch == branchName {
			// Valid worktree on the right branch — reclaim it.
			if err := ensureIssueFile(worktreeDir, issueID); err != nil {
				return err
			}
			updated, err := c.StartIssue(issueID, branchName, worktreeDir)
			if err != nil {
				return fmt.Errorf("updating issue: %w", err)
			}
			if jsonOutput {
				return printJSON(updated)
			}
			fmt.Printf("✓ Reclaimed %s\n", issueID)
			fmt.Printf("  Worktree: %s\n", worktreeDir)
			return nil
		}
		return fmt.Errorf("directory %s already exists (not a worktree for %s)", worktreeDir, branchName)
	}

	// --- Fresh start: create branch + worktree ---

	// Create branch from base_branch. If it already exists, that's OK.
	if err := gitCreateBranch(repoRoot, branchName, baseBranch); err != nil {
		if !strings.Contains(err.Error(), "already exists") {
			return fmt.Errorf("creating branch: %w", err)
		}
	}

	// Create worktree.
	if err := gitCreateWorktree(repoRoot, worktreeDir, branchName); err != nil {
		return fmt.Errorf("creating worktree: %w", err)
	}

	// Write .issue file.
	if err := ensureIssueFile(worktreeDir, issueID); err != nil {
		return err
	}

	// Update issue on server.
	updated, err := c.StartIssue(issueID, branchName, worktreeDir)
	if err != nil {
		return fmt.Errorf("updating issue: %w", err)
	}

	if jsonOutput {
		return printJSON(updated)
	}

	fmt.Printf("✓ Started %s\n", issueID)
	fmt.Printf("  Branch:   %s\n", branchName)
	fmt.Printf("  Worktree: %s\n", worktreeDir)
	fmt.Printf("\n  cd %s\n", worktreeDir)
	return nil
}

// ensureIssueFile writes the .issue marker file if it doesn't already exist.
func ensureIssueFile(worktreeDir, issueID string) error {
	issueFile := filepath.Join(worktreeDir, ".issue")
	if info, err := os.Stat(issueFile); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("issue marker %s is not a regular file", issueFile)
		}
		content, err := os.ReadFile(issueFile)
		if err != nil {
			return fmt.Errorf("reading issue marker %s: %w", issueFile, err)
		}
		if markerID := strings.TrimSpace(string(content)); markerID != issueID {
			return fmt.Errorf("issue marker %s contains %q, want %q", issueFile, markerID, issueID)
		}
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("checking issue marker %s: %w", issueFile, err)
	}
	if err := os.WriteFile(issueFile, []byte(issueID+"\n"), 0o644); err != nil {
		return fmt.Errorf("writing issue marker %s: %w", issueFile, err)
	}
	return nil
}

// gitWorktreeBranch returns the branch checked out in a worktree dir,
// or empty string if it can't be determined.
func gitWorktreeBranch(path string) string {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = path
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// --- Git helpers ---

func gitRepoRoot() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func gitCreateBranch(repoRoot, branch, base string) error {
	cmd := exec.Command("git", "branch", branch, base)
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func gitCreateWorktree(repoRoot, path, branch string) error {
	cmd := exec.Command("git", "worktree", "add", path, branch)
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// expandTilde expands a leading ~ in a path to the user's home directory.
func expandTilde(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[2:])
	}
	return path
}
