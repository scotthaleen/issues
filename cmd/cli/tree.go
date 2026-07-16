package main

import (
	"fmt"

	"github.com/scotthaleen/issues/internal/store"
	"github.com/scotthaleen/issues/internal/ui"

	"github.com/spf13/cobra"
)

func treeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "tree <id>",
		Short: "Show parent-child hierarchy for an issue",
		Long: `Display the issue tree starting from the given root.

Shows the issue and all its descendants as an indented tree:
  issues tree issues-41
  issues tree 41`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			id, err := resolveID(args[0])
			if err != nil {
				return err
			}

			c, err := getClient()
			if err != nil {
				return err
			}

			// Fetch the root issue.
			root, err := c.GetIssue(id)
			if err != nil {
				return fmt.Errorf("getting issue: %w", err)
			}

			// Build tree recursively.
			tree := buildTree(c, root)

			if jsonOutput {
				return printJSON(tree)
			}

			fmt.Print(ui.FormatIssueTree(tree))
			return nil
		},
	}
}

// buildTree recursively fetches children to build a tree node.
func buildTree(c interface {
	ListChildren(string) ([]store.Issue, error)
}, issue *store.Issue,
) *ui.TreeNode {
	node := &ui.TreeNode{Issue: *issue}

	children, err := c.ListChildren(issue.ID)
	if err != nil || len(children) == 0 {
		return node
	}

	for i := range children {
		child := buildTree(c, &children[i])
		node.Children = append(node.Children, child)
	}

	return node
}
