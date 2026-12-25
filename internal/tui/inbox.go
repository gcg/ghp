package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/gcg/ghp/internal/model"
)

type tabState int

const (
	tabDashboard tabState = iota
	tabInbox
)

func inboxTabLabelPlain(unreadCount int, loading bool) string {
	if loading && unreadCount == 0 {
		return "Inbox (…)"
	}
	if unreadCount > 0 {
		return fmt.Sprintf("Inbox (%d)", unreadCount)
	}
	return "Inbox"
}

// renderTopTabTitle renders "GitHub Pulse · Dashboard │ Inbox (N)" for the pane top border.
func renderTopTabTitle(active tabState, unreadCount int, loading bool) string {
	brand := styleAccent.Render("GitHub Pulse")
	dot := styleMuted.Render(" · ")
	sep := styleMuted.Render(" │ ")

	dash := styleMuted.Render("Dashboard")
	if active == tabDashboard {
		dash = styleAccent.Render("Dashboard")
	}

	var inbox string
	if active == tabInbox {
		inbox = styleAccent.Render(inboxTabLabelPlain(unreadCount, loading))
	} else {
		inbox = styleMuted.Render("Inbox")
		if loading && unreadCount == 0 {
			inbox += styleMuted.Render(" (…)")
		} else if unreadCount > 0 {
			inbox += " " + styleWarn.Bold(true).Render(fmt.Sprintf("(%d)", unreadCount))
		}
	}

	return brand + dot + dash + sep + inbox
}

// tabClickTarget maps an X coordinate on the top border (Y == 0) to a tab if clicked.
func tabClickTarget(x int, unreadCount int, loading bool) (tabState, bool) {
	// Top border prefix: "╭─ " (3) + "GitHub Pulse · " (15) = 18
	const dashStart = 18
	const dashEnd = dashStart + len("Dashboard") - 1 // 26
	// " │ " is 3 cols => inbox starts at 30
	const inboxStart = dashEnd + 4
	inboxEnd := inboxStart + ansi.StringWidth(inboxTabLabelPlain(unreadCount, loading)) - 1

	if x >= dashStart && x <= dashEnd {
		return tabDashboard, true
	}
	if x >= inboxStart && x <= inboxEnd {
		return tabInbox, true
	}
	return tabDashboard, false
}

func notificationTypeMeta(typ string) (sym string, st lipgloss.Style) {
	switch typ {
	case "PullRequest":
		return "⇄", styleCyan
	case "Issue":
		return "◎", stylePurple
	case "CheckSuite":
		return "×", styleDanger
	case "Discussion":
		return "◈", styleSuccess
	case "Release":
		return "★", styleWarn
	default:
		return "•", styleMuted
	}
}

func notificationStateMeta(n model.Notification) (sym string, st lipgloss.Style, mutedTitle bool) {
	switch n.Type {
	case "PullRequest":
		switch {
		case n.SubjectState == "MERGED":
			return "✓", stylePurple, true
		case n.SubjectState == "CLOSED":
			return "×", styleDanger, true
		case n.IsDraft && n.SubjectState == "OPEN":
			return "◌", styleMuted, true
		case n.SubjectState == "OPEN":
			return "●", styleSuccess, false
		}
	case "Issue":
		switch {
		case n.SubjectState == "CLOSED" && n.StateReason == "NOT_PLANNED":
			return "⊘", styleMuted, true
		case n.SubjectState == "CLOSED":
			return "✓", stylePurple, true
		case n.SubjectState == "OPEN":
			return "●", styleSuccess, false
		}
	}
	return " ", styleMuted, false
}

func notificationReasonMeta(reason string) (label string, st lipgloss.Style) {
	switch reason {
	case "review_requested":
		return "review", styleWarn
	case "mention", "team_mention":
		return "mention", styleCyan
	case "assign":
		return "assigned", stylePurple
	case "ci_activity":
		return "ci", styleDanger
	case "comment":
		return "comment", styleMuted
	case "author":
		return "author", styleMuted
	default:
		if reason == "" {
			return "", styleMuted
		}
		return sanitizeSingleLine(reason), styleMuted
	}
}

