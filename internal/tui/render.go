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

// dashboardSection is one rendered section: pinned lines (an error, if any) stay
// put under the header while rows scroll. itemCount is 0 when rows only holds a
// placeholder such as "No recent PRs".
type dashboardSection struct {
	label     string
	extra     string
	style     lipgloss.Style
	pinned    []string
	rows      []string
	itemCount int
}

type dashboardContent struct {
	banner   []string
	subtitle []string
	sections []dashboardSection
}

// dashboardChrome selects which non-essential lines surround the sections.
type dashboardChrome struct {
	padding    bool
	banner     bool
	subtitle   bool
	separators bool
}

type dashboardLayout struct {
	lines       []string
	itemLineMap []int // line of each selectable item, -1 when scrolled out of its section
	windowed    bool  // sections scroll individually instead of the whole body
	sectionTops []int
	rowHeights  []int
	offsets     [3]int
}

var fullDashboardChrome = dashboardChrome{padding: true, banner: true, subtitle: true, separators: true}

// compactDashboardChrome lists progressively denser layouts, tried in order
// until every section can show at least minRows rows.
var compactDashboardChrome = []struct {
	chrome  dashboardChrome
	minRows int
}{
	{fullDashboardChrome, 2},
	{dashboardChrome{banner: true, subtitle: true, separators: true}, 2},
	{dashboardChrome{banner: true, subtitle: true}, 2},
	{dashboardChrome{subtitle: true, separators: true}, 2},
	{dashboardChrome{subtitle: true}, 2},
	{dashboardChrome{subtitle: true}, 1},
	{dashboardChrome{}, 1},
}

func renderDashboardBody(snap model.Snapshot, selectedIdx int, width int, darkBg bool) (lines []string, itemLineMap []int) {
	l := renderDashboardContent(snap, selectedIdx, width, darkBg).compose(width, fullDashboardChrome, nil, [3]int{})
	return l.lines, l.itemLineMap
}

// layout fits the dashboard into height lines. When the full body is too tall,
// each section becomes its own scroll window. If even one row per section does
// not fit, it returns the full body for the caller to scroll as a whole.
func (d dashboardContent) layout(width, height int, offsets [3]int) dashboardLayout {
	full := d.compose(width, fullDashboardChrome, nil, [3]int{})
	if len(full.lines) <= height {
		return full
	}
	for _, c := range compactDashboardChrome {
		heights := make([]int, len(d.sections))
		for i, s := range d.sections {
			heights[i] = min(c.minRows, len(s.rows))
		}
		spare := height - len(d.compose(width, c.chrome, heights, offsets).lines)
		if spare < 0 {
			continue
		}
		// Hand out the remaining lines evenly to sections that still hide rows.
		for grew := true; grew && spare > 0; {
			grew = false
			for i, s := range d.sections {
				if spare > 0 && heights[i] < len(s.rows) {
					heights[i]++
					spare--
					grew = true
				}
			}
		}
		l := d.compose(width, c.chrome, heights, offsets)
		l.windowed = true
		return l
	}
	return full
}

// compose joins the content into lines, showing heights[i] rows of section i
// starting at offsets[i]. Nil heights shows every row.
func (d dashboardContent) compose(width int, chrome dashboardChrome, heights []int, offsets [3]int) dashboardLayout {
	var l dashboardLayout
	if chrome.padding {
		l.lines = append(l.lines, "")
	}
	if chrome.banner {
		l.lines = append(l.lines, d.banner...)
	}
	if chrome.subtitle {
		l.lines = append(l.lines, d.subtitle...)
	}
	if chrome.padding {
		l.lines = append(l.lines, "")
	}
	for i, s := range d.sections {
		if i > 0 && chrome.separators {
			l.lines = append(l.lines, "")
		}
		h := len(s.rows)
		if heights != nil {
			h = heights[i]
		}
		off := max(0, min(offsets[i], len(s.rows)-h))
		l.offsets[i] = off
		l.rowHeights = append(l.rowHeights, h)
		l.sectionTops = append(l.sectionTops, len(l.lines))

		count := fmt.Sprint(s.itemCount)
		if h > 0 && h < len(s.rows) {
			count = fmt.Sprintf("%d-%d/%d", off+1, off+h, s.itemCount)
		}
		l.lines = append(l.lines, renderSectionHeader(s.label, count, s.extra, s.style, width))
		l.lines = append(l.lines, s.pinned...)
		for r := 0; r < s.itemCount; r++ {
			line := -1
			if r >= off && r < off+h {
				line = len(l.lines) + r - off
			}
			l.itemLineMap = append(l.itemLineMap, line)
		}
		l.lines = append(l.lines, s.rows[off:off+h]...)
	}
	return l
}

