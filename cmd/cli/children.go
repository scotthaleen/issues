package main

import (
	"fmt"

	"github.com/scotthaleen/issues/internal/ui"

	"github.com/spf13/cobra"
)

func childrenCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "children <id>",
		Short: "List subtasks of an epic/parent issue",
		Long: `List all issues whose parent_id matches the given issue.

Useful for checking epic progress:
  issues children issues-41
  issues children 41`,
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

			children, err := c.ListChildren(id)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(children)
			}

			if len(children) == 0 {
				fmt.Printf("No subtasks for %s.\n", id)
				return nil
			}

			fmt.Println(ui.FormatIssueList(children))
			return nil
		},
	}
}
