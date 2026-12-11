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

	showIssues := snap.RepoContext.IsGitRepo || strings.TrimSpace(snap.RepoContext.Name) != "" || len(snap.AssignedIssues) > 0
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
	// 1. Banner & Subtitle
	repoLabel := "GHP"
	if snap.RepoContext.Owner != "" && snap.RepoContext.Name != "" {
		repoLabel = snap.RepoContext.Owner + "/" + snap.RepoContext.Name
	}
	bannerLines := RenderBanner(repoLabel, width)
	for _, bl := range bannerLines {
		lines = append(lines, centerText(bl, width))
	}

	// Subtitle parts: owner/repo   branch ↑ahead ↓behind #branchPR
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
	lines = append(lines, "") // blank separator

	globalItemIdx := 0

	// Helper to check if item is selected
	isSelected := func(idx int) bool {
		return idx == selectedIdx
	}

	// Helper to add row
	addRow := func(section string, rowText string, url string, isSel bool) {
		cursor := "  "
		if isSel {
			cursor = styleAccent.Render("▸ ")
		}
		itemLineMap = append(itemLineMap, len(lines))
		lines = append(lines, cursor+rowText)
		globalItemIdx++
	}

	// 2. Recent PRs Section
	if snap.RepoContext.IsGitRepo {
		header := fmt.Sprintf("RECENT PRS (%d)", len(snap.RecentPRs))
		lines = append(lines, styleSection.Render(header))
		if snap.PRsErr != "" {
			lines = append(lines, styleDanger.Render("  Error: "+snap.PRsErr))
		} else if len(snap.RecentPRs) == 0 {
			lines = append(lines, styleMuted.Render("  No recent PRs"))
		} else {
			for _, pr := range snap.RecentPRs {
				isSel := isSelected(globalItemIdx)
				rowStr := renderPRRow(pr, width, darkBg)
				addRow("recentPRs", rowStr, pr.URL, isSel)
			}
		}
		lines = append(lines, "")
	}

	// 3. Waiting For Review Section
	reviewHeader := fmt.Sprintf("WAITING FOR REVIEW (%d)", len(snap.WaitingForReview))
	lines = append(lines, styleSection.Render(reviewHeader))
	if snap.ReviewsErr != "" {
		lines = append(lines, styleDanger.Render("  Error: "+snap.ReviewsErr))
	} else if len(snap.WaitingForReview) == 0 {
		lines = append(lines, styleMuted.Render("  No PRs waiting for your review"))
	} else {
		for _, pr := range snap.WaitingForReview {
			isSel := isSelected(globalItemIdx)
			rowStr := renderReviewRow(pr, width, darkBg)
			addRow("waitingForReview", rowStr, pr.URL, isSel)
		}
	}
	lines = append(lines, "")

	// 4. Assigned Issues Section
	showIssues := snap.RepoContext.IsGitRepo || strings.TrimSpace(snap.RepoContext.Name) != "" || len(snap.AssignedIssues) > 0
	if showIssues {
		issueTitle := fmt.Sprintf("ASSIGNED ISSUES (%d)", len(snap.AssignedIssues))
		lines = append(lines, styleSection.Render(issueTitle))
		if snap.IssuesErr != "" {
			lines = append(lines, styleDanger.Render("  Error: "+snap.IssuesErr))
		} else if len(snap.AssignedIssues) == 0 {
			lines = append(lines, styleMuted.Render("  No assigned issues"))
		} else {
			for _, issue := range snap.AssignedIssues {
				isSel := isSelected(globalItemIdx)
				rowStr := renderIssueRow(issue, width, darkBg)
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

	numStr := hyperlink(pr.URL, fmt.Sprintf("#%d", pr.Number))
	titleStr := hyperlink(pr.URL, pr.Title)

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

	authorStr := styleMuted.Render("@" + pr.Author)

	leftContent := fmt.Sprintf("%s %s %s%s", stateStyle.Render(stateSym), numStr, titleStr, badges)
	rightContent := authorStr

	return layoutRow(leftContent, rightContent, width)
}

func renderReviewRow(pr model.PullRequest, width int, darkBg bool) string {
	repoStyle := repoColorStyle(pr.Repository)
	repoStr := repoStyle.Render(pr.Repository)
	stateSym := "●"
	stateStyle := styleSuccess
	if pr.IsDraft {
		stateSym = "◌"
		stateStyle = styleMuted
	}

	numStr := hyperlink(pr.URL, fmt.Sprintf("#%d", pr.Number))
	titleStr := hyperlink(pr.URL, pr.Title)
	authorStr := styleMuted.Render("@" + pr.Author)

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

	numStr := hyperlink(issue.URL, fmt.Sprintf("#%d", issue.Number))
	titleStr := hyperlink(issue.URL, issue.Title)

	var labelChips []string
	for i, lbl := range issue.Labels {
		if i >= 2 {
			break
		}
		lStyle := labelHexStyle(lbl.Color, darkBg)
		labelChips = append(labelChips, lStyle.Render("["+lbl.Name+"]"))
	}
	chipsStr := ""
	if len(labelChips) > 0 {
		chipsStr = " " + strings.Join(labelChips, " ")
	}

	leftContent := fmt.Sprintf("%s %s %s%s", iconStyle.Render(icon), numStr, titleStr, chipsStr)
	rightContent := styleMuted.Render("@" + issue.Author)

	return layoutRow(leftContent, rightContent, width)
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
	if avail < 10 {
		avail = 10
	}
	if leftW > avail {
		left = ansi.Truncate(left, avail, "…")
		leftW = ansi.StringWidth(left)
	}
	spaces := width - leftW - rightW
	if spaces < 1 {
		spaces = 1
	}
	return left + strings.Repeat(" ", spaces) + right
}
