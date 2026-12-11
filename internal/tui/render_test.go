package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/gcg/ghp/internal/model"
)

func TestRenderTitledPaneWidth(t *testing.T) {
	tests := []struct {
		name    string
		left    string
		right   string
		body    string
		width   int
		height  int
		focused bool
	}{
		{"narrow 60x10", "RECENT PRS", "3", "some body content", 60, 10, false},
		{"wide 120x20", "WAITING FOR REVIEW", "5", "wide body content here", 120, 20, true},
		{"unicode cjk narrow 60x10", "日本語タイトル 🚀", "12345", "CJK body 測試日本語", 60, 10, false},
		{"very narrow 30x10 with long title", "VERY LONG TITLE THAT SHOULD TRUNCATE SAFELY", "meta", "body", 30, 10, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := renderTitledPane(tt.left, tt.right, tt.body, tt.width, tt.height, tt.focused)
			lines := strings.Split(res, "\n")
			for i, line := range lines {
				if line == "" && i == len(lines)-1 {
					continue
				}
				w := lipgloss.Width(line)
				if w != tt.width {
					t.Errorf("line %d width = %d, expected %d (line: %q)", i, w, tt.width, line)
				}
				if i == 0 && !strings.HasSuffix(strings.TrimSpace(line), "╮") {
					t.Errorf("top border line does not end with '╮': %q", line)
				}
			}
		})
	}
}

func TestRenderBanner(t *testing.T) {
	lines := RenderBanner("ghp/test", 80)
	if len(lines) != 3 {
		t.Errorf("expected 3 lines for block banner, got %d", len(lines))
	}

	// Test fallback when maxWidth is small
	fallbackLines := RenderBanner("ghp/test", 10)
	if len(fallbackLines) == 0 {
		t.Errorf("expected fallback banner lines, got 0")
	}
	for i, l := range fallbackLines {
		if w := lipgloss.Width(l); w > 10 {
			t.Errorf("fallback banner line %d width %d exceeds maxWidth 10", i, w)
		}
	}
}

func TestHyperlink(t *testing.T) {
	url := "https://github.com/gcg/ghp/pull/1"
	text := "#1"
	h := hyperlink(url, text)
	if !strings.Contains(h, url) || !strings.Contains(h, text) {
		t.Errorf("hyperlink %q does not contain url or text", h)
	}

	emptyH := hyperlink("", text)
	if emptyH != text {
		t.Errorf("expected %q for empty url, got %q", text, emptyH)
	}
}

func TestLabelHexStyle(t *testing.T) {
	styleDark := labelHexStyle("000000", true)
	styleLight := labelHexStyle("ffffff", false)
	styleInvalid := labelHexStyle("invalid", true)

	if styleDark.GetForeground() == lipgloss.Color("#000000") {
		t.Errorf("expected dark label hex '000000' to be lightened from pure black")
	}
	if styleLight.GetForeground() == lipgloss.Color("#ffffff") {
		t.Errorf("expected light label hex 'ffffff' to be darkened from pure white")
	}
	if styleInvalid.GetForeground() == lipgloss.Color("") {
		t.Errorf("expected fallback muted color for invalid hex")
	}
}

func TestRepoColorStyle(t *testing.T) {
	s1 := repoColorStyle("gcg/ghp")
	s2 := repoColorStyle("gcg/ghp")
	if s1.GetForeground() != s2.GetForeground() {
		t.Errorf("expected deterministic repo color style")
	}
}

