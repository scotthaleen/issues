package main

import (
	"fmt"

	"github.com/scotthaleen/issues/internal/store"
	"github.com/scotthaleen/issues/internal/ui"

	"github.com/spf13/cobra"
)

func boardCmd() *cobra.Command {
	var (
		project string
		all     bool
	)

	cmd := &cobra.Command{
		Use:   "board",
		Short: "Kanban-style board grouped by status",
		Long:  "Shows issues grouped by status: in_progress, open, and recently closed.",
		RunE: func(_ *cobra.Command, _ []string) error {
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}
			if !all && project == "" {
				project = cfg.Project
			}

			// Fetch all three status groups.
			inProgress, err := c.ListIssues(project, "in_progress", "", "")
			if err != nil {
				return err
			}
			open, err := c.ListIssues(project, "open", "", "")
			if err != nil {
				return err
			}
			closed, err := c.ListIssues(project, "closed", "", "")
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(map[string][]store.Issue{
					"in_progress": inProgress,
					"open":        open,
					"closed":      closed,
				})
			}

			fmt.Println(ui.FormatBoard(inProgress, open, closed))
			return nil
		},
	}
	cmd.Flags().StringVarP(&project, "project", "p", "", "filter by project (default: current)")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "show all projects")
	return cmd
}