func renderDashboardContent(snap model.Snapshot, selectedIdx int, width int, darkBg bool) dashboardContent {
	var d dashboardContent
	contentWidth := width - 2
	if contentWidth < 10 {
		contentWidth = width
	}

	repoLabel := "GitHub Pulse"
	if snap.RepoContext.Owner != "" && snap.RepoContext.Name != "" {
		repoLabel = snap.RepoContext.Owner + "/" + snap.RepoContext.Name
	} else if snap.RepoContext.Name != "" {
		repoLabel = snap.RepoContext.Name
	}
	bannerLines := RenderBanner(repoLabel, width)
	for _, bl := range bannerLines {
		d.banner = append(d.banner, centerText(styleAccent.Render(bl), width))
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
		d.subtitle = append(d.subtitle, centerText(subLine, width))
	}
	globalItemIdx := 0

	addSection := func(label, extra string, style lipgloss.Style, errMsg, emptyMsg string, count int, renderRow func(i int, isSel bool) string) {
		s := dashboardSection{label: label, extra: extra, style: style, itemCount: count}
		if errMsg != "" {
			s.pinned = append(s.pinned, styleDanger.Render("  Error: "+truncateError(errMsg, width)))
		} else if count == 0 {
			s.rows = append(s.rows, styleMuted.Render("  "+emptyMsg))
		}
		for i := range count {
			isSel := globalItemIdx == selectedIdx
			cursor := "  "
			if isSel {
				cursor = styleAccent.Render("▸ ")
			}
			s.rows = append(s.rows, padRight(ansi.Truncate(cursor+renderRow(i, isSel), width, ""), width))
			globalItemIdx++
		}
		d.sections = append(d.sections, s)
	}

	if snap.RepoContext.IsGitRepo {
		numCol := maxPRNumWidth(snap.RecentPRs)
		addSection("RECENT PRS", "", styleSectionPR, snap.PRsErr, "No recent PRs", len(snap.RecentPRs), func(i int, isSel bool) string {
			return renderPRRow(snap.RecentPRs[i], numCol, contentWidth, isSel)
		})
	}

	reviewStyle := styleSection
	if len(snap.WaitingForReview) > 0 {
		reviewStyle = styleSectionReview
	}
	repoCol, reviewNumCol := reviewColumnWidths(snap.WaitingForReview)
	addSection("WAITING FOR REVIEW", "", reviewStyle, snap.ReviewsErr, "No PRs waiting for your review", len(snap.WaitingForReview), func(i int, isSel bool) string {
		return renderReviewRow(snap.WaitingForReview[i], repoCol, reviewNumCol, contentWidth, isSel)
	})

	showIssues := snap.RepoContext.IsGitRepo || strings.TrimSpace(snap.IssuesRepo) != "" || len(snap.AssignedIssues) > 0 || snap.IssuesErr != ""
	if showIssues {
		numCol := maxIssueNumWidth(snap.AssignedIssues)
		addSection("ASSIGNED ISSUES", sanitizeSingleLine(snap.IssuesRepo), styleSectionIssue, snap.IssuesErr, "No assigned issues", len(snap.AssignedIssues), func(i int, isSel bool) string {
			return renderIssueRow(snap.AssignedIssues[i], numCol, contentWidth, darkBg, isSel)
		})
	}

	return d
}

func renderSectionHeader(label, count string, extra string, labelStyle lipgloss.Style, width int) string {
	title := labelStyle.Render(label)
	if extra != "" {
		title += styleMuted.Render(" · " + extra)
	}
	countStr := styleMuted.Render(fmt.Sprintf(" (%s)", count))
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
		return "✓", stylePurple, "MERGED"
	case pr.State == "CLOSED":
		return "×", styleDanger, "CLOSED"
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
		return "×", styleDanger, false
	default:
		return "●", styleWarn, false
	}
}

func checkBadge(cs model.CheckState) string {
	switch cs {
	case model.CheckSuccess:
		return " " + styleSuccess.Render("✓")
	case model.CheckFailure:
		return " " + styleDanger.Render("×")
	case model.CheckPending:
		return " " + styleWarn.Render("○")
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
		badges += " " + styleDanger.Render("×")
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
	chipsStr := strings.Join(labelChips, " ")
	title := sanitizeSingleLine(issue.Title)

	numPlain := padRight(fmt.Sprintf("#%d", issue.Number), numCol)
	fixedPrefixWidth := ansi.StringWidth(icon) + 1 + ansi.StringWidth(numPlain) + 1
	fixedSuffixWidth := 0
	if chipsTextW > 0 {
		fixedSuffixWidth = chipsTextW + 1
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

	leftContent := fmt.Sprintf("%s %s %s", iconStyle.Render(icon), numStr, titleStr)
	return layoutRow(leftContent, chipsStr, width)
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
