package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

func doneCmd() *cobra.Command {
	var (
		reason       string
		rmWorktree   bool
		deleteBranch bool
		merge        bool
		force        bool
	)

	cmd := &cobra.Command{
		Use:   "done [id]",
		Short: "Complete work on an issue",
		Long: `Close an issue and optionally merge + clean up the worktree.

If <id> is omitted, reads from the .issue file in the current directory.

		Without --rm, the worktree stays for PR review. With --rm, the worktree
		is removed. Add --delete-branch to also delete the local branch.
		With --merge, the issue branch is merged into the base branch before cleanup.

		Full coordinator flow: issues done <id> --merge --rm --delete-branch`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			var issueID string
			var err error

			if len(args) > 0 {
				issueID, err = resolveID(args[0])
				if err != nil {
					return err
				}
			} else {
				// Read from .issue file.
				issueID, err = findIssueFile()
				if err != nil {
					return fmt.Errorf("no issue ID provided and no .issue file found (pass an ID or run from a worktree)")
				}
			}

			return runDone(issueID, reason, rmWorktree, deleteBranch, merge, force)
		},
	}

	cmd.Flags().StringVarP(&reason, "reason", "r", "", "close reason")
	cmd.Flags().BoolVar(&rmWorktree, "rm", false, "remove worktree")
	cmd.Flags().BoolVar(&deleteBranch, "delete-branch", false, "delete local branch when used with --rm")
	cmd.Flags().BoolVar(&merge, "merge", false, "merge issue branch into base branch before cleanup")
	cmd.Flags().BoolVar(&force, "force", false, "force worktree removal even with uncommitted changes")
	return cmd
}

func runDone(issueID, reason string, rmWorktree, deleteBranch, merge, force bool) error {
	c, cfg, err := getClientAndConfig()
	if err != nil {
		return err
	}

	// Capture main repo root now, before we might delete the cwd.
	// Use --git-common-dir which resolves to the main repo even from a worktree.
	repoRoot, _ := gitMainRepoRoot()

	// Get issue to find branch/worktree info before closing.
	issue, err := c.GetIssue(issueID)
	if err != nil {
		return fmt.Errorf("getting issue: %w", err)
	}

	branch := ""
	if issue.Branch != nil {
		branch = *issue.Branch
	}
	worktree := ""
	if issue.Worktree != nil {
		worktree = *issue.Worktree
	}

	if rmWorktree && (worktree == "" || branch == "") {
		discoveredWorktree, discoveredBranch := findIssueWorktree(repoRoot, issueID)
		if worktree == "" {
			worktree = discoveredWorktree
		}
		if branch == "" {
			branch = discoveredBranch
		}
	}

	// --- Merge branch into base branch ---
	if merge && branch != "" {
		baseBranch := cfg.BaseBranch
		if err := gitMergeBranch(repoRoot, baseBranch, branch); err != nil {
			return fmt.Errorf("merging %s into %s: %w", branch, baseBranch, err)
		}
		fmt.Printf("  Merged %s → %s\n", branch, baseBranch)
	}

	// Close the issue on the server (this clears branch/worktree).
	closed, err := c.CloseIssue(issueID, reason)
	if err != nil {
		return fmt.Errorf("closing issue: %w", err)
	}

	if jsonOutput {
		return printJSON(closed)
	}

	fmt.Printf("✓ Closed %s %s\n", issueID, closed.Title)

	if !rmWorktree {
		if worktree != "" {
			fmt.Printf("  Worktree kept: %s\n", worktree)
			fmt.Printf("  Run 'issues done %s --rm' to remove it later\n", issueID)
		}
		return nil
	}

	// --- Remove worktree and branch ---
	cleanupErrors := make([]string, 0, 2)

	if worktree != "" {
		resolvedWorktree := resolveWorktreePath(repoRoot, worktree)
		if err := gitRemoveWorktree(repoRoot, resolvedWorktree, force); err != nil {
			fmt.Printf("  ! Could not remove worktree: %s\n", err)
			cleanupErrors = append(cleanupErrors, fmt.Sprintf("removing worktree %s: %v", resolvedWorktree, err))
		} else {
			fmt.Printf("  Removed worktree: %s\n", resolvedWorktree)
		}
	}

	if deleteBranch && branch != "" {
		if err := gitDeleteBranchFrom(repoRoot, branch); err != nil {
			fmt.Printf("  ! Could not delete branch: %s\n", err)
			cleanupErrors = append(cleanupErrors, fmt.Sprintf("deleting branch %s: %v", branch, err))
		} else {
			fmt.Printf("  Deleted branch: %s\n", branch)
		}
	} else if branch != "" {
		fmt.Printf("  Kept branch: %s (use --delete-branch to remove)\n", branch)
	}

	if len(cleanupErrors) > 0 {
		return fmt.Errorf("issue closed but cleanup incomplete: %s", strings.Join(cleanupErrors, "; "))
	}

	return nil
}

