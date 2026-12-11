package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/gcg/ghp/internal/model"
)

type SelectableItem struct {
	Section string
	Title   string
	URL     string
}

func SelectableItems(snap model.Snapshot) []SelectableItem {
	var items []SelectableItem

	if snap.RepoContext.IsGitRepo {
		for _, pr := range snap.RecentPRs {
			items = append(items, SelectableItem{
				Section: "recentPRs",
				Title:   pr.Title,
				URL:     pr.URL,
			})
		}
	}

	for _, pr := range snap.WaitingForReview {
		items = append(items, SelectableItem{
			Section: "waitingForReview",
			Title:   pr.Title,
			URL:     pr.URL,
		})
	}

	showIssues := snap.RepoContext.IsGitRepo || strings.TrimSpace(snap.IssuesRepo) != "" || len(snap.AssignedIssues) > 0 || snap.IssuesErr != ""
	if showIssues {
		for _, issue := range snap.AssignedIssues {
			items = append(items, SelectableItem{
				Section: "assignedIssues",
				Title:   issue.Title,
				URL:     issue.URL,
			})
		}
	}

	return items
}

func renderDashboardBody(snap model.Snapshot, selectedIdx int, width int, darkBg bool) (lines []string, itemLineMap []int) {
	contentWidth := width - 2
	if contentWidth < 10 {
		contentWidth = width
	}

	// Top breathing room inside the pane.
	lines = append(lines, "")

	repoLabel := "GitHub Pulse"
	if snap.RepoContext.Owner != "" && snap.RepoContext.Name != "" {
		repoLabel = snap.RepoContext.Owner + "/" + snap.RepoContext.Name
	} else if snap.RepoContext.Name != "" {
		repoLabel = snap.RepoContext.Name
	}
	bannerLines := RenderBanner(repoLabel, width)
	for _, bl := range bannerLines {
		lines = append(lines, centerText(styleAccent.Render(bl), width))
	}

	var subParts []string
	if snap.RepoContext.Owner != "" && snap.RepoContext.Name != "" {
		subParts = append(subParts, styleMuted.Render(snap.RepoContext.Owner+"/"+snap.RepoContext.Name))
	}
	if snap.RepoContext.IsGitRepo && snap.RepoContext.Branch != "" {
		branchPart := styleCyan.Render(snap.RepoContext.Branch)
		if snap.RepoContext.Ahead > 0 {
			branchPart += " " + styleSuccess.Render(fmt.Sprintf("↑%d", snap.RepoContext.Ahead))
		}
		if snap.RepoContext.Behind > 0 {
			branchPart += " " + styleDanger.Render(fmt.Sprintf("↓%d", snap.RepoContext.Behind))
		}
		if bp := model.FindBranchPR(snap.RepoContext.Branch, snap.RecentPRs); bp != nil {
			_, stStyle, _ := prStatusMeta(*bp)
			branchPart += " " + stStyle.Render(fmt.Sprintf("#%d", bp.Number))
		}
		subParts = append(subParts, branchPart)
	}
	if len(subParts) > 0 {
		subLine := strings.Join(subParts, styleMuted.Render("  ·  "))
		lines = append(lines, centerText(subLine, width))
	}
	lines = append(lines, "")

	globalItemIdx := 0

	isSelected := func(idx int) bool {
		return idx == selectedIdx
	}

	addRow := func(rowText string, isSel bool) {
		cursor := "  "
		if isSel {
			cursor = styleAccent.Render("▸ ")
		}
		rowFull := cursor + rowText
		if ansi.StringWidth(rowFull) > width {
			rowFull = ansi.Truncate(rowFull, width, "")
		} else if pad := width - ansi.StringWidth(rowFull); pad > 0 {
			rowFull += strings.Repeat(" ", pad)
		}
		itemLineMap = append(itemLineMap, len(lines))
		lines = append(lines, rowFull)
		globalItemIdx++
	}

	if snap.RepoContext.IsGitRepo {
		lines = append(lines, renderSectionHeader("RECENT PRS", len(snap.RecentPRs), "", styleSectionPR, width))
		if snap.PRsErr != "" {
			lines = append(lines, styleDanger.Render("  Error: "+truncateError(snap.PRsErr, width)))
		}
		if len(snap.RecentPRs) == 0 {
			if snap.PRsErr == "" {
				lines = append(lines, styleMuted.Render("  No recent PRs"))
			}
		} else {
			numCol := maxPRNumWidth(snap.RecentPRs)
			for _, pr := range snap.RecentPRs {
				isSel := isSelected(globalItemIdx)
				rowStr := renderPRRow(pr, numCol, contentWidth, isSel)
				addRow(rowStr, isSel)
			}
		}
		lines = append(lines, "")
	}

	reviewStyle := styleSection
	if len(snap.WaitingForReview) > 0 {
		reviewStyle = styleSectionReview
	}
	lines = append(lines, renderSectionHeader("WAITING FOR REVIEW", len(snap.WaitingForReview), "", reviewStyle, width))
	if snap.ReviewsErr != "" {
		lines = append(lines, styleDanger.Render("  Error: "+truncateError(snap.ReviewsErr, width)))
	}
	if len(snap.WaitingForReview) == 0 {
		if snap.ReviewsErr == "" {
			lines = append(lines, styleMuted.Render("  No PRs waiting for your review"))
		}
	} else {
		repoCol, numCol := reviewColumnWidths(snap.WaitingForReview)
		for _, pr := range snap.WaitingForReview {
			isSel := isSelected(globalItemIdx)
			rowStr := renderReviewRow(pr, repoCol, numCol, contentWidth, isSel)
			addRow(rowStr, isSel)
		}
	}
	lines = append(lines, "")

	showIssues := snap.RepoContext.IsGitRepo || strings.TrimSpace(snap.IssuesRepo) != "" || len(snap.AssignedIssues) > 0 || snap.IssuesErr != ""
	if showIssues {
		extra := sanitizeSingleLine(snap.IssuesRepo)
		lines = append(lines, renderSectionHeader("ASSIGNED ISSUES", len(snap.AssignedIssues), extra, styleSectionIssue, width))
		if snap.IssuesErr != "" {
			lines = append(lines, styleDanger.Render("  Error: "+truncateError(snap.IssuesErr, width)))
		}
		if len(snap.AssignedIssues) == 0 {
			if snap.IssuesErr == "" {
				lines = append(lines, styleMuted.Render("  No assigned issues"))
			}
		} else {
			numCol := maxIssueNumWidth(snap.AssignedIssues)
			for _, issue := range snap.AssignedIssues {
				isSel := isSelected(globalItemIdx)
				rowStr := renderIssueRow(issue, numCol, contentWidth, darkBg, isSel)
				addRow(rowStr, isSel)
			}
		}
	}

	return lines, itemLineMap
}