func TestRenderDashboardBodyWidthAndUnicode(t *testing.T) {
	snap := model.Snapshot{
		RepoContext: model.RepoContext{
			Owner:     "gcg",
			Name:      "ghp",
			IsGitRepo: true,
			Branch:    "main",
			Ahead:     1,
			Behind:    0,
		},
		RecentPRs: []model.PullRequest{
			{
				Number:         1,
				Title:          "日本語タイトルのプルリクエスト 🚀 Fix initial render bug",
				URL:            "https://github.com/gcg/ghp/pull/1",
				State:          "OPEN",
				Author:         "gcg",
				HeadRefName:    "feature",
				BaseRefName:    "main",
				Repository:     "gcg/ghp",
				ReviewDecision: "APPROVED",
				CheckState:     model.CheckSuccess,
			},
		},
		WaitingForReview: []model.PullRequest{
			{
				Number:     2,
				Title:      "Add review feature 🌟 测试",
				URL:        "https://github.com/gcg/ghp/pull/2",
				State:      "OPEN",
				Author:     "other",
				Repository: "gcg/other",
				CheckState: model.CheckPending,
			},
		},
		AssignedIssues: []model.Issue{
			{
				Number:     3,
				Title:      "Fix bug in rendering 🐛 渲染修复",
				URL:        "https://github.com/gcg/ghp/issues/3",
				State:      "OPEN",
				Author:     "gcg",
				Repository: "gcg/ghp",
				Labels: []model.Label{
					{Name: "bug", Color: "000000"},
				},
			},
		},
	}

	for _, width := range []int{60, 120} {
		lines, _ := renderDashboardBody(snap, 0, width, true)
		for i, line := range lines {
			if line == "" {
				continue
			}
			w := lipgloss.Width(line)
			if w > width {
				t.Errorf("width %d: line %d width %d exceeds target width (line: %q)", width, i, w, line)
			}
		}

		pane := renderTitledPane("DASHBOARD", "ghp", strings.Join(lines, "\n"), width, len(lines)+2, true)
		paneLines := strings.Split(pane, "\n")
		for i, pl := range paneLines {
			if pl == "" {
				continue
			}
			pw := lipgloss.Width(pl)
			if pw != width {
				t.Errorf("pane width %d: line %d width %d != %d", width, i, pw, width)
			}
		}
	}
}

func TestRenderNonGitHidesAssignedIssuesAndShowsIssuesRepoHeader(t *testing.T) {
	t.Run("non-git CWD without issues repo hides ASSIGNED ISSUES", func(t *testing.T) {
		snap := model.Snapshot{
			RepoContext: model.RepoContext{
				Name:      "somedir",
				Path:      "/tmp/somedir",
				IsGitRepo: false,
			},
		}
		lines, itemLineMap := renderDashboardBody(snap, 0, 80, true)
		joined := strings.Join(lines, "\n")
		if strings.Contains(joined, "ASSIGNED ISSUES") {
			t.Fatalf("expected ASSIGNED ISSUES hidden in non-git CWD without IssuesRepo, got:\n%s", joined)
		}
		if len(itemLineMap) != len(SelectableItems(snap)) {
			t.Fatalf("itemLineMap len %d != SelectableItems len %d", len(itemLineMap), len(SelectableItems(snap)))
		}
	})

	t.Run("non-git CWD with IssuesRepo shows repo in header", func(t *testing.T) {
		snap := model.Snapshot{
			RepoContext: model.RepoContext{
				Name:      "somedir",
				Path:      "/tmp/somedir",
				IsGitRepo: false,
			},
			IssuesRepo: "Poltio/issues",
		}
		lines, _ := renderDashboardBody(snap, 0, 80, true)
		joined := strings.Join(lines, "\n")
		if !strings.Contains(joined, "ASSIGNED ISSUES · Poltio/issues (0)") {
			t.Fatalf("expected header with IssuesRepo, got:\n%s", joined)
		}
	})
}

func TestRenderErrorPreservesCachedItemsAndItemLineMap(t *testing.T) {
	snap := model.Snapshot{
		RepoContext: model.RepoContext{
			Owner:     "gcg",
			Name:      "ghp",
			IsGitRepo: true,
			Branch:    "main",
		},
		IssuesRepo: "gcg/issues",
		PRsErr:     "gh pr failed",
		ReviewsErr: "gh api failed",
		IssuesErr:  "gh issue failed",
		RecentPRs: []model.PullRequest{
			{Number: 1, Title: "Cached PR", URL: "https://github.com/gcg/ghp/pull/1", State: "OPEN", Author: "gcg"},
		},
		WaitingForReview: []model.PullRequest{
			{Number: 2, Title: "Cached Review", URL: "https://github.com/gcg/other/pull/2", State: "OPEN", Author: "alice", Repository: "gcg/other"},
		},
		AssignedIssues: []model.Issue{
			{Number: 3, Title: "Cached Issue", URL: "https://github.com/gcg/issues/3", State: "OPEN", Author: "bob"},
		},
	}

	lines, itemLineMap := renderDashboardBody(snap, 1, 90, true)
	items := SelectableItems(snap)
	if len(itemLineMap) != len(items) || len(items) != 3 {
		t.Fatalf("expected 3 items in both itemLineMap (%d) and SelectableItems (%d)", len(itemLineMap), len(items))
	}
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"Error: gh pr failed", "Cached PR", "Error: gh api failed", "Cached Review", "Error: gh issue failed", "Cached Issue"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected rendered body to contain %q, got:\n%s", want, joined)
		}
	}
}

