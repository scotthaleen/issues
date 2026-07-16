// Package ui provides styled terminal output for the CLI using lipgloss.
// Uses nerd font icons and colored priority/status/type badges.
package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/scotthaleen/issues/internal/store"

	"github.com/charmbracelet/lipgloss"
)

// --- Colors ---

var (
	colorRed     = lipgloss.Color("#ff5f56")
	colorOrange  = lipgloss.Color("#ffbd2e")
	colorYellow  = lipgloss.Color("#e5c07b")
	colorGreen   = lipgloss.Color("#98c379")
	colorBlue    = lipgloss.Color("#61afef")
	colorPurple  = lipgloss.Color("#c678dd")
	colorCyan    = lipgloss.Color("#56b6c2")
	colorDim     = lipgloss.Color("#5c6370")
	colorFg      = lipgloss.Color("#abb2bf")
	colorBrightW = lipgloss.Color("#ffffff")
)

// --- Styles ---

var (
	idStyle = lipgloss.NewStyle().Foreground(colorCyan).Bold(true)

	titleStyle    = lipgloss.NewStyle().Foreground(colorFg)
	dimStyle      = lipgloss.NewStyle().Foreground(colorDim)
	branchStyle   = lipgloss.NewStyle().Foreground(colorPurple)
	worktreeStyle = lipgloss.NewStyle().Foreground(colorDim).Italic(true)
)

// --- Nerd Font Icons ---

const (
	iconOpen       = "○"
	iconInProgress = "●"
	iconClosed     = "✓"
	iconBug        = "" // nf-fa-bug
	iconFeature    = "" // nf-cod-lightbulb
	iconTask       = "" // nf-fa-check_square
	iconEpic       = "" // nf-fa-bolt
	iconChore      = "" // nf-fa-wrench
	iconPriority   = "●"
	iconBranch     = "" // nf-dev-git_branch
	iconFolder     = "" // nf-fa-folder_open
	iconComment    = "" // nf-fa-comment
	iconCalendar   = "" // nf-fa-calendar
	iconProgress   = "" // nf-fa-play
	iconDecision   = "" // nf-fa-check
	iconBlocker    = "" // nf-fa-ban
)

// --- Priority ---

func priorityColor(p int) lipgloss.Color {
	switch p {
	case 0:
		return colorRed
	case 1:
		return colorOrange
	case 2:
		return colorYellow
	case 3:
		return colorGreen
	default:
		return colorDim
	}
}

func priorityLabel(p int) string {
	names := map[int]string{0: "P0", 1: "P1", 2: "P2", 3: "P3", 4: "P4"}
	name := names[p]
	if name == "" {
		name = fmt.Sprintf("P%d", p)
	}
	c := priorityColor(p)
	return lipgloss.NewStyle().Foreground(c).Bold(true).Render(iconPriority + " " + name)
}

// --- Status ---

func statusIcon(s string) string {
	switch s {
	case "open":
		return lipgloss.NewStyle().Foreground(colorBlue).Render(iconOpen)
	case "in_progress":
		return lipgloss.NewStyle().Foreground(colorOrange).Render(iconInProgress)
	case "closed":
		return lipgloss.NewStyle().Foreground(colorGreen).Render(iconClosed)
	default:
		return lipgloss.NewStyle().Foreground(colorDim).Render(iconOpen)
	}
}

func statusLabel(s string) string {
	switch s {
	case "open":
		return lipgloss.NewStyle().Foreground(colorBlue).Render("open")
	case "in_progress":
		return lipgloss.NewStyle().Foreground(colorOrange).Bold(true).Render("in progress")
	case "closed":
		return lipgloss.NewStyle().Foreground(colorGreen).Render("closed")
	default:
		return dimStyle.Render(s)
	}
}

// --- Type ---

func typeIcon(t string) string {
	switch t {
	case "bug":
		return lipgloss.NewStyle().Foreground(colorRed).Render(iconBug)
	case "feature":
		return lipgloss.NewStyle().Foreground(colorPurple).Render(iconFeature)
	case "task":
		return lipgloss.NewStyle().Foreground(colorBlue).Render(iconTask)
	case "epic":
		return lipgloss.NewStyle().Foreground(colorOrange).Render(iconEpic)
	case "chore":
		return lipgloss.NewStyle().Foreground(colorDim).Render(iconChore)
	default:
		return dimStyle.Render(t)
	}
}

