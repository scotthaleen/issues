package main

import (
	"fmt"

	"github.com/scotthaleen/issues/internal/store"
	"github.com/scotthaleen/issues/internal/ui"

	"github.com/spf13/cobra"
)

func contextCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "context",
		Short: "Show session context (where was I?)",
		Long: `Dump everything an agent needs at session start:
- Current issue (from .issue file or branch)
- Latest handoff (done/remaining/decisions/uncertain)
- Recent comments
- Top ready issues

This is the first command to run in a new session.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runContext()
		},
	}
}

// contextData aggregates all session orientation info.
type contextData struct {
	CurrentIssue *store.Issue    `json:"current_issue,omitempty"`
	Handoff      *store.Handoff  `json:"latest_handoff,omitempty"`
	Comments     []store.Comment `json:"recent_comments,omitempty"`
	ReadyIssues  []store.Issue   `json:"ready_issues,omitempty"`
}

func runContext() error {
	c, cfg, err := getClientAndConfig()
	if err != nil {
		return err
	}

	data := contextData{}

	// 1. Try to find current issue via multiple fallbacks:
	//    a) .issue file in cwd or parent
	//    b) git branch matching an in_progress issue
	//    c) any in_progress issue in the project
	issueID, _ := findIssueFile()
	if issueID == "" {
		// Fallback: try branch.
		branch, brErr := gitCurrentBranch()
		if brErr == nil && branch != "" && branch != cfg.BaseBranch {
			issue, getErr := c.GetCurrentIssue(cfg.Project, branch)
			if getErr == nil {
				data.CurrentIssue = issue
				issueID = issue.ID
			}
		}
	} else {
		issue, getErr := c.GetIssue(issueID)
		if getErr == nil {
			data.CurrentIssue = issue
		}
	}

	// Fallback: find any in_progress issue in the project.
	if issueID == "" {
		inProgress, listErr := c.ListIssues(cfg.Project, "in_progress", "", "")
		if listErr == nil && len(inProgress) > 0 {
			data.CurrentIssue = &inProgress[0]
			issueID = inProgress[0].ID
		}
	}

	// 2. Get latest handoff for current issue.
	if issueID != "" {
		handoff, _ := c.GetLatestHandoff(issueID)
		data.Handoff = handoff
	}

	// 3. Get recent comments for current issue.
	if issueID != "" {
		comments, _ := c.ListComments(issueID)
		if len(comments) > 5 {
			comments = comments[len(comments)-5:]
		}
		data.Comments = comments
	}

	// 4. Get top ready issues.
	ready, _ := c.ListReady(cfg.Project)
	if len(ready) > 5 {
		ready = ready[:5]
	}
	data.ReadyIssues = ready

	if jsonOutput {
		return printJSON(data)
	}

	fmt.Print(ui.FormatContext(data.CurrentIssue, data.Handoff, data.Comments, data.ReadyIssues))
	return nil
}