func renderInboxBody(snap model.NotificationsSnapshot, selectedIdx int, width int, loading bool, now time.Time) (lines []string, itemLineMap []int) {
	contentWidth := width - 2
	if contentWidth < 10 {
		contentWidth = width
	}

	lines = append(lines, "")
	lines = append(lines, renderSectionHeader("NOTIFICATIONS INBOX", fmt.Sprint(len(snap.Notifications)), "", styleAccent, width))
	lines = append(lines, "")

	if snap.Err != "" {
		errText := sanitizeSingleLine(snap.Err)
		lines = append(lines, styleDanger.Render("  × "+truncateError(errText, width-4)))
		if strings.Contains(strings.ToLower(errText), "gh auth refresh") {
			lines = append(lines, styleMuted.Render("    Press r to refresh after granting the notifications scope."))
		}
		if len(snap.Notifications) == 0 {
			return lines, itemLineMap
		}
		lines = append(lines, "")
	}

	if loading && len(snap.Notifications) == 0 {
		lines = append(lines, styleWarn.Render("  Loading notifications…"))
		return lines, itemLineMap
	}

	if len(snap.Notifications) == 0 {
		lines = append(lines, styleSuccess.Bold(true).Render("  ✓ Inbox zero — all caught up"))
		lines = append(lines, styleMuted.Render("    Press r to refresh, or Tab to return to Dashboard"))
		return lines, itemLineMap
	}

	showReason := width >= 88
	repoCol := 10
	if width >= 100 {
		repoCol = 14
	}
	const reasonCol = 8

	for i, n := range snap.Notifications {
		isSel := i == selectedIdx
		rowStr := renderNotificationRow(n, repoCol, reasonCol, showReason, contentWidth, isSel, now)
		cursor := "  "
		if isSel {
			cursor = styleAccent.Render("▸ ")
		}
		rowFull := cursor + rowStr
		if ansi.StringWidth(rowFull) > width {
			rowFull = ansi.Truncate(rowFull, width, "")
		} else if pad := width - ansi.StringWidth(rowFull); pad > 0 {
			rowFull += strings.Repeat(" ", pad)
		}
		itemLineMap = append(itemLineMap, len(lines))
		lines = append(lines, rowFull)
	}

	return lines, itemLineMap
}

func renderNotificationRow(n model.Notification, repoCol, reasonCol int, showReason bool, width int, isSel bool, now time.Time) string {
	typeSym, typeStyle := notificationTypeMeta(n.Type)
	stateSym, stateStyle, mutedTitle := notificationStateMeta(n)
	repoShort := shortRepoName(n.Repository)
	if ansi.StringWidth(repoShort) > repoCol {
		repoShort = ansi.Truncate(repoShort, repoCol, "…")
	}
	repoPadded := padRight(repoShort, repoCol)
	repoStyled := repoColorStyle(n.Repository).Render(repoPadded)

	agePlain := compactAge(n.UpdatedAt, now)
	reasonLabel, reasonStyle := notificationReasonMeta(n.Reason)
	if ansi.StringWidth(reasonLabel) > reasonCol {
		reasonLabel = ansi.Truncate(reasonLabel, reasonCol, "…")
	}
	reasonPadded := padRight(reasonLabel, reasonCol)

	fixedPrefixW := ansi.StringWidth(typeSym) + 1 + ansi.StringWidth(stateSym) + 1 + ansi.StringWidth(repoPadded) + 1
	fixedSuffixW := 2 + ansi.StringWidth(agePlain)
	if showReason {
		fixedSuffixW += 2 + ansi.StringWidth(reasonPadded)
	}

	maxTitleW := width - fixedPrefixW - fixedSuffixW
	if maxTitleW < 8 {
		maxTitleW = 8
	}

	title := sanitizeSingleLine(n.Title)
	if ansi.StringWidth(title) > maxTitleW {
		title = ansi.Truncate(title, maxTitleW, "…")
	}
	titlePadded := padRight(title, maxTitleW)
	titleStyle := styleRow
	if isSel {
		titleStyle = styleRowSelected
	} else if mutedTitle {
		titleStyle = styleRowMuted
	}
	titleRendered := hyperlink(n.URL, titleStyle.Render(titlePadded))

	var b strings.Builder
	b.WriteString(typeStyle.Render(typeSym))
	b.WriteString(" ")
	if stateSym == " " {
		b.WriteString(" ")
	} else {
		b.WriteString(stateStyle.Render(stateSym))
	}
	b.WriteString(" ")
	b.WriteString(repoStyled)
	b.WriteString(" ")
	b.WriteString(titleRendered)
	if showReason {
		b.WriteString("  ")
		b.WriteString(reasonStyle.Render(reasonPadded))
	}
	b.WriteString("  ")
	b.WriteString(styleMuted.Render(agePlain))
	return b.String()
}

func compactAge(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	s := model.FormatRelativeTime(t, now)
	s = strings.TrimSuffix(s, " ago")
	if s == "just now" {
		return "now"
	}
	return s
}

func removeNotificationByID(list []model.Notification, id string) ([]model.Notification, *model.Notification, int) {
	for i, n := range list {
		if n.ID == id {
			removed := n
			out := make([]model.Notification, 0, len(list)-1)
			out = append(out, list[:i]...)
			out = append(out, list[i+1:]...)
			return out, &removed, i
		}
	}
	return list, nil, -1
}

func insertNotificationAt(list []model.Notification, item model.Notification, idx int) []model.Notification {
	for _, existing := range list {
		if existing.ID == item.ID {
			return list
		}
	}
	if idx < 0 {
		idx = 0
	}
	if idx > len(list) {
		idx = len(list)
	}
	out := make([]model.Notification, 0, len(list)+1)
	out = append(out, list[:idx]...)
	out = append(out, item)
	out = append(out, list[idx:]...)
	return out
}
