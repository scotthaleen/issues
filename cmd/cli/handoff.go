package main

import (
	"fmt"

	"github.com/scotthaleen/issues/internal/store"
	"github.com/scotthaleen/issues/internal/ui"

	"github.com/spf13/cobra"
)

func handoffCmd() *cobra.Command {
	var (
		done      string
		remaining string
		decisions string
		uncertain string
	)

	cmd := &cobra.Command{
		Use:   "handoff <id>",
		Short: "Record a structured session handoff on an issue",
		Long: `Capture session state at a boundary point with structured fields.
At least one of --done, --remaining, --decision, or --uncertain is required.

Example:
  issues handoff issues-36 \
    --done "Implemented store and server layers" \
    --remaining "CLI command and tests" \
    --decision "Used dedicated table instead of comment type" \
    --uncertain "Should handoff auto-close the issue?"`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if done == "" && remaining == "" && decisions == "" && uncertain == "" {
				return fmt.Errorf("at least one of --done, --remaining, --decision, or --uncertain is required")
			}

			id, err := resolveID(args[0])
			if err != nil {
				return err
			}
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}

			author := detectAuthor(cfg.Owner)

			p := store.CreateHandoffParams{
				IssueID: id,
			}
			if done != "" {
				p.Done = &done
			}
			if remaining != "" {
				p.Remaining = &remaining
			}
			if decisions != "" {
				p.Decisions = &decisions
			}
			if uncertain != "" {
				p.Uncertain = &uncertain
			}
			if author != "" {
				p.Author = &author
			}

			handoff, err := c.CreateHandoff(p)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(handoff)
			}
			fmt.Print(ui.FormatHandoff(handoff))
			return nil
		},
	}

	cmd.Flags().StringVar(&done, "done", "", "what was completed this session")
	cmd.Flags().StringVar(&remaining, "remaining", "", "what still needs to be done")
	cmd.Flags().StringVar(&decisions, "decision", "", "decisions made during this session")
	cmd.Flags().StringVar(&uncertain, "uncertain", "", "things that are uncertain or need clarification")
	return cmd
}

func handoffsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "handoffs <id>",
		Short: "List handoffs for an issue",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			id, err := resolveID(args[0])
			if err != nil {
				return err
			}
			c, err := getClient()
			if err != nil {
				return err
			}

			handoffs, err := c.ListHandoffs(id)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(handoffs)
			}
			fmt.Print(ui.FormatHandoffList(handoffs))
			return nil
		},
	}
}
