// issues is the CLI client for the issue tracker.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/scotthaleen/issues/internal/client"
	"github.com/scotthaleen/issues/internal/config"
	"github.com/scotthaleen/issues/internal/store"
	"github.com/scotthaleen/issues/internal/ui"
	"github.com/scotthaleen/issues/internal/versioninfo"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var jsonOutput bool

// buildRootCmd constructs the full cobra command tree. Used by main() and
// by init.go to generate shell completions from the real command set.
func buildRootCmd() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "issues",
		Short: "Issue tracker CLI",
		Long:  "Lightweight issue tracker CLI. Tip: alias i=issues",
	}

	rootCmd.PersistentFlags().BoolVar(&jsonOutput, "json", false, "output JSON")

	rootCmd.AddCommand(
		versionCmd(),
		healthCmd(),
		listCmd(),
		readyCmd(),
		nextCmd(),
		showCmd(),
		createCmd(),
		updateCmd(),
		closeCmd(),
		deleteCmd(),
		reopenCmd(),
		commentCmd(),
		logCmd(),
		commentsCmd(),
		handoffCmd(),
		handoffsCmd(),
		claimCmd(),
		openCmd(),
		startCmd(),
		doneCmd(),
		currentCmd(),
		contextCmd(),
		boardCmd(),
		criticalPathCmd(),
		statsCmd(),
		searchCmd(),
		childrenCmd(),
		treeCmd(),
		depCmd(),
		labelCmd(),
		cleanupCmd(),
		worktreesCmd(),
		initCmd(),
		doctorCmd(),
	)

	return rootCmd
}

func main() {
	rootCmd := buildRootCmd()

	// Respect ISSUE_JSON=1 env var.
	if os.Getenv("ISSUE_JSON") == "1" {
		jsonOutput = true
	}

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// --- Commands ---

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version info",
		Run: func(_ *cobra.Command, _ []string) {
			fmt.Println(versioninfo.String())
		},
	}
}

func healthCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "health",
		Short: "Check server health",
		RunE: func(_ *cobra.Command, _ []string) error {
			c, err := getClient()
			if err != nil {
				return err
			}
			result, err := c.Health()
			if err != nil {
				return fmt.Errorf("server unreachable: %w", err)
			}
			return printJSON(result)
		},
	}
}

func listCmd() *cobra.Command {
	var (
		status  string
		project string
		label   string
		owner   string
		all     bool
		deleted bool
	)

	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List issues",
		RunE: func(_ *cobra.Command, _ []string) error {
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}
			if !all && project == "" {
				project = cfg.Project
			}
			if deleted {
				status = "deleted"
			}

			issues, err := c.ListIssues(project, status, label, owner)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(issues)
			}
			fmt.Println(ui.FormatIssueList(issues))
			return nil
		},
	}
	cmd.Flags().StringVarP(&status, "status", "s", "open,in_progress", "filter by status (open|in_progress|closed, comma-separated)")
	cmd.Flags().StringVarP(&project, "project", "p", "", "filter by project (default: current)")
	cmd.Flags().StringVarP(&label, "label", "l", "", "filter by label")
	cmd.Flags().StringVar(&owner, "owner", "", "filter by owner/assignee")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "list issues across all projects")
	cmd.Flags().BoolVarP(&deleted, "deleted", "d", false, "show only soft-deleted issues")
	return cmd
}

func nextCmd() *cobra.Command {
	var (
		project string
		all     bool
	)

	cmd := &cobra.Command{
		Use:   "next",
		Short: "Show the next issue to work on",
		Long:  "Returns the highest-priority open issue with no unresolved blockers.",
		RunE: func(_ *cobra.Command, _ []string) error {
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}
			if !all && project == "" {
				project = cfg.Project
			}

			issue, err := c.GetNext(project)
			if err != nil {
				return fmt.Errorf("no ready issues found")
			}

			if jsonOutput {
				return printJSON(issue)
			}
			fmt.Print(ui.FormatIssueDetail(issue))
			return nil
		},
	}
	cmd.Flags().StringVarP(&project, "project", "p", "", "filter by project (default: current)")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "search across all projects")
	return cmd
}

func readyCmd() *cobra.Command {
	var (
		project string
		all     bool
	)

	cmd := &cobra.Command{
		Use:   "ready",
		Short: "List issues ready to work on (no unresolved blockers)",
		RunE: func(_ *cobra.Command, _ []string) error {
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}
			if !all && project == "" {
				project = cfg.Project
			}

			issues, err := c.ListReady(project)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(issues)
			}
			fmt.Println(ui.FormatIssueList(issues))
			return nil
		},
	}
	cmd.Flags().StringVarP(&project, "project", "p", "", "filter by project (default: current)")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "list across all projects")
	return cmd
}

func openCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "open <id>",
		Short: "Print worktree path for an issue",
		Long: `Print the worktree path for an issue so you can cd into it.

Usage: cd $(issues open <id>)`,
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
			issue, err := c.GetIssue(id)
			if err != nil {
				return err
			}
			if issue.Worktree == nil || *issue.Worktree == "" {
				return fmt.Errorf("issue %s has no worktree (use 'issues start %s' first)", id, id)
			}
			fmt.Println(*issue.Worktree)
			return nil
		},
	}
}

func showCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <id>",
		Short: "Show issue details",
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
			issue, err := c.GetIssue(id)
			if err != nil {
				return err
			}
			if jsonOutput {
				return printJSON(issue)
			}
			fmt.Print(ui.FormatIssueDetail(issue))
			return nil
		},
	}
}

func claimCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "claim <id>",
		Short: "Claim an issue (lightweight start, no worktree)",
		Long: `Set an issue to in_progress with yourself as owner.
No git branch or worktree is created — just status and owner are updated.
Use this when you're already in the right directory or don't need isolation.`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			id, err := resolveID(args[0])
			if err != nil {
				return err
			}
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}

			owner := detectAuthor(cfg.Owner)
			issue, err := c.ClaimIssue(id, owner)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(issue)
			}
			fmt.Printf("✓ Claimed %s %s\n", issue.ID, issue.Title)
			if owner != "" {
				fmt.Printf("  Owner: %s\n", owner)
			}
			return nil
		},
	}
}

func createCmd() *cobra.Command {
	var priority int
	var issueType, description, project, discoveredFrom, parent string
	var labels []string

	cmd := &cobra.Command{
		Use:     "create <title>",
		Aliases: []string{"new"},
		Short:   "Create a new issue",
		Args:    cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}
			if project == "" {
				project = cfg.Project
			}
			if project == "" {
				return fmt.Errorf("project is required (set in .issues/config.yaml or use --project)")
			}

			params := store.CreateIssueParams{
				Project: project,
				Title:   args[0],
			}
			if description != "" {
				params.Description = &description
			}
			params.Priority = &priority
			if issueType != "" {
				params.IssueType = &issueType
			}
			if parent != "" {
				parentID, resolveErr := resolveID(parent)
				if resolveErr != nil {
					return resolveErr
				}
				params.ParentID = &parentID
			}

			issue, err := c.CreateIssue(params)
			if err != nil {
				return err
			}

			// Add labels if specified.
			for _, lbl := range labels {
				if _, labelErr := c.AddLabel(issue.ID, lbl); labelErr != nil {
					fmt.Printf("  ! Could not add label %q: %s\n", lbl, labelErr)
				}
			}

			// Add discovered-from dependency if specified.
			if discoveredFrom != "" {
				fromID, resolveErr := resolveID(discoveredFrom)
				if resolveErr != nil {
					return resolveErr
				}
				if _, depErr := c.AddDependency(issue.ID, fromID, "discovered-from"); depErr != nil {
					fmt.Printf("  ! Could not add discovered-from dep: %s\n", depErr)
				}
			}

			if jsonOutput {
				return printJSON(issue)
			}
			fmt.Println(ui.FormatCreated(issue))
			if parent != "" && issue.ParentID != nil {
				fmt.Printf("  Parent: %s\n", *issue.ParentID)
			}
			if len(labels) > 0 {
				fmt.Printf("  Labels: %s\n", strings.Join(labels, ", "))
			}
			if discoveredFrom != "" {
				fmt.Printf("  Discovered from %s\n", discoveredFrom)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&priority, "priority", 2, "priority (0=critical, 1=high, 2=medium, 3=low, 4=backlog)")
	cmd.Flags().StringVarP(&issueType, "type", "t", "task", "issue type (bug|feature|task|epic|chore)")
	cmd.Flags().StringVarP(&description, "description", "d", "", "issue description")
	cmd.Flags().StringVarP(&project, "project", "p", "", "project (default: current)")
	cmd.Flags().StringVar(&parent, "parent", "", "parent issue ID (for epic subtasks)")
	cmd.Flags().StringVar(&discoveredFrom, "discovered-from", "", "source issue ID this was discovered from")
	cmd.Flags().StringSliceVarP(&labels, "label", "l", nil, "add labels (repeatable, or comma-separated)")
	return cmd
}

