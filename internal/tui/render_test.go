package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/ghp/internal/model"
)

func TestRenderTitledPaneWidth(t *testing.T) {
	tests := []struct {
		name     string
		left     string
		right    string
		body     string
		width    int
		height   int
		focused  bool
	}{
		{"narrow 60x10", "RECENT PRS", "3", "some body content", 60, 10, false},
		{"wide 120x20", "WAITING FOR REVIEW", "5", "wide body content here", 120, 20, true},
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
			}
		})
	}
}

func TestRenderBanner(t *testing.T) {
	lines := RenderBanner("ghp/test", 80)
	if len(lines) != 3 {
		t.Errorf("expected 3 lines for block banner, got %d", len(lines))
	}
	// Test fallback when maxWidth is too small
	fallbackLines := RenderBanner("ghp/test", 10)
	if len(fallbackLines) == 0 {
		t.Errorf("expected fallback banner lines, got 0")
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
	styleDark := labelHexStyle("ff0000", true)
	styleLight := labelHexStyle("#00ff00", false)
	styleInvalid := labelHexStyle("invalid", true)

	if styleDark.GetForeground() == nil {
		t.Errorf("expected color for dark label hex")
	}
	if styleLight.GetForeground() == nil {
		t.Errorf("expected color for light label hex")
	}
	if styleInvalid.GetForeground() == nil {
		t.Errorf("expected fallback muted color for invalid hex")
	}
}

func TestRepoColorStyle(t *testing.T) {
	s1 := repoColorStyle("gcg/ghp")
	s2 := repoColorStyle("charmbracelet/bubbletea")
	if s1.GetForeground() == nil || s2.GetForeground() == nil {
		t.Errorf("expected foreground color for repo color styles")
	}
}

func TestRenderDashboardBody(t *testing.T) {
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
				Title:          "Fix initial render bug",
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
				Title:      "Add review feature",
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
				Title:      "Fix bug in rendering",
				URL:        "https://github.com/gcg/ghp/issues/3",
				State:      "OPEN",
				Author:     "gcg",
				Repository: "gcg/ghp",
				Labels: []model.Label{
					{Name: "bug", Color: "d73a4a"},
				},
			},
		},
	}

	lines, itemMap := renderDashboardBody(snap, 0, 80, true)
	if len(lines) == 0 {
		t.Errorf("expected non-empty dashboard lines")
	}
	if len(itemMap) == 0 {
		t.Errorf("expected selectable items in itemMap")
	}
}
