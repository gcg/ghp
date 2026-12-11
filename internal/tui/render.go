package tui

import (
	"fmt"
	"strings"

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

	repoLabel := "GHP"
	if snap.RepoContext.Owner != "" && snap.RepoContext.Name != "" {
		repoLabel = snap.RepoContext.Owner + "/" + snap.RepoContext.Name
	}
	bannerLines := RenderBanner(repoLabel, contentWidth)
	for _, bl := range bannerLines {
		lines = append(lines, centerText(bl, width))
	}

	var subParts []string
	if snap.RepoContext.IsGitRepo {
		bInfo := snap.RepoContext.Branch
		if snap.RepoContext.Ahead > 0 || snap.RepoContext.Behind > 0 {
			bInfo += fmt.Sprintf(" ↑%d ↓%d", snap.RepoContext.Ahead, snap.RepoContext.Behind)
		}
		subParts = append(subParts, styleCyan.Render(bInfo))
	}
	if len(subParts) > 0 {
		subLine := strings.Join(subParts, "   ")
		lines = append(lines, centerText(subLine, width))
	}
	lines = append(lines, "")

	globalItemIdx := 0

	isSelected := func(idx int) bool {
		return idx == selectedIdx
	}

	addRow := func(section string, rowText string, url string, isSel bool) {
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
		header := fmt.Sprintf("RECENT PRS (%d)", len(snap.RecentPRs))
		lines = append(lines, styleSection.Render(header))
		if snap.PRsErr != "" {
			lines = append(lines, styleDanger.Render("  Error: "+truncateError(snap.PRsErr, width)))
		}
		if len(snap.RecentPRs) == 0 {
			if snap.PRsErr == "" {
				lines = append(lines, styleMuted.Render("  No recent PRs"))
			}
		} else {
			for _, pr := range snap.RecentPRs {
				isSel := isSelected(globalItemIdx)
				rowStr := renderPRRow(pr, contentWidth, darkBg)
				addRow("recentPRs", rowStr, pr.URL, isSel)
			}
		}
		lines = append(lines, "")
	}

	reviewHeader := fmt.Sprintf("WAITING FOR REVIEW (%d)", len(snap.WaitingForReview))
	lines = append(lines, styleSection.Render(reviewHeader))
	if snap.ReviewsErr != "" {
		lines = append(lines, styleDanger.Render("  Error: "+truncateError(snap.ReviewsErr, width)))
	}
	if len(snap.WaitingForReview) == 0 {
		if snap.ReviewsErr == "" {
			lines = append(lines, styleMuted.Render("  No PRs waiting for your review"))
		}
	} else {
		for _, pr := range snap.WaitingForReview {
			isSel := isSelected(globalItemIdx)
			rowStr := renderReviewRow(pr, contentWidth, darkBg)
			addRow("waitingForReview", rowStr, pr.URL, isSel)
		}
	}
	lines = append(lines, "")

	showIssues := snap.RepoContext.IsGitRepo || strings.TrimSpace(snap.IssuesRepo) != "" || len(snap.AssignedIssues) > 0 || snap.IssuesErr != ""
	if showIssues {
		issueTitle := fmt.Sprintf("ASSIGNED ISSUES (%d)", len(snap.AssignedIssues))
		if issuesRepo := sanitizeSingleLine(snap.IssuesRepo); issuesRepo != "" {
			issueTitle = fmt.Sprintf("ASSIGNED ISSUES · %s (%d)", issuesRepo, len(snap.AssignedIssues))
		}
		lines = append(lines, styleSection.Render(issueTitle))
		if snap.IssuesErr != "" {
			lines = append(lines, styleDanger.Render("  Error: "+truncateError(snap.IssuesErr, width)))
		}
		if len(snap.AssignedIssues) == 0 {
			if snap.IssuesErr == "" {
				lines = append(lines, styleMuted.Render("  No assigned issues"))
			}
		} else {
			for _, issue := range snap.AssignedIssues {
				isSel := isSelected(globalItemIdx)
				rowStr := renderIssueRow(issue, contentWidth, darkBg)
				addRow("assignedIssues", rowStr, issue.URL, isSel)
			}
		}
	}

	return lines, itemLineMap
}