// gitMergeBranch merges sourceBranch into targetBranch from the given repo root.
// The main repo should already have targetBranch checked out (worktrees hold issue branches).
func gitMergeBranch(repoRoot, targetBranch, sourceBranch string) error {
	// Verify we're on the target branch in the main repo.
	currentCmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	currentCmd.Dir = repoRoot
	currentOut, err := currentCmd.Output()
	if err != nil {
		return fmt.Errorf("detecting current branch: %w", err)
	}
	current := strings.TrimSpace(string(currentOut))

	if current != targetBranch {
		return fmt.Errorf("main repo is on %s, expected %s (checkout %s first)", current, targetBranch, targetBranch)
	}

	cmd := exec.Command("git", "merge", "--no-edit", sourceBranch)
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func gitRemoveWorktree(repoRoot, path string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, path)
	cmd := exec.Command("git", args...)
	if repoRoot != "" {
		cmd.Dir = repoRoot
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func resolveWorktreePath(repoRoot, worktree string) string {
	path := expandTilde(worktree)
	if filepath.IsAbs(path) || repoRoot == "" {
		return filepath.Clean(path)
	}

	return filepath.Clean(filepath.Join(repoRoot, path))
}

func findIssueWorktree(repoRoot, issueID string) (string, string) {
	worktrees, err := listGitWorktrees(repoRoot)
	if err != nil {
		return "", ""
	}

	for _, wt := range worktrees {
		markerPath := filepath.Join(wt.path, ".issue")
		content, err := os.ReadFile(markerPath)
		if err != nil {
			continue
		}
		if strings.TrimSpace(string(content)) == issueID {
			return wt.path, wt.branch
		}
	}

	return "", ""
}

type gitWorktree struct {
	path   string
	branch string
}

func listGitWorktrees(repoRoot string) ([]gitWorktree, error) {
	cmd := exec.Command("git", "worktree", "list", "--porcelain")
	if repoRoot != "" {
		cmd.Dir = repoRoot
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	lines := strings.Split(string(out), "\n")
	worktrees := make([]gitWorktree, 0)
	current := gitWorktree{}
	inEntry := false

	flush := func() {
		if inEntry && current.path != "" {
			worktrees = append(worktrees, current)
		}
		current = gitWorktree{}
		inEntry = false
	}

	for _, line := range lines {
		if line == "" {
			flush()
			continue
		}

		inEntry = true
		switch {
		case strings.HasPrefix(line, "worktree "):
			current.path = strings.TrimSpace(strings.TrimPrefix(line, "worktree "))
		case strings.HasPrefix(line, "branch refs/heads/"):
			current.branch = strings.TrimPrefix(line, "branch refs/heads/")
		}
	}

	flush()
	return worktrees, nil
}

// gitMainRepoRoot returns the root of the main git repo, even when called
// from a worktree. Uses --git-common-dir which always points to the main .git.
func gitMainRepoRoot() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--git-common-dir").Output()
	if err != nil {
		return "", err
	}
	// --git-common-dir returns the .git dir; its parent is the repo root.
	commonDir := strings.TrimSpace(string(out))
	return filepath.Dir(filepath.Clean(commonDir)), nil
}

func gitDeleteBranchFrom(repoRoot, branch string) error {
	cmd := exec.Command("git", "branch", "-D", branch)
	if repoRoot != "" {
		cmd.Dir = repoRoot
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