func typeLabel(t string) string {
	return typeIcon(t) + " " + dimStyle.Render(t)
}

// --- Time ---

func relativeTime(iso string) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return iso
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return t.Format("2006-01-02")
	}
}

// --- Public formatters ---

// FormatIssueRow renders a single issue as a styled line for list output.
// When displayed in a list, prefer FormatIssueList which aligns columns.
func FormatIssueRow(i store.Issue) string {
	icon := statusIcon(i.Status)
	id := idStyle.Render(i.ID)
	priority := priorityLabel(i.Priority)
	itype := typeLabel(i.IssueType)
	title := titleStyle.Render(i.Title)

	return fmt.Sprintf("%s %s  %s  %s  %s", icon, id, priority, itype, title)
}

// padRight pads a rendered (possibly ANSI-styled) string to the given visual
// width by appending spaces. Uses lipgloss.Width to measure visible width.
func padRight(rendered string, width int) string {
	w := lipgloss.Width(rendered)
	if w >= width {
		return rendered
	}
	return rendered + strings.Repeat(" ", width-w)
}

// formatIssueRowAligned renders a single issue row with columns padded to the
// given widths (visual character count, not byte count).
func formatIssueRowAligned(i store.Issue, idWidth, typeWidth int) string {
	icon := statusIcon(i.Status)
	id := padRight(idStyle.Render(i.ID), idWidth)
	priority := priorityLabel(i.Priority)
	itype := padRight(typeLabel(i.IssueType), typeWidth)
	title := titleStyle.Render(i.Title)

	return fmt.Sprintf("%s %s  %s  %s  %s", icon, id, priority, itype, title)
}

// FormatIssueList renders a list of issues with aligned columns.
func FormatIssueList(issues []store.Issue) string {
	if len(issues) == 0 {
		return dimStyle.Render("No issues found.")
	}

	// First pass: compute max visual widths for variable-length columns.
	maxID, maxType := 0, 0
	for _, i := range issues {
		if w := lipgloss.Width(idStyle.Render(i.ID)); w > maxID {
			maxID = w
		}
		if w := lipgloss.Width(typeLabel(i.IssueType)); w > maxType {
			maxType = w
		}
	}

	// Second pass: render rows with aligned columns.
	lines := make([]string, 0, len(issues))
	for _, i := range issues {
		lines = append(lines, formatIssueRowAligned(i, maxID, maxType))
	}
	return strings.Join(lines, "\n")
}

// FormatLabelBadge renders a single label as a styled badge.
func FormatLabelBadge(label string) string {
	return lipgloss.NewStyle().
		Foreground(colorPurple).
		Render("⏿ " + label)
}

// FormatIssueDetail renders a full issue detail view.
func FormatIssueDetail(issue *store.Issue) string {
	var b strings.Builder

	// Header line: status icon + ID + priority + type + status label
	header := fmt.Sprintf(
		"%s %s  %s  %s  %s",
		statusIcon(issue.Status),
		idStyle.Render(issue.ID),
		priorityLabel(issue.Priority),
		typeLabel(issue.IssueType),
		statusLabel(issue.Status),
	)
	b.WriteString(header + "\n")

	// Title
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(colorBrightW).Render(issue.Title) + "\n")

	// Description
	if issue.Description != nil && *issue.Description != "" {
		b.WriteString("\n" + titleStyle.Render(*issue.Description) + "\n")
	}

	b.WriteString("\n")

	// Metadata
	if issue.Owner != nil && *issue.Owner != "" {
		b.WriteString(dimStyle.Render("  Owner    ") + titleStyle.Render(*issue.Owner) + "\n")
	}
	if issue.Branch != nil && *issue.Branch != "" {
		b.WriteString(dimStyle.Render("  "+iconBranch+" Branch  ") + branchStyle.Render(*issue.Branch) + "\n")
	}
	if issue.Worktree != nil && *issue.Worktree != "" {
		b.WriteString(dimStyle.Render("  "+iconFolder+" Path    ") + worktreeStyle.Render(*issue.Worktree) + "\n")
	}
	if issue.ParentID != nil && *issue.ParentID != "" {
		b.WriteString(dimStyle.Render("  Parent   ") + idStyle.Render(*issue.ParentID) + "\n")
	}
	if issue.CloseReason != nil && *issue.CloseReason != "" {
		b.WriteString(dimStyle.Render("  Reason   ") + titleStyle.Render(*issue.CloseReason) + "\n")
	}
	if len(issue.Labels) > 0 {
		badges := make([]string, len(issue.Labels))
		for i, l := range issue.Labels {
			badges[i] = FormatLabelBadge(l)
		}
		b.WriteString(dimStyle.Render("  Labels   ") + strings.Join(badges, "  ") + "\n")
	}

	// Timestamps
	created := dimStyle.Render("  "+iconCalendar+" Created  ") + dimStyle.Render(relativeTime(issue.CreatedAt))
	b.WriteString(created)
	if issue.ClosedAt != nil && *issue.ClosedAt != "" {
		b.WriteString(dimStyle.Render("  │  Closed ") + dimStyle.Render(relativeTime(*issue.ClosedAt)))
	}
	b.WriteString("\n")

	return b.String()
}