func renderPRRow(pr model.PullRequest, width int, darkBg bool) string {
	stateSym := "●"
	stateStyle := styleSuccess
	if pr.IsDraft {
		stateSym = "◌"
		stateStyle = styleMuted
	} else if pr.State == "MERGED" {
		stateSym = "✔"
		stateStyle = stylePurple
	} else if pr.State == "CLOSED" {
		stateSym = "✕"
		stateStyle = styleDanger
	}

	badges := ""
	if pr.ReviewDecision == "APPROVED" {
		badges += " " + styleSuccess.Render("✓")
	} else if pr.ReviewDecision == "CHANGES_REQUESTED" {
		badges += " " + styleDanger.Render("✗")
	}

	if pr.CheckState == model.CheckSuccess {
		badges += " " + styleSuccess.Render("✓")
	} else if pr.CheckState == model.CheckFailure {
		badges += " " + styleDanger.Render("✗")
	} else if pr.CheckState == model.CheckPending {
		badges += " " + styleWarn.Render("◔")
	}

	author := sanitizeSingleLine(pr.Author)
	title := sanitizeSingleLine(pr.Title)
	authorStr := styleMuted.Render("@" + author)
	fixedPrefixWidth := ansi.StringWidth(stateSym) + 1 + ansi.StringWidth(fmt.Sprintf("#%d", pr.Number)) + 1
	fixedSuffixWidth := ansi.StringWidth(badges) + 1 + ansi.StringWidth("@"+author)

	titleBudget := width - fixedPrefixWidth - fixedSuffixWidth
	if titleBudget < 5 {
		titleBudget = 5
	}
	truncTitle := ansi.Truncate(title, titleBudget, "…")

	numStr := hyperlink(pr.URL, fmt.Sprintf("#%d", pr.Number))
	titleStr := hyperlink(pr.URL, truncTitle)

	leftContent := fmt.Sprintf("%s %s %s%s", stateStyle.Render(stateSym), numStr, titleStr, badges)
	rightContent := authorStr

	return layoutRow(leftContent, rightContent, width)
}

func renderReviewRow(pr model.PullRequest, width int, darkBg bool) string {
	repo := sanitizeSingleLine(pr.Repository)
	repoStyle := repoColorStyle(repo)
	repoStr := repoStyle.Render(repo)
	stateSym := "●"
	stateStyle := styleSuccess
	if pr.IsDraft {
		stateSym = "◌"
		stateStyle = styleMuted
	}

	author := sanitizeSingleLine(pr.Author)
	title := sanitizeSingleLine(pr.Title)
	authorStr := styleMuted.Render("@" + author)
	fixedPrefixWidth := ansi.StringWidth(repo) + 1 + ansi.StringWidth(stateSym) + 1 + ansi.StringWidth(fmt.Sprintf("#%d", pr.Number)) + 1
	fixedSuffixWidth := 1 + ansi.StringWidth("@"+author)

	titleBudget := width - fixedPrefixWidth - fixedSuffixWidth
	if titleBudget < 5 {
		titleBudget = 5
	}
	truncTitle := ansi.Truncate(title, titleBudget, "…")

	numStr := hyperlink(pr.URL, fmt.Sprintf("#%d", pr.Number))
	titleStr := hyperlink(pr.URL, truncTitle)

	leftContent := fmt.Sprintf("%s %s %s %s", repoStr, stateStyle.Render(stateSym), numStr, titleStr)
	rightContent := authorStr

	return layoutRow(leftContent, rightContent, width)
}

func renderIssueRow(issue model.Issue, width int, darkBg bool) string {
	icon := "●"
	iconStyle := styleSuccess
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
	authorStr := styleMuted.Render("@" + author)
	fixedPrefixWidth := ansi.StringWidth(icon) + 1 + ansi.StringWidth(fmt.Sprintf("#%d", issue.Number)) + 1
	fixedSuffixWidth := chipsTextW + 1 + ansi.StringWidth("@"+author)

	titleBudget := width - fixedPrefixWidth - fixedSuffixWidth
	if titleBudget < 5 {
		titleBudget = 5
	}
	truncTitle := ansi.Truncate(title, titleBudget, "…")

	numStr := hyperlink(issue.URL, fmt.Sprintf("#%d", issue.Number))
	titleStr := hyperlink(issue.URL, truncTitle)

	leftContent := fmt.Sprintf("%s %s %s%s", iconStyle.Render(icon), numStr, titleStr, chipsStr)
	rightContent := authorStr

	return layoutRow(leftContent, rightContent, width)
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