func updateCmd() *cobra.Command {
	var title, description, status, issueType, owner string
	var priority int
	var prioritySet bool

	cmd := &cobra.Command{
		Use:   "update <id> [id...]",
		Short: "Update one or more issues",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			c, err := getClient()
			if err != nil {
				return err
			}

			params := store.UpdateIssueParams{}
			if title != "" {
				params.Title = &title
			}
			if description != "" {
				params.Description = &description
			}
			if status != "" {
				params.Status = &status
			}
			if issueType != "" {
				params.IssueType = &issueType
			}
			if owner != "" {
				params.Owner = &owner
			}
			if prioritySet {
				params.Priority = &priority
			}

			var results []*store.Issue
			var errors []string
			for _, raw := range args {
				id, resolveErr := resolveID(raw)
				if resolveErr != nil {
					errors = append(errors, fmt.Sprintf("%s: %s", raw, resolveErr))
					continue
				}
				issue, updateErr := c.UpdateIssue(id, params)
				if updateErr != nil {
					errors = append(errors, fmt.Sprintf("%s: %s", id, updateErr))
					continue
				}
				results = append(results, issue)
			}

			if jsonOutput {
				return printJSON(results)
			}
			for _, issue := range results {
				fmt.Println(ui.FormatUpdated(issue))
			}
			for _, e := range errors {
				fmt.Printf("  ! %s\n", e)
			}
			if len(errors) > 0 && len(results) == 0 {
				return fmt.Errorf("all update operations failed")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "new title")
	cmd.Flags().StringVarP(&description, "description", "d", "", "new description")
	cmd.Flags().StringVarP(&status, "status", "s", "", "new status")
	cmd.Flags().StringVarP(&issueType, "type", "t", "", "new type")
	cmd.Flags().StringVar(&owner, "owner", "", "new owner")
	cmd.Flags().IntVar(&priority, "priority", 0, "new priority")
	cmd.PreRun = func(_ *cobra.Command, _ []string) {
		cmd.Flags().Visit(func(f *pflag.Flag) {
			if f.Name == "priority" {
				prioritySet = true
			}
		})
	}
	return cmd
}

func closeCmd() *cobra.Command {
	var reason string

	cmd := &cobra.Command{
		Use:   "close <id> [id...]",
		Short: "Close one or more issues",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			c, err := getClient()
			if err != nil {
				return err
			}

			var results []*store.Issue
			var errors []string
			for _, raw := range args {
				id, err := resolveID(raw)
				if err != nil {
					errors = append(errors, fmt.Sprintf("%s: %s", raw, err))
					continue
				}
				issue, err := c.CloseIssue(id, reason)
				if err != nil {
					errors = append(errors, fmt.Sprintf("%s: %s", id, err))
					continue
				}
				results = append(results, issue)
			}

			if jsonOutput {
				return printJSON(results)
			}
			for _, issue := range results {
				fmt.Println(ui.FormatClosed(issue))
			}
			for _, e := range errors {
				fmt.Printf("  ! %s\n", e)
			}
			if len(errors) > 0 && len(results) == 0 {
				return fmt.Errorf("all close operations failed")
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&reason, "reason", "r", "", "close reason")
	return cmd
}

func deleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <id> [id...]",
		Short: "Soft-delete one or more issues",
		Long: `Soft-delete issues (sets deleted_at, hidden from all queries by default).
Deleted issues are not permanently removed and can be found with 'issues list --deleted'.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			c, err := getClient()
			if err != nil {
				return err
			}

			var results []*store.Issue
			var errors []string
			for _, raw := range args {
				id, err := resolveID(raw)
				if err != nil {
					errors = append(errors, fmt.Sprintf("%s: %s", raw, err))
					continue
				}
				issue, err := c.DeleteIssue(id)
				if err != nil {
					errors = append(errors, fmt.Sprintf("%s: %s", id, err))
					continue
				}
				results = append(results, issue)
			}

			if jsonOutput {
				return printJSON(results)
			}
			for _, issue := range results {
				fmt.Printf("✗ Deleted %s %s\n", issue.ID, issue.Title)
			}
			for _, e := range errors {
				fmt.Printf("  ! %s\n", e)
			}
			if len(errors) > 0 && len(results) == 0 {
				return fmt.Errorf("all delete operations failed")
			}
			return nil
		},
	}
}

func reopenCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "reopen <id> [id...]",
		Short: "Reopen one or more closed issues",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			c, err := getClient()
			if err != nil {
				return err
			}

			var results []*store.Issue
			var errors []string
			for _, raw := range args {
				id, err := resolveID(raw)
				if err != nil {
					errors = append(errors, fmt.Sprintf("%s: %s", raw, err))
					continue
				}
				issue, err := c.ReopenIssue(id)
				if err != nil {
					errors = append(errors, fmt.Sprintf("%s: %s", id, err))
					continue
				}
				results = append(results, issue)
			}

			if jsonOutput {
				return printJSON(results)
			}
			for _, issue := range results {
				fmt.Println(ui.FormatReopened(issue))
			}
			for _, e := range errors {
				fmt.Printf("  ! %s\n", e)
			}
			if len(errors) > 0 && len(results) == 0 {
				return fmt.Errorf("all reopen operations failed")
			}
			return nil
		},
	}
}

func commentCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "comment <id> <body>",
		Short: "Add a comment to an issue",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			id, err := resolveID(args[0])
			if err != nil {
				return err
			}
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}

			author := detectAuthor(cfg.Owner)
			comment, err := c.AddComment(id, args[1], author, "comment")
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(comment)
			}
			fmt.Println(ui.FormatCommentAdded(id, comment))
			return nil
		},
	}
}

func logCmd() *cobra.Command {
	var decision, blocker bool

	cmd := &cobra.Command{
		Use:   "log <id> <message>",
		Short: "Add a typed log entry to an issue",
		Long: `Add a typed log entry (progress, decision, or blocker) to an issue.

Default type is progress. Use --decision or --blocker to override.`,
		Args: cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			id, err := resolveID(args[0])
			if err != nil {
				return err
			}
			c, cfg, err := getClientAndConfig()
			if err != nil {
				return err
			}

			commentType := "progress"
			switch {
			case decision:
				commentType = "decision"
			case blocker:
				commentType = "blocker"
			}

			author := detectAuthor(cfg.Owner)
			comment, err := c.AddComment(id, args[1], author, commentType)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(comment)
			}
			fmt.Println(ui.FormatCommentAdded(id, comment))
			return nil
		},
	}
	cmd.Flags().BoolVar(&decision, "decision", false, "log as a decision")
	cmd.Flags().BoolVar(&blocker, "blocker", false, "log as a blocker")
	return cmd
}

func commentsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "comments <id>",
		Short: "List comments on an issue",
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

			comments, err := c.ListComments(id)
			if err != nil {
				return err
			}

			if jsonOutput {
				return printJSON(comments)
			}
			fmt.Println(ui.FormatCommentList(comments))
			return nil
		},
	}
}

// --- Helpers ---

func getClient() (*client.Client, error) {
	cfg, err := config.LoadClient()
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}
	if cfg.Server == "" {
		return nil, fmt.Errorf("no server configured (set ISSUE_SERVER or create .issues/config.yaml)")
	}
	return client.New(cfg.Server, cfg.Token), nil
}

func getClientAndConfig() (*client.Client, *config.ClientConfig, error) {
	cfg, err := config.LoadClient()
	if err != nil {
		return nil, nil, fmt.Errorf("loading config: %w", err)
	}
	if cfg.Server == "" {
		return nil, nil, fmt.Errorf("no server configured (set ISSUE_SERVER or create .issues/config.yaml)")
	}
	return client.New(cfg.Server, cfg.Token), cfg, nil
}

// detectAuthor returns the comment author. Prefers the config owner,
// falls back to git config user.name, then LOGNAME/USER env vars.
func detectAuthor(configOwner string) string {
	if configOwner != "" {
		return configOwner
	}
	out, err := exec.Command("git", "config", "user.name").Output()
	if err == nil {
		if name := strings.TrimSpace(string(out)); name != "" {
			return name
		}
	}
	if name := os.Getenv("LOGNAME"); name != "" {
		return name
	}
	if name := os.Getenv("USER"); name != "" {
		return name
	}
	return ""
}

// resolveID expands a bare numeric ID like "22" to "project-22" using the
// current project from config. Already-prefixed IDs pass through unchanged.
func resolveID(raw string) (string, error) {
	// If it's already prefixed (contains a dash followed by a number), use as-is.
	if idx := strings.LastIndex(raw, "-"); idx > 0 {
		if _, err := strconv.Atoi(raw[idx+1:]); err == nil {
			return raw, nil
		}
	}

	// If it's a bare number, prefix with project.
	if _, err := strconv.Atoi(raw); err == nil {
		cfg, err := config.LoadClient()
		if err != nil || cfg.Project == "" {
			return "", fmt.Errorf("bare ID %q requires a project (set in .issues/config.yaml)", raw)
		}
		return cfg.Project + "-" + raw, nil
	}

	return raw, nil
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