func renderSectionHeader(label string, count int, extra string, labelStyle lipgloss.Style, width int) string {
	title := labelStyle.Render(label)
	if extra != "" {
		title += styleMuted.Render(" · " + extra)
	}
	countStr := styleMuted.Render(fmt.Sprintf(" (%d)", count))
	prefix := title + countStr
	prefixW := ansi.StringWidth(prefix)
	ruleLen := width - prefixW - 1
	if ruleLen < 2 {
		return ansi.Truncate(prefix, width, "…")
	}
	return prefix + " " + styleDivider.Render(strings.Repeat("─", ruleLen))
}

func prStatusMeta(pr model.PullRequest) (sym string, stStyle lipgloss.Style, tag string) {
	switch {
	case pr.IsDraft:
		return "◌", styleMuted, "DRAFT "
	case pr.State == "MERGED":
		return "✔", stylePurple, "MERGED"
	case pr.State == "CLOSED":
		return "✕", styleDanger, "CLOSED"
	default:
		return "●", styleSuccess, "OPEN  "
	}
}

func reviewStatusMeta(pr model.PullRequest) (sym string, stStyle lipgloss.Style, mutedTitle bool) {
	switch {
	case pr.IsDraft:
		return "◌", styleMuted, true
	case pr.ReviewDecision == "APPROVED":
		return "✓", styleSuccess, true
	case pr.ReviewDecision == "CHANGES_REQUESTED":
		return "✗", styleDanger, false
	default:
		return "●", styleWarn, false
	}
}

func checkBadge(cs model.CheckState) string {
	switch cs {
	case model.CheckSuccess:
		return " " + styleSuccess.Render("✓")
	case model.CheckFailure:
		return " " + styleDanger.Render("✗")
	case model.CheckPending:
		return " " + styleWarn.Render("◔")
	default:
		return ""
	}
}

func shortRepoName(repo string) string {
	repo = sanitizeSingleLine(repo)
	if idx := strings.LastIndex(repo, "/"); idx >= 0 && idx+1 < len(repo) {
		return repo[idx+1:]
	}
	return repo
}

