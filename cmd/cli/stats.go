package main

import (
	"fmt"

	"github.com/scotthaleen/issues/internal/ui"

	"github.com/spf13/cobra"
)

func statsCmd() *cobra.Command {
	var (
		project string
		all     bool
	)

	cmd := &cobra.Command{
		Use:   "stats",
		Short: "Show issue statistics",
		Long:  "Counts by status, priority, and type for a project or across all projects.",
		RunE: func(_ *cobra.Command, _ []string) error {
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}
			if !all && project == "" {
				project = cfg.Project
			}

			stats, err := c.GetStats(project)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(stats)
			}
			fmt.Println(ui.FormatStats(stats, project))
			return nil
		},
	}
	cmd.Flags().StringVarP(&project, "project", "p", "", "filter by project (default: current)")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "stats across all projects")
	return cmd
}
