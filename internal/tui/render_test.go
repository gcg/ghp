package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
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