func maxPRNumWidth(prs []model.PullRequest) int {
	w := 0
	for _, pr := range prs {
		if n := len(fmt.Sprintf("#%d", pr.Number)); n > w {
			w = n
		}
	}
	return w
}

func maxIssueNumWidth(issues []model.Issue) int {
	w := 0
	for _, iss := range issues {
		if n := len(fmt.Sprintf("#%d", iss.Number)); n > w {
			w = n
		}
	}
	return w
}

func reviewColumnWidths(prs []model.PullRequest) (repoCol, numCol int) {
	for _, pr := range prs {
		if rw := ansi.StringWidth(shortRepoName(pr.Repository)); rw > repoCol {
			repoCol = rw
		}
		if nw := len(fmt.Sprintf("#%d", pr.Number)); nw > numCol {
			numCol = nw
		}
	}
	if repoCol > 16 {
		repoCol = 16
	}
	return repoCol, numCol
}

func padRight(s string, width int) string {
	w := ansi.StringWidth(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func renderPRRow(pr model.PullRequest, numCol, width int, isSel bool) string {
	sym, stStyle, tag := prStatusMeta(pr)
	showTag := width >= 54

	badges := ""
	if pr.ReviewDecision == "APPROVED" {
		badges += " " + styleSuccess.Render("✓")
	} else if pr.ReviewDecision == "CHANGES_REQUESTED" {
		badges += " " + styleDanger.Render("✗")
	}
	badges += checkBadge(pr.CheckState)

	author := sanitizeSingleLine(pr.Author)
	title := sanitizeSingleLine(pr.Title)
	authorPlain := ""
	authorStr := ""
	if author != "" {
		authorPlain = "@" + author
		authorStr = styleMuted.Render(authorPlain)
	}

	numPlain := padRight(fmt.Sprintf("#%d", pr.Number), numCol)
	tagW := 0
	if showTag {
		tagW = ansi.StringWidth(tag) + 1
	}
	fixedPrefixWidth := ansi.StringWidth(sym) + 1 + tagW + ansi.StringWidth(numPlain) + 1
	fixedSuffixWidth := ansi.StringWidth(badges)
	if authorPlain != "" {
		fixedSuffixWidth += 1 + ansi.StringWidth(authorPlain)
	}

	titleBudget := width - fixedPrefixWidth - fixedSuffixWidth
	if titleBudget < 5 {
		titleBudget = 5
	}
	truncTitle := ansi.Truncate(title, titleBudget, "…")

	titleStyle := styleRow
	if isSel {
		titleStyle = styleRowSelected
	} else if pr.IsDraft || pr.State == "MERGED" || pr.State == "CLOSED" {
		titleStyle = styleRowMuted
	}

	numStr := hyperlink(pr.URL, stStyle.Render(numPlain))
	titleStr := hyperlink(pr.URL, titleStyle.Render(truncTitle))

	var leftContent string
	if showTag {
		leftContent = fmt.Sprintf("%s %s %s %s%s", stStyle.Render(sym), stStyle.Render(tag), numStr, titleStr, badges)
	} else {
		leftContent = fmt.Sprintf("%s %s %s%s", stStyle.Render(sym), numStr, titleStr, badges)
	}

	return layoutRow(leftContent, authorStr, width)
}

func renderReviewRow(pr model.PullRequest, repoCol, numCol, width int, isSel bool) string {
	repoShort := shortRepoName(pr.Repository)
	repoTrunc := ansi.Truncate(repoShort, repoCol, "…")
	repoPadded := padRight(repoTrunc, repoCol)
	repoStr := repoColorStyle(repoShort).Render(repoPadded)

	sym, stStyle, mutedTitle := reviewStatusMeta(pr)
	badges := checkBadge(pr.CheckState)

	author := sanitizeSingleLine(pr.Author)
	title := sanitizeSingleLine(pr.Title)
	authorPlain := ""
	authorStr := ""
	if author != "" {
		authorPlain = "@" + author
		authorStr = styleMuted.Render(authorPlain)
	}

	numPlain := padRight(fmt.Sprintf("#%d", pr.Number), numCol)
	fixedPrefixWidth := ansi.StringWidth(sym) + 1 + repoCol + 1 + ansi.StringWidth(numPlain) + 1
	fixedSuffixWidth := ansi.StringWidth(badges)
	if authorPlain != "" {
		fixedSuffixWidth += 1 + ansi.StringWidth(authorPlain)
	}

	titleBudget := width - fixedPrefixWidth - fixedSuffixWidth
	if titleBudget < 5 {
		titleBudget = 5
	}
	truncTitle := ansi.Truncate(title, titleBudget, "…")

	titleStyle := styleRow
	if isSel {
		titleStyle = styleRowSelected
	} else if mutedTitle {
		titleStyle = styleRowMuted
	}

	numStr := hyperlink(pr.URL, stStyle.Render(numPlain))
	titleStr := hyperlink(pr.URL, titleStyle.Render(truncTitle))

	leftContent := fmt.Sprintf("%s %s %s %s%s", stStyle.Render(sym), repoStr, numStr, titleStr, badges)
	return layoutRow(leftContent, authorStr, width)
}

func renderIssueRow(issue model.Issue, numCol, width int, darkBg, isSel bool) string {
	icon := "●"
	iconStyle := styleCyan
	isUrgent := false
	for _, lbl := range issue.Labels {
		lname := strings.ToLower(lbl.Name)
		if lname == "bug" || lname == "urgent" || lname == "p0" || lname == "p1" {
			isUrgent = true
		}
	}
	if isUrgent {
		icon = "!"
		iconStyle = styleDanger
	} else if len(issue.Labels) > 0 && issue.Labels[0].Color != "" {
		iconStyle = labelHexStyle(issue.Labels[0].Color, darkBg)
	}

	var labelChips []string
	chipsTextW := 0
	for i, lbl := range issue.Labels {
		if i >= 2 {
			break
		}
		lStyle := labelHexStyle(lbl.Color, darkBg)
		chipText := "[" + sanitizeSingleLine(lbl.Name) + "]"
		labelChips = append(labelChips, lStyle.Render(chipText))
		chipsTextW += ansi.StringWidth(chipText) + 1
	}
	chipsStr := ""
	if len(labelChips) > 0 {
		chipsStr = " " + strings.Join(labelChips, " ")
	}

	author := sanitizeSingleLine(issue.Author)
	title := sanitizeSingleLine(issue.Title)
	authorPlain := ""
	authorStr := ""
	if author != "" {
		authorPlain = "@" + author
		authorStr = styleMuted.Render(authorPlain)
	}

	numPlain := padRight(fmt.Sprintf("#%d", issue.Number), numCol)
	fixedPrefixWidth := ansi.StringWidth(icon) + 1 + ansi.StringWidth(numPlain) + 1
	fixedSuffixWidth := chipsTextW
	if authorPlain != "" {
		fixedSuffixWidth += 1 + ansi.StringWidth(authorPlain)
	}

	titleBudget := width - fixedPrefixWidth - fixedSuffixWidth
	if titleBudget < 5 {
		titleBudget = 5
	}
	truncTitle := ansi.Truncate(title, titleBudget, "…")

	titleStyle := styleRow
	if isSel {
		titleStyle = styleRowSelected
	}

	numStr := hyperlink(issue.URL, iconStyle.Render(numPlain))
	titleStr := hyperlink(issue.URL, titleStyle.Render(truncTitle))

	leftContent := fmt.Sprintf("%s %s %s%s", iconStyle.Render(icon), numStr, titleStr, chipsStr)
	return layoutRow(leftContent, authorStr, width)
}

func sanitizeSingleLine(s string) string {
	s = ansi.Strip(s)
	s = strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func truncateError(errMsg string, width int) string {
	clean := sanitizeSingleLine(errMsg)
	maxW := width - 10
	if maxW < 10 {
		maxW = 10
	}
	return ansi.Truncate(clean, maxW, "…")
}

func centerText(s string, width int) string {
	w := ansi.StringWidth(s)
	if w >= width {
		return ansi.Truncate(s, width, "")
	}
	pad := (width - w) / 2
	return strings.Repeat(" ", pad) + s
}

func layoutRow(left, right string, width int) string {
	leftW := ansi.StringWidth(left)
	rightW := ansi.StringWidth(right)
	if rightW == 0 {
		if leftW > width {
			return ansi.Truncate(left, width, "…")
		}
		return left
	}
	avail := width - rightW - 1
	if avail < 2 {
		avail = 2
	}
	if leftW > avail {
		left = ansi.Truncate(left, avail, "…")
		leftW = ansi.StringWidth(left)
	}
	spaces := width - leftW - rightW
	if spaces < 0 {
		spaces = 0
		left = ansi.Truncate(left, width-rightW, "…")
		leftW = ansi.StringWidth(left)
		spaces = width - leftW - rightW
		if spaces < 0 {
			spaces = 0
		}
	}
	return left + strings.Repeat(" ", spaces) + right
}