// --- Critical Path ---

// FormatCriticalPath renders the critical path (issues sorted by unblock impact).
func FormatCriticalPath(entries []store.CriticalPathEntry) string {
	if len(entries) == 0 {
		return dimStyle.Render("No open issues.")
	}

	var b strings.Builder
	unblockStyle := lipgloss.NewStyle().Foreground(colorOrange).Bold(true)

	for _, e := range entries {
		row := FormatIssueRow(e.Issue)
		if e.UnblockCount > 0 {
			fmt.Fprintf(&b, "%s  %s\n", row,
				unblockStyle.Render(fmt.Sprintf("unblocks %d", e.UnblockCount)))
		} else {
			b.WriteString(row)
			b.WriteString("\n")
		}
	}

	return b.String()
}

// FormatComment renders a single comment with type-specific icon.
func FormatComment(c store.Comment) string {
	author := c.Author
	if author == "" {
		author = "anonymous"
	}
	icon, label := commentTypeIcon(c.CommentType)
	var header string
	if label != "" {
		header = fmt.Sprintf(
			"%s %s  %s  %s",
			icon, label,
			lipgloss.NewStyle().Foreground(colorCyan).Render(author),
			dimStyle.Render(relativeTime(c.CreatedAt)),
		)
	} else {
		header = fmt.Sprintf(
			"%s %s  %s",
			icon,
			lipgloss.NewStyle().Foreground(colorCyan).Render(author),
			dimStyle.Render(relativeTime(c.CreatedAt)),
		)
	}
	body := "  " + titleStyle.Render(c.Body)
	return header + "\n" + body
}

// commentTypeIcon returns the icon and styled label for a comment type.
func commentTypeIcon(ct string) (string, string) {
	switch ct {
	case "progress":
		return lipgloss.NewStyle().Foreground(colorBlue).Render(iconProgress),
			lipgloss.NewStyle().Foreground(colorBlue).Render("progress")
	case "decision":
		return lipgloss.NewStyle().Foreground(colorGreen).Render(iconDecision),
			lipgloss.NewStyle().Foreground(colorGreen).Render("decision")
	case "blocker":
		return lipgloss.NewStyle().Foreground(colorRed).Render(iconBlocker),
			lipgloss.NewStyle().Foreground(colorRed).Render("blocker")
	default:
		return dimStyle.Render(iconComment), ""
	}
}

// FormatCommentList renders a list of comments.
func FormatCommentList(comments []store.Comment) string {
	if len(comments) == 0 {
		return dimStyle.Render("No comments.")
	}
	var lines []string
	for _, c := range comments {
		lines = append(lines, FormatComment(c))
	}
	return strings.Join(lines, "\n\n")
}

// FormatCreated renders the "created" confirmation.
func FormatCreated(issue *store.Issue) string {
	return fmt.Sprintf(
		"%s Created %s %s",
		lipgloss.NewStyle().Foreground(colorGreen).Render("✓"),
		idStyle.Render(issue.ID),
		dimStyle.Render(issue.Title),
	)
}

// FormatClosed renders the "closed" confirmation.
func FormatClosed(issue *store.Issue) string {
	return fmt.Sprintf(
		"%s Closed %s %s",
		lipgloss.NewStyle().Foreground(colorGreen).Render("✓"),
		idStyle.Render(issue.ID),
		dimStyle.Render(issue.Title),
	)
}

