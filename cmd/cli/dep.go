package main

import (
	"fmt"

	"github.com/scotthaleen/issues/internal/ui"

	"github.com/spf13/cobra"
)

func depCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dep",
		Short: "Manage issue dependencies",
		Long:  "Add, remove, or list dependencies between issues.",
	}

	cmd.AddCommand(depAddCmd(), depRmCmd(), depListCmd())
	return cmd
}

func depAddCmd() *cobra.Command {
	var depType string

	cmd := &cobra.Command{
		Use:   "add <from> <to>",
		Short: "Add a dependency (from is blocked by to)",
		Long: `Add a dependency between two issues.

  issues dep add issues-5 issues-8    # issues-5 is blocked by issues-8
  issues dep add 5 8 --type related   # related link between issues`,
		Args: cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			fromID, err := resolveID(args[0])
			if err != nil {
				return err
			}
			toID, err := resolveID(args[1])
			if err != nil {
				return err
			}

			c, err := getClient()
			if err != nil {
				return err
			}

			deps, err := c.AddDependency(fromID, toID, depType)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(deps)
			}
			fmt.Printf("✓ Added %s: %s → %s\n", depType, fromID, toID)
			return nil
		},
	}

	cmd.Flags().StringVarP(&depType, "type", "t", "blocks", "dependency type (blocks|discovered-from|related)")
	return cmd
}

func depRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <from> <to>",
		Short: "Remove a dependency",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			fromID, err := resolveID(args[0])
			if err != nil {
				return err
			}
			toID, err := resolveID(args[1])
			if err != nil {
				return err
			}

			c, err := getClient()
			if err != nil {
				return err
			}

			if err := c.RemoveDependency(fromID, toID); err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(map[string]string{"status": "removed"})
			}
			fmt.Printf("✓ Removed dependency: %s → %s\n", fromID, toID)
			return nil
		},
	}
}

func depListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list <id>",
		Short:   "List dependencies for an issue",
		Aliases: []string{"ls"},
		Args:    cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			id, err := resolveID(args[0])
			if err != nil {
				return err
			}

			c, err := getClient()
			if err != nil {
				return err
			}

			deps, err := c.ListDependencies(id)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(deps)
			}
			fmt.Print(ui.FormatDependencyList(id, deps))
			return nil
		},
	}
}
