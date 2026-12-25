package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/gcg/ghp/internal/gh"
	"github.com/gcg/ghp/internal/model"
)

func shortPaneApp(t *testing.T, height int) (*App, *string) {
	t.Helper()
	opened := new(string)
	app := NewApp(AppOptions{
		CWD:         ".",
		Client:      gh.NewClient(mockGHRunner{}),
		OpenBrowser: func(url string) error { *opened = url; return nil },
		Now:         func() time.Time { return time.Unix(0, 0) },
	})
	snap := model.Snapshot{RepoContext: model.RepoContext{IsGitRepo: true, Owner: "gcg", Name: "ghp", Branch: "main"}}
	for i := 1; i <= 8; i++ {
		snap.RecentPRs = append(snap.RecentPRs, model.PullRequest{Number: i, Title: fmt.Sprintf("recent-%d", i), URL: fmt.Sprintf("recent/%d", i), State: "OPEN"})
		snap.WaitingForReview = append(snap.WaitingForReview, model.PullRequest{Number: i, Title: fmt.Sprintf("review-%d", i), URL: fmt.Sprintf("review/%d", i), State: "OPEN", Repository: "gcg/x"})
		snap.AssignedIssues = append(snap.AssignedIssues, model.Issue{Number: i, Title: fmt.Sprintf("issue-%d", i), URL: fmt.Sprintf("issue/%d", i)})
	}
	app.snap = snap
	app.Update(tea.WindowSizeMsg{Width: 94, Height: height})
	return app, opened
}

func lineOf(view, needle string) int {
	for i, l := range strings.Split(ansi.Strip(view), "\n") {
		if strings.Contains(l, needle) {
			return i
		}
	}
	return -1
}

func TestShortPaneShowsEverySection(t *testing.T) {
	for height := 10; height <= 45; height++ {
		app, _ := shortPaneApp(t, height)
		view := app.View()
		if got := strings.Count(view, "\n") + 1; got != height {
			t.Errorf("height %d: view has %d lines", height, got)
		}
		want := []string{"RECENT PRS", "WAITING FOR REVIEW", "ASSIGNED ISSUES", "recent-1", "review-1", "issue-1"}
		if height >= 13 {
			want = append(want, "recent-2", "review-2", "issue-2")
		}
		for _, w := range want {
			if lineOf(view, w) < 0 {
				t.Errorf("height %d: missing %q in\n%s", height, w, ansi.Strip(view))
			}
		}
	}
}

func TestShortPaneSelectionStaysVisible(t *testing.T) {
	for _, height := range []int{10, 13, 17, 25} {
		app, _ := shortPaneApp(t, height)
		items := SelectableItems(app.snap)
		check := func(when string) {
			t.Helper()
			if lineOf(app.View(), "▸") < 0 || lineOf(app.View(), items[app.selectedIdx].Title) < 0 {
				t.Fatalf("height %d, %s: selected %q not visible", height, when, items[app.selectedIdx].Title)
			}
		}
		for range items {
			app.Update(tea.KeyMsg{Type: tea.KeyDown})
			check("down")
		}
		app.Update(tea.WindowSizeMsg{Width: 94, Height: 10})
		check("after shrink")
		for range items {
			app.Update(tea.KeyMsg{Type: tea.KeyUp})
			check("up")
		}
	}
}

func TestShortPaneWheelScrollsOnlyHoveredSection(t *testing.T) {
	app, opened := shortPaneApp(t, 17)
	y := lineOf(app.View(), "review-1")
	wheel := func(b tea.MouseButton, n int) {
		for range n {
			app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: b, X: 10, Y: y})
		}
	}
	wheel(tea.MouseButtonWheelDown, 50)
	view := app.View()
	if lineOf(view, "review-8") < 0 || lineOf(view, "review-1") >= 0 {
		t.Fatalf("review section did not scroll to its end:\n%s", ansi.Strip(view))
	}
	if lineOf(view, "recent-1") < 0 || lineOf(view, "issue-1") < 0 {
		t.Fatalf("other sections moved:\n%s", ansi.Strip(view))
	}

	click := tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 10, Y: lineOf(view, "review-8")}
	app.Update(click)
	app.Update(click)
	if *opened != "review/8" {
		t.Fatalf("double-click opened %q, want review/8", *opened)
	}

	// Overscroll must not accumulate: one step up moves immediately.
	wheel(tea.MouseButtonWheelUp, 1)
	if lineOf(app.View(), "review-8") >= 0 {
		t.Fatal("wheel up did not move the section by one row")
	}
}

// Errors stay pinned; when they leave no room for a row per section the whole
// body scrolls instead.
func TestShortPaneErrors(t *testing.T) {
	app, _ := shortPaneApp(t, 17)
	app.snap.PRsErr, app.snap.ReviewsErr, app.snap.IssuesErr = "boom-1", "boom-2", "boom-3"
	app.Update(tea.KeyMsg{Type: tea.KeyEnd})
	for _, w := range []string{"boom-1", "boom-2", "boom-3", "issue-8"} {
		if lineOf(app.View(), w) < 0 {
			t.Fatalf("missing %q in\n%s", w, ansi.Strip(app.View()))
		}
	}

	app.Update(tea.WindowSizeMsg{Width: 94, Height: 10})
	app.Update(tea.KeyMsg{Type: tea.KeyHome})
	app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, Y: 5})
	if app.scrollY != 1 {
		t.Fatalf("expected whole-body scroll fallback, scrollY = %d", app.scrollY)
	}
}
