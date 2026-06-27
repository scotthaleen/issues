package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func labelCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "label",
		Short: "Manage issue labels",
		Long:  "Add, remove, or list labels on issues.",
	}

	cmd.AddCommand(labelAddCmd(), labelRmCmd(), labelListCmd())
	return cmd
}

func labelAddCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "add <id> <label>",
		Short: "Add a label to an issue",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			id, err := resolveID(args[0])
			if err != nil {
				return err
			}

			c, err := getClient()
			if err != nil {
				return err
			}

			labels, err := c.AddLabel(id, args[1])
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(labels)
			}
			fmt.Printf("✓ Added label %q to %s  [%s]\n", args[1], id, strings.Join(labels, ", "))
			return nil
		},
	}
}

func labelRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <id> <label>",
		Short: "Remove a label from an issue",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			id, err := resolveID(args[0])
			if err != nil {
				return err
			}

			c, err := getClient()
			if err != nil {
				return err
			}

			if err := c.RemoveLabel(id, args[1]); err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(map[string]string{"status": "removed"})
			}
			fmt.Printf("✓ Removed label %q from %s\n", args[1], id)
			return nil
		},
	}
}

func labelListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list <id>",
		Aliases: []string{"ls"},
		Short:   "List labels on an issue",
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

			labels, err := c.ListLabels(id)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(labels)
			}
			if len(labels) == 0 {
				fmt.Printf("No labels on %s.\n", id)
			} else {
				fmt.Printf("%s: %s\n", id, strings.Join(labels, ", "))
			}
			return nil
		},
	}
}
