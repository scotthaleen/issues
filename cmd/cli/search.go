package main

import (
	"fmt"
	"strings"

	"github.com/scotthaleen/issues/internal/ui"

	"github.com/spf13/cobra"
)

func searchCmd() *cobra.Command {
	var (
		project string
		all     bool
	)

	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Full-text search across issues",
		Long: `Search issue titles and descriptions using FTS5.

Supports standard FTS5 query syntax:
  issues search bug              # simple term
  issues search "fix error"      # phrase match
  issues search "sqlite OR fts"  # boolean operators`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}
			if !all && project == "" {
				project = cfg.Project
			}

			query := strings.Join(args, " ")
			issues, err := c.SearchIssues(query, project)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(issues)
			}
			if len(issues) == 0 {
				fmt.Println("No results.")
				return nil
			}
			fmt.Println(ui.FormatIssueList(issues))
			return nil
		},
	}
	cmd.Flags().StringVarP(&project, "project", "p", "", "filter by project (default: current)")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "search across all projects")
	return cmd
}
