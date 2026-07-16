package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

type cleanupCandidate struct {
	path   string
	branch string
	id     string
	title  string
}

func cleanupCmd() *cobra.Command {
	var (
		dryRun bool
		force  bool
	)

	cmd := &cobra.Command{
		Use:   "cleanup",
		Short: "Remove worktrees for closed issues",
		Long: `Remove git worktrees whose linked issues are closed.

By default, only removes worktrees where the branch has been merged
into the base branch and there are no uncommitted changes.

Use --force to skip the merge check.
Use --dry-run to preview what would be removed without making changes.`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runCleanup(dryRun, force)
		},
	}

	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would be removed without removing")
	cmd.Flags().BoolVar(&force, "force", false, "remove even if branch is not merged")
	return cmd
}

func runCleanup(dryRun, force bool) error {
	c, cfg, err := getClientAndConfig()
	if err != nil {
		return err
	}

	repoRoot, err := gitMainRepoRoot()
	if err != nil {
		return fmt.Errorf("not in a git repository: %w", err)
	}

	worktrees := listWorktrees()
	if len(worktrees) == 0 {
		fmt.Println("No worktrees found.")
		return nil
	}

	var candidates []cleanupCandidate
	var skipped []string

	for _, wt := range worktrees {
		// Skip the main worktree.
		if wt.branch == "" || wt.branch == cfg.BaseBranch {
			continue
		}

		// Try to resolve the issue ID.
		var issueID string

		// Check .issue file first.
		issueFile := filepath.Join(wt.path, ".issue")
		content, err := os.ReadFile(issueFile)
		if err == nil {
			issueID = strings.TrimSpace(string(content))
		}

		// Fallback: branch name as issue ID.
		if issueID == "" {
			issueID = resolveWorktreeBranch(wt.branch, cfg.Project)
		}

		if issueID == "" {
			continue
		}

		// Check if issue is closed.
		issue, err := c.GetIssue(issueID)
		if err != nil {
			continue
		}
		if issue.Status != "closed" {
			continue
		}

		// Safety: check that branch is merged into base.
		if !force {
			if !isBranchMerged(repoRoot, wt.branch, cfg.BaseBranch) {
				skipped = append(skipped, fmt.Sprintf("  %s (%s) — branch not merged into %s", issueID, wt.branch, cfg.BaseBranch))
				continue
			}

			if hasUncommittedChanges(wt.path) {
				skipped = append(skipped, fmt.Sprintf("  %s (%s) — uncommitted changes", issueID, wt.branch))
				continue
			}
		}

		candidates = append(candidates, cleanupCandidate{
			path:   wt.path,
			branch: wt.branch,
			id:     issueID,
			title:  issue.Title,
		})
	}

	if len(candidates) == 0 && len(skipped) == 0 {
		fmt.Println("Nothing to clean up.")
		return nil
	}

	if dryRun {
		if len(candidates) > 0 {
			fmt.Println("Would remove:")
			for _, cand := range candidates {
				fmt.Printf("  ✓ %s  %s\n", cand.id, cand.title)
				fmt.Printf("    worktree: %s\n", cand.path)
				fmt.Printf("    branch:   %s\n", cand.branch)
			}
		}
		if len(skipped) > 0 {
			fmt.Println("\nSkipped (use --force to override):")
			for _, s := range skipped {
				fmt.Println(s)
			}
		}
		return nil
	}

	removed, cleanupErr := executeCleanup(repoRoot, candidates, force, gitRemoveWorktree, gitDeleteBranchFrom)

	if removed > 0 {
		fmt.Printf("\nCleaned up %d worktree(s).\n", removed)
	}

	if len(skipped) > 0 {
		fmt.Println("\nSkipped (use --force to override):")
		for _, s := range skipped {
			fmt.Println(s)
		}
	}

	if cleanupErr != nil {
		return fmt.Errorf("cleanup incomplete: %w", cleanupErr)
	}
	return nil
}

func executeCleanup(
	repoRoot string,
	candidates []cleanupCandidate,
	force bool,
	removeWorktree func(string, string, bool) error,
	deleteBranch func(string, string) error,
) (int, error) {
	removed := 0
	var cleanupErrors []error
	for _, cand := range candidates {
		fmt.Printf("  Cleaning %s (%s)...\n", cand.id, cand.title)

		if err := removeWorktree(repoRoot, cand.path, force); err != nil {
			fmt.Printf("    ! worktree: %s\n", err)
			cleanupErrors = append(cleanupErrors, fmt.Errorf("removing worktree %s: %w", cand.path, err))
			continue
		}
		fmt.Printf("    ✓ removed worktree %s\n", cand.path)
		removed++

		if err := deleteBranch(repoRoot, cand.branch); err != nil {
			fmt.Printf("    ! branch: %s\n", err)
			cleanupErrors = append(cleanupErrors, fmt.Errorf("deleting branch %s: %w", cand.branch, err))
			continue
		}
		fmt.Printf("    ✓ deleted branch %s\n", cand.branch)
	}
	return removed, errors.Join(cleanupErrors...)
}

// isBranchMerged checks if branch is merged into base using `git branch --merged`.
func isBranchMerged(repoRoot, branch, base string) bool {
	cmd := exec.Command("git", "branch", "--merged", base)
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		name := strings.TrimSpace(strings.TrimPrefix(line, "*"))
		name = strings.TrimSpace(name)
		if name == branch {
			return true
		}
	}
	return false
}

// hasUncommittedChanges checks if a worktree has uncommitted changes.
func hasUncommittedChanges(path string) bool {
	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = path
	out, err := cmd.Output()
	if err != nil {
		return true // Assume dirty on error for safety.
	}
	return strings.TrimSpace(string(out)) != ""
}
