package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/scotthaleen/issues/internal/ui"

	"github.com/spf13/cobra"
)

func worktreesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "worktrees",
		Short: "List active worktrees with linked issues",
		Long:  "Lists git worktrees and correlates them with issue data from the server.",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}

			worktrees := listWorktrees()
			if len(worktrees) == 0 {
				if jsonOutput {
					return printJSON([]ui.WorktreeEntry{})
				}
				fmt.Println(ui.FormatWorktreeList(nil))
				return nil
			}

			// Filter out the main worktree (base branch).
			var entries []ui.WorktreeEntry
			for _, wt := range worktrees {
				if wt.branch == "" || wt.branch == cfg.BaseBranch {
					continue
				}
				entries = append(entries, ui.WorktreeEntry{
					Path:   wt.path,
					Branch: wt.branch,
				})
			}

			if len(entries) == 0 {
				if jsonOutput {
					return printJSON([]ui.WorktreeEntry{})
				}
				fmt.Println(ui.FormatWorktreeList(nil))
				return nil
			}

			// Try to resolve issues for each worktree.
			for i := range entries {
				// First try the .issue file.
				issueFile := filepath.Join(entries[i].Path, ".issue")
				content, err := os.ReadFile(issueFile)
				if err == nil {
					id := strings.TrimSpace(string(content))
					if id != "" {
						issue, err := c.GetIssue(id)
						if err == nil {
							entries[i].Issue = issue
							continue
						}
					}
				}

				// Fallback: try branch name as issue ID.
				id := resolveWorktreeBranch(entries[i].Branch, cfg.Project)
				if id != "" {
					issue, err := c.GetIssue(id)
					if err == nil {
						entries[i].Issue = issue
					}
				}
			}

			if jsonOutput {
				return printJSON(entries)
			}

			fmt.Println(ui.FormatWorktreeList(entries))
			return nil
		},
	}
}

// resolveWorktreeBranch tries to turn a branch name into an issue ID.
// Branch names follow the pattern <project>-<number> (e.g., "issues-5").
func resolveWorktreeBranch(branch, project string) string {
	prefix := project + "-"
	if strings.HasPrefix(branch, prefix) {
		return branch
	}
	return ""
}