// FormatReopened renders the "reopened" confirmation.
func FormatReopened(issue *store.Issue) string {
	return fmt.Sprintf(
		"%s Reopened %s %s",
		lipgloss.NewStyle().Foreground(colorBlue).Render("○"),
		idStyle.Render(issue.ID),
		dimStyle.Render(issue.Title),
	)
}

// FormatUpdated renders the "updated" confirmation.
func FormatUpdated(issue *store.Issue) string {
	return fmt.Sprintf(
		"%s Updated %s %s %s",
		lipgloss.NewStyle().Foreground(colorBlue).Render("~"),
		idStyle.Render(issue.ID),
		dimStyle.Render(issue.Title),
		statusLabel(issue.Status),
	)
}

// FormatDependencyList renders a dependency list for an issue.
func FormatDependencyList(issueID string, deps *store.DependencyList) string {
	var b strings.Builder

	total := len(deps.BlockedBy) + len(deps.Blocking) + len(deps.Related)
	if total == 0 {
		return dimStyle.Render("No dependencies for " + issueID + ".\n")
	}

	if len(deps.BlockedBy) > 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(colorRed).Bold(true).Render("Blocked by") + "\n")
		for _, d := range deps.BlockedBy {
			fmt.Fprintf(&b, "  %s %s  %s\n", statusIcon(d.Status), idStyle.Render(d.IssueID), dimStyle.Render(d.Title))
		}
		b.WriteString("\n")
	}

	if len(deps.Blocking) > 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(colorOrange).Bold(true).Render("Blocking") + "\n")
		for _, d := range deps.Blocking {
			fmt.Fprintf(&b, "  %s %s  %s\n", statusIcon(d.Status), idStyle.Render(d.IssueID), dimStyle.Render(d.Title))
		}
		b.WriteString("\n")
	}

	if len(deps.Related) > 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(colorCyan).Bold(true).Render("Related") + "\n")
		for _, d := range deps.Related {
			fmt.Fprintf(&b, "  %s %s  %s\n", statusIcon(d.Status), idStyle.Render(d.IssueID), dimStyle.Render(d.Title))
		}
		b.WriteString("\n")
	}

	return b.String()
}

// FormatHandoff renders a single handoff with labeled sections.
func FormatHandoff(h *store.Handoff) string {
	var b strings.Builder

	labelStyle := lipgloss.NewStyle().Foreground(colorCyan).Bold(true)
	bodyStyle := lipgloss.NewStyle().Foreground(colorFg)

	header := fmt.Sprintf("Handoff on %s", idStyle.Render(h.IssueID))
	if h.Author != nil && *h.Author != "" {
		header += " by " + dimStyle.Render(*h.Author)
	}
	header += "  " + dimStyle.Render(relativeTime(h.CreatedAt))
	b.WriteString(header + "\n\n")

	sections := []struct {
		label string
		value *string
	}{
		{"Done", h.Done},
		{"Remaining", h.Remaining},
		{"Decisions", h.Decisions},
		{"Uncertain", h.Uncertain},
	}

	for _, s := range sections {
		if s.value != nil && *s.value != "" {
			b.WriteString(labelStyle.Render(s.label) + "\n")
			b.WriteString("  " + bodyStyle.Render(*s.value) + "\n\n")
		}
	}

	return b.String()
}

// FormatHandoffList renders a list of handoffs.
func FormatHandoffList(handoffs []store.Handoff) string {
	if len(handoffs) == 0 {
		return dimStyle.Render("No handoffs recorded.\n")
	}

	var b strings.Builder
	for i := range handoffs {
		b.WriteString(FormatHandoff(&handoffs[i]))
		if i < len(handoffs)-1 {
			b.WriteString(dimStyle.Render("───") + "\n\n")
		}
	}
	return b.String()
}

