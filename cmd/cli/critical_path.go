package main

import (
	"fmt"

	"github.com/scotthaleen/issues/internal/ui"

	"github.com/spf13/cobra"
)

func criticalPathCmd() *cobra.Command {
	var (
		project string
		all     bool
	)

	cmd := &cobra.Command{
		Use:     "critical-path",
		Aliases: []string{"cp"},
		Short:   "Show optimal work order by unblock impact",
		Long: `Shows open issues sorted by how many downstream issues they
transitively unblock. Work the top items first to maximize throughput.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}
			if !all && project == "" {
				project = cfg.Project
			}

			entries, err := c.GetCriticalPath(project)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(entries)
			}
			fmt.Println(ui.FormatCriticalPath(entries))
			return nil
		},
	}
	cmd.Flags().StringVarP(&project, "project", "p", "", "filter by project (default: current)")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "across all projects")
	return cmd
}