func TestRenderSanitizesMultilineAndANSI(t *testing.T) {
	snap := model.Snapshot{
		RepoContext: model.RepoContext{
			Owner:     "gcg",
			Name:      "ghp",
			IsGitRepo: true,
			Branch:    "main",
		},
		PRsErr:     "\x1b[31mError line 1\nError line 2\r\tError line 3 " + strings.Repeat("x", 100) + "\x1b[0m",
		ReviewsErr: "auth\nfailed\nmulti-line",
		IssuesErr:  "issue\r\nerror",
		RecentPRs: []model.PullRequest{
			{Number: 1, Title: "Line1\nLine2\r\t\x1b[32mGreen\x1b[0m", URL: "https://github.com/gcg/ghp/pull/1", State: "OPEN", Author: "a\nb"},
		},
		AssignedIssues: []model.Issue{
			{
				Number: 2,
				Title:  "Issue\nTitle\tHere",
				URL:    "https://github.com/gcg/ghp/issues/2",
				State:  "OPEN",
				Author: "bob",
				Labels: []model.Label{{Name: "bug\n\x1b[1mfast\x1b[0m", Color: "ff0000"}},
			},
		},
	}

	width := 70
	lines, itemLineMap := renderDashboardBody(snap, 0, width, true)
	items := SelectableItems(snap)
	if len(itemLineMap) != len(items) {
		t.Fatalf("itemLineMap len %d != SelectableItems len %d", len(itemLineMap), len(items))
	}
	for i, line := range lines {
		if strings.ContainsAny(line, "\n\r") {
			t.Errorf("line %d contains embedded newline/CR: %q", i, line)
		}
		if w := lipgloss.Width(line); w > width {
			t.Errorf("line %d width %d exceeds %d: %q", i, w, width, line)
		}
	}
}

func TestBannerNoUnderscoresInBlockFont(t *testing.T) {
	for r, glyph := range blockFont {
		for rowIdx, row := range glyph {
			if strings.Contains(row, "_") {
				t.Errorf("blockFont[%q] row %d contains literal underscore: %q", r, rowIdx, row)
			}
		}
	}
	for _, label := range []string{"GCG/GHP", "POLTIO/API1", "0689CQSO"} {
		lines := RenderBanner(label, 120)
		joined := strings.Join(lines, "\n")
		if strings.Contains(joined, "_") {
			t.Errorf("RenderBanner(%q) contains literal underscore:\n%s", label, joined)
		}
	}
}

func TestRedesignLayoutAndStatusTags(t *testing.T) {
	snap := model.Snapshot{
		RepoContext: model.RepoContext{Owner: "gcg", Name: "ghp", Branch: "main", IsGitRepo: true},
		RecentPRs: []model.PullRequest{
			{Number: 3, Title: "Open PR", State: "OPEN", Author: "gcg", URL: "https://github.com/gcg/ghp/pull/3"},
			{Number: 2, Title: "Merged PR", State: "MERGED", Author: "gcg", URL: "https://github.com/gcg/ghp/pull/2"},
			{Number: 1, Title: "Draft PR", State: "OPEN", IsDraft: true, Author: "gcg", URL: "https://github.com/gcg/ghp/pull/1"},
		},
		WaitingForReview: []model.PullRequest{
			{Number: 1554, Title: "Promo badge", Repository: "Poltio/widget", Author: "onurhan", URL: "https://github.com/Poltio/widget/pull/1554"},
		},
	}

	lines, _ := renderDashboardBody(snap, 0, 90, true)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"RECENT PRS", "WAITING FOR REVIEW", "─", "OPEN", "MERGED", "DRAFT", "widget"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected dashboard body to contain %q", want)
		}
	}
	if strings.Contains(ansi.Strip(joined), "Poltio/widget") {
		t.Errorf("expected short repo name 'widget' instead of 'Poltio/widget' in visible review row")
	}

	pane := renderTitledPane("GitHub Pulse", "synced 2s ago", joined, 100, 24, true)
	paneLines := strings.Split(pane, "\n")
	if !strings.Contains(paneLines[0], "GitHub Pulse") {
		t.Errorf("expected top border to contain 'GitHub Pulse', got %q", paneLines[0])
	}
	for i, l := range paneLines {
		if w := lipgloss.Width(l); w != 100 {
			t.Errorf("pane line %d width %d != 100", i, w)
		}
	}
}