// FormatContext renders the full session orientation dump.
func FormatContext(current *store.Issue, handoff *store.Handoff, comments []store.Comment, ready []store.Issue) string {
	sectionStyle := lipgloss.NewStyle().Foreground(colorCyan).Bold(true)
	separator := dimStyle.Render("─────────────────────────────────────────") + "\n"

	var b strings.Builder

	// --- Current Issue ---
	if current != nil {
		b.WriteString(sectionStyle.Render("Current Issue") + "\n")
		b.WriteString(FormatIssueDetail(current))
		b.WriteString(separator)
	} else {
		b.WriteString(sectionStyle.Render("Current Issue") + "\n")
		b.WriteString(dimStyle.Render("  No active issue (run 'issues start <id>' or 'issues claim <id>')") + "\n\n")
		b.WriteString(separator)
	}

	// --- Latest Handoff ---
	if handoff != nil {
		b.WriteString(sectionStyle.Render("Latest Handoff") + "\n")
		b.WriteString(FormatHandoff(handoff))
		b.WriteString(separator)
	}

	// --- Recent Comments ---
	if len(comments) > 0 {
		b.WriteString(sectionStyle.Render("Recent Comments") + "\n")
		for _, c := range comments {
			author := dimStyle.Render("anonymous")
			if c.Author != "" {
				author = dimStyle.Render(c.Author)
			}
			b.WriteString(fmt.Sprintf("  %s %s  %s\n", author, dimStyle.Render(relativeTime(c.CreatedAt)), c.Body) + "\n")
		}
		b.WriteString(separator)
	}

	// --- Ready Queue ---
	if len(ready) > 0 {
		b.WriteString(sectionStyle.Render("Ready Queue") + "\n")
		b.WriteString(FormatIssueList(ready))
	} else {
		b.WriteString(sectionStyle.Render("Ready Queue") + "\n")
		b.WriteString(dimStyle.Render("  No ready issues.") + "\n")
	}

	return b.String()
}

// FormatCommentAdded renders the "comment added" confirmation.
func FormatCommentAdded(issueID string, _ *store.Comment) string {
	return fmt.Sprintf(
		"%s Comment added to %s",
		lipgloss.NewStyle().Foreground(colorGreen).Render(iconComment),
		idStyle.Render(issueID),
	)
}

// --- Worktree list ---

// WorktreeEntry holds a git worktree paired with its linked issue (if any).
type WorktreeEntry struct {
	Path   string       `json:"path"`
	Branch string       `json:"branch"`
	Issue  *store.Issue `json:"issue,omitempty"`
}

// FormatWorktreeList renders a list of active worktrees with linked issues.
func FormatWorktreeList(entries []WorktreeEntry) string {
	if len(entries) == 0 {
		return dimStyle.Render("No active worktrees.")
	}

	var b strings.Builder
	for i, e := range entries {
		if i > 0 {
			b.WriteString("\n")
		}

		// Line 1: branch + issue info.
		branch := branchStyle.Render(e.Branch)
		if e.Issue != nil {
			icon := statusIcon(e.Issue.Status)
			id := idStyle.Render(e.Issue.ID)
			priority := priorityLabel(e.Issue.Priority)
			title := titleStyle.Render(e.Issue.Title)
			fmt.Fprintf(&b, "%s %s  %s  %s  %s", icon, id, priority, branch, title)
		} else {
			fmt.Fprintf(&b, "  %s  %s", branch, dimStyle.Render("(no linked issue)"))
		}

		// Line 2: path.
		fmt.Fprintf(&b, "\n   %s", worktreeStyle.Render(e.Path))
	}

	return b.String()
}

// --- Tree ---

// TreeNode represents an issue and its children in a hierarchy.
type TreeNode struct {
	Issue    store.Issue `json:"issue"`
	Children []*TreeNode `json:"children,omitempty"`
}

// FormatIssueTree renders a tree hierarchy with tree-drawing characters.
func FormatIssueTree(node *TreeNode) string {
	var b strings.Builder
	b.WriteString(FormatIssueRow(node.Issue))
	b.WriteString("\n")
	formatTreeChildren(&b, node.Children, "")
	return b.String()
}

func formatTreeChildren(b *strings.Builder, children []*TreeNode, prefix string) {
	for i, child := range children {
		isLast := i == len(children)-1
		connector := "├── "
		childPrefix := "│   "
		if isLast {
			connector = "└── "
			childPrefix = "    "
		}
		b.WriteString(prefix + dimStyle.Render(connector))
		b.WriteString(FormatIssueRow(child.Issue))
		b.WriteString("\n")
		if len(child.Children) > 0 {
			formatTreeChildren(b, child.Children, prefix+childPrefix)
		}
	}
}

