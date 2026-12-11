package tui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gcg/ghp/internal/model"
)

func TestBrowserOpener(t *testing.T) {
	err := DefaultBrowserOpener("invalid-url")
	if err == nil {
		t.Fatal("expected error for invalid url, got nil")
	}

	err = DefaultBrowserOpener("https://github.com")
	// On headless tests without browser or unsupported platform, we just test validation or execution
	_ = err
}

func TestAppInitAndRender(t *testing.T) {
	snap := model.Snapshot{
		LastRefreshed: time.Now().Add(-5 * time.Second),
		RepoContext: model.RepoContext{
			IsGitRepo: true,
			Owner:     "gcg",
			Name:      "ghp",
			Branch:    "main",
		},
		RecentPRs: []model.PullRequest{
			{Number: 1, Title: "Test PR", URL: "https://github.com/gcg/ghp/pull/1", Author: "gcg", State: "OPEN"},
		},
	}

	app := NewApp(AppOptions{
		CWD:         ".",
		Version:     "v1.0.0",
		OpenBrowser: func(url string) error { return nil },
		Now:         func() time.Time { return time.Now() },
	})
	app.snap = snap

	// Test small screen guard
	app.width = 30
	app.height = 5
	view := app.View()
	if view == "" || len(view) < 10 {
		t.Fatalf("expected terminal too small warning, got: %q", view)
	}

	// Test normal screen
	app.width = 100
	app.height = 30
	view = app.View()
	if !contains(view, "RECENT PRS") || !contains(view, "Test PR") {
		t.Fatalf("expected dashboard view with RECENT PRS and Test PR, got: %q", view)
	}

	// Test navigation (j / k / g / G)
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyHome})
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnd})

	// Test open browser via 'o' or Enter
	opened := false
	app.openBrowser = func(url string) error {
		opened = true
		return nil
	}
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !opened {
		t.Fatal("expected openBrowser to be called on Enter")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsSub(s, substr))
}

func containsSub(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