// --- Board ---

// FormatBoard renders a kanban-style board grouped by status.
// Closed issues are capped at the 5 most recent.
func FormatBoard(inProgress, open, closed []store.Issue) string {
	var b strings.Builder

	sectionHeader := lipgloss.NewStyle().Bold(true).Foreground(colorBrightW)
	sectionLine := lipgloss.NewStyle().Foreground(colorDim)

	renderSection := func(title string, issues []store.Issue) {
		b.WriteString(sectionHeader.Render(title))
		fmt.Fprintf(&b, "  %s\n", dimStyle.Render(fmt.Sprintf("(%d)", len(issues))))
		b.WriteString(sectionLine.Render(strings.Repeat("─", 50)))
		b.WriteString("\n")
		if len(issues) == 0 {
			fmt.Fprintf(&b, "  %s\n", dimStyle.Render("(none)"))
		} else {
			for _, i := range issues {
				b.WriteString(FormatIssueRow(i))
				b.WriteString("\n")
			}
		}
	}

	renderSection(iconInProgress+" In Progress", inProgress)
	b.WriteString("\n")
	renderSection(iconOpen+" Open", open)

	// Cap closed at 5 most recent.
	if len(closed) > 0 {
		b.WriteString("\n")
		shown := closed
		if len(shown) > 5 {
			shown = shown[:5]
		}
		renderSection(iconClosed+" Recently Closed", shown)
		if len(closed) > 5 {
			fmt.Fprintf(&b, "  %s\n", dimStyle.Render(fmt.Sprintf("... and %d more", len(closed)-5)))
		}
	}

	return b.String()
}

// --- Stats ---

// FormatStats renders project statistics.
func FormatStats(stats *store.ProjectStats, project string) string {
	var b strings.Builder
	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(colorBrightW)
	labelStyle := lipgloss.NewStyle().Foreground(colorFg)
	valueStyle := lipgloss.NewStyle().Foreground(colorCyan).Bold(true)

	title := "All Projects"
	if project != "" {
		title = project
	}
	fmt.Fprintf(&b, "%s\n\n", headerStyle.Render(title+" Stats"))

	// Status counts.
	fmt.Fprintf(
		&b, "  %s %s   %s %s   %s %s   %s %s\n",
		labelStyle.Render("Open:"), valueStyle.Render(fmt.Sprintf("%d", stats.Open)),
		labelStyle.Render("In Progress:"), valueStyle.Render(fmt.Sprintf("%d", stats.InProgress)),
		labelStyle.Render("Closed:"), valueStyle.Render(fmt.Sprintf("%d", stats.Closed)),
		labelStyle.Render("Total:"), valueStyle.Render(fmt.Sprintf("%d", stats.Total)),
	)

	// Closed last 7 days.
	fmt.Fprintf(
		&b, "  %s %s\n",
		labelStyle.Render("Closed (7d):"), valueStyle.Render(fmt.Sprintf("%d", stats.ClosedLast7)),
	)

	// Priority breakdown (open issues only).
	if len(stats.ByPriority) > 0 {
		b.WriteString("\n")
		fmt.Fprintf(&b, "  %s ", labelStyle.Render("By Priority:"))
		first := true
		for i := 0; i < 5; i++ {
			if count, ok := stats.ByPriority[i]; ok && count > 0 {
				if !first {
					b.WriteString("  ")
				}
				pri := priorityLabel(i)
				fmt.Fprintf(&b, "%s %s", pri, dimStyle.Render(fmt.Sprintf("×%d", count)))
				first = false
			}
		}
		b.WriteString("\n")
	}

	// Type breakdown (open issues only).
	if len(stats.ByType) > 0 {
		fmt.Fprintf(&b, "  %s ", labelStyle.Render("By Type:"))
		first := true
		for _, t := range []string{"bug", "feature", "task", "epic", "chore"} {
			if count, ok := stats.ByType[t]; ok && count > 0 {
				if !first {
					b.WriteString("  ")
				}
				fmt.Fprintf(&b, "%s %s", typeLabel(t), dimStyle.Render(fmt.Sprintf("×%d", count)))
				first = false
			}
		}
		b.WriteString("\n")
	}

	return b.String()
}
