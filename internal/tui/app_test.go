package tui

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/gcg/ghp/internal/gh"
	"github.com/gcg/ghp/internal/model"
	"github.com/gcg/ghp/internal/store"
)

type mockGHRunner struct {
	stdout []byte
	stderr []byte
	err    error
}

func (m mockGHRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
	if m.err != nil {
		return nil, m.stderr, m.err
	}
	if len(m.stdout) == 0 {
		return []byte("[]"), nil, nil
	}
	return m.stdout, m.stderr, nil
}

func TestDefaultBrowserOpener(t *testing.T) {
	err := DefaultBrowserOpener("invalid-url")
	if err == nil {
		t.Fatal("expected error for invalid url, got nil")
	}

	err = DefaultBrowserOpener("")
	if err == nil {
		t.Fatal("expected error for empty url, got nil")
	}
}

func TestAppComprehensive(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(tmpDir, tmpDir)

	baseTime := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	currentNow := baseTime

	initialSnap := model.Snapshot{
		LastRefreshed: baseTime.Add(-5 * time.Second),
		RepoContext: model.RepoContext{
			IsGitRepo: true,
			Owner:     "gcg",
			Name:      "ghp",
			Branch:    "main",
		},
		RecentPRs: []model.PullRequest{
			{Number: 1, Title: "Recent PR 1", URL: "https://github.com/gcg/ghp/pull/1", Author: "gcg", State: "OPEN"},
		},
		WaitingForReview: []model.PullRequest{
			{Number: 2, Title: "Review PR 2", URL: "https://github.com/gcg/ghp/pull/2", Author: "alice", State: "OPEN", Repository: "gcg/other"},
		},
		AssignedIssues: []model.Issue{
			{Number: 3, Title: "Issue 3", URL: "https://github.com/gcg/ghp/issues/3", Author: "bob"},
		},
	}

	client := gh.NewClient(mockGHRunner{})
	repoCtx := client.DetectRepo(context.Background(), ".")
	repoKey := repoCtx.Owner + "/" + repoCtx.Name
	if repoKey == "/" {
		repoKey = "default"
	}

	_ = st.SaveCache(repoKey, initialSnap)
	_ = st.SaveCache("default", initialSnap)

	var openedURL string
	openBrowser := func(url string) error {
		openedURL = url
		return nil
	}

	app := NewApp(AppOptions{
		CWD:         ".",
		Version:     "v1.0.0",
		Store:       st,
		Client:      client,
		OpenBrowser: openBrowser,
		Now:         func() time.Time { return currentNow },
	})

	// 1. Test cached snapshot loaded immediately on NewApp
	if len(app.snap.RecentPRs) != 1 || app.snap.RecentPRs[0].Title != "Recent PR 1" {
		t.Fatalf("expected cached snapshot loaded immediately, got %v", app.snap)
	}

	// 2. Test Init returns async refresh cmd & ticker
	cmd := app.Init()
	if cmd == nil {
		t.Fatal("expected Init() to return commands batch")
	}

	// 3. Test terminal too small guard (< 40x10)
	app.width = 30
	app.height = 5
	view := app.View()
	if !contains(view, "Terminal too small") {
		t.Fatalf("expected terminal too small warning, got: %q", view)
	}

	// Set terminal size with height = 35 so all sections fit without scrolling collapsing items out
	app.width = 120
	app.height = 35
	view = app.View()
	if !contains(view, "RECENT PRS") || !contains(view, "WAITING FOR REVIEW") || !contains(view, "ASSIGNED ISSUES") {
		t.Fatalf("expected all 3 sections in View(), got: %q", view)
	}

	// 4. Test scrolling (j, k, g, G, runes 'g'/'G', wheel up/down)
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	if app.selectedIdx != 1 {
		t.Fatalf("expected selectedIdx to be 1 after 'j', got %d", app.selectedIdx)
	}

	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	if app.selectedIdx != 0 {
		t.Fatalf("expected selectedIdx to be 0 after 'k', got %d", app.selectedIdx)
	}

	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("G")})
	items := SelectableItems(app.snap)
	if app.selectedIdx != len(items)-1 {
		t.Fatalf("expected selectedIdx to be last item (%d) after 'G', got %d", len(items)-1, app.selectedIdx)
	}

	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	if app.selectedIdx != 0 || app.scrollY != 0 {
		t.Fatalf("expected selectedIdx and scrollY to be 0 after 'g', got %d, %d", app.selectedIdx, app.scrollY)
	}

	// Real mouse wheel scroll down/up with height=12 (bodyHeight=9)
	app.height = 12
	for i := 0; i < 5; i++ {
		_, _ = app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, Y: 5})
	}
	if app.scrollY <= 0 {
		t.Fatalf("expected scrollY > 0 after mouse wheel down, got %d", app.scrollY)
	}

	for i := 0; i < 5; i++ {
		_, _ = app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp, Y: 5})
	}
	if app.scrollY != 0 {
		t.Fatalf("expected scrollY to return to 0 after mouse wheel up, got %d", app.scrollY)
	}
	app.height = 35

	// 5. Test opening browser via 'o', Enter, and mouse double click with reset openedURL
	openedURL = ""
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("o")})
	if openedURL != "https://github.com/gcg/ghp/pull/1" {
		t.Fatalf("expected browser opened for recent pr 1 via 'o', got %q", openedURL)
	}

	openedURL = ""
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if openedURL != "https://github.com/gcg/ghp/pull/1" {
		t.Fatalf("expected browser opened on Enter, got %q", openedURL)
	}

	openedURL = ""
	_, itemLineMap := renderDashboardBody(app.snap, app.selectedIdx, app.bodyWidth(), app.darkBg)
	if len(itemLineMap) > 0 {
		targetY := itemLineMap[0] + 1 - app.scrollY
		_, _ = app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, Y: targetY})
		_, _ = app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, Y: targetY})
		if openedURL != "https://github.com/gcg/ghp/pull/1" {
			t.Fatalf("expected browser opened on mouse double click, got %q", openedURL)
		}
	}

	// 6. Test manual refresh 'r'
	_, refCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	if refCmd == nil || !app.refreshing {
		t.Fatal("expected 'r' to trigger refresh command and set refreshing=true")
	}

	// 7. Test fetchedMsg updates snapshot and clamps selectedIdx (clearing other sections so maxIdx is 0)
	fetchedSnap := initialSnap
	fetchedSnap.RecentPRs = []model.PullRequest{fetchedSnap.RecentPRs[0]}
	fetchedSnap.WaitingForReview = nil
	fetchedSnap.AssignedIssues = nil
	app.selectedIdx = 5
	_, _ = app.Update(fetchedMsg(fetchedSnap))
	if app.refreshing || app.selectedIdx != 0 {
		t.Fatalf("expected refreshing=false and selectedIdx clamped to 0, got refreshing=%v, selectedIdx=%d", app.refreshing, app.selectedIdx)
	}

	// 8. Test ticks (clockTickMsg with controllable clock and autoRefreshMsg)
	_, _ = app.Update(clockTickMsg(currentNow))
	viewBefore := app.View()

	// Advance clock by 10s
	currentNow = currentNow.Add(10 * time.Second)
	_, _ = app.Update(clockTickMsg(currentNow))
	viewAfter := app.View()

	if viewBefore == viewAfter {
		t.Fatal("expected freshness text to update after clock advance")
	}

	_, autoCmd := app.Update(autoRefreshMsg{gen: app.refreshGen, t: currentNow})
	if autoCmd == nil || !app.refreshing {
		t.Fatal("expected autoRefreshMsg to trigger fetch and set refreshing=true")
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

func TestAppModalsAndSettingsIntegration(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(tmpDir, tmpDir)
	client := gh.NewClient(mockGHRunner{})

	app := NewApp(AppOptions{
		CWD:     ".",
		Version: "v1.0.0",
		Store:   st,
		Client:  client,
	})
	app.width = 120
	app.height = 35

	// 1. Press 'a' to open About modal
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if app.modal != modalAbout {
		t.Fatal("expected modalAbout after pressing 'a'")
	}
	// Close modal via ESC
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.modal != modalNone {
		t.Fatal("expected modalNone after closing About modal")
	}

	// 2. Press 's' to open Settings modal
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	if app.modal != modalSettings {
		t.Fatal("expected modalSettings after pressing 's'")
	}

	// Change refresh interval via space
	updModel, _ := app.settings.Update(tea.KeyMsg{Type: tea.KeySpace})
	app.settings = updModel.(SettingsModel)

	// Save settings via Enter
	oldGen := app.refreshGen
	updApp, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	a := updApp.(*App)
	if a.modal != modalNone {
		t.Fatal("expected modalNone after saving settings")
	}
	if a.refreshGen <= oldGen {
		t.Fatal("expected refreshGen to increment when refresh interval changes")
	}
	if cmd == nil {
		t.Fatal("expected command returned (ticker / refresh)")
	}

	// 3. Test stale autoRefreshMsg (wrong gen) is ignored
	staleMsg := autoRefreshMsg{gen: oldGen, t: time.Now()}
	_, staleCmd := a.Update(staleMsg)
	if staleCmd != nil || a.refreshing {
		t.Fatal("expected stale autoRefreshMsg to be ignored")
	}
}

func TestAppNilStoreSettingsModal(t *testing.T) {
	client := gh.NewClient(mockGHRunner{})
	app := NewApp(AppOptions{
		CWD:     ".",
		Version: "v1.0.0",
		Store:   nil,
		Client:  client,
	})
	app.width = 100
	app.height = 30

	// Open settings with nil store
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	if app.modal != modalSettings {
		t.Fatal("expected modalSettings")
	}

	// Save settings with nil store (should not panic)
	updApp, _ := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	a := updApp.(*App)
	if a.modal != modalNone {
		t.Fatal("expected modalNone after saving with nil store")
	}
}

type spyGHRunner struct {
	ghCalls atomic.Int32
	failGH  bool
}

func (s *spyGHRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
	if name == "gh" {
		s.ghCalls.Add(1)
		if s.failGH {
			return nil, []byte("gh failed"), errors.New("exit status 1")
		}
		return []byte("[]"), nil, nil
	}
	return nil, nil, errors.New("not a git repo")
}

func TestAppNoRefreshSkipsAutoFetchAndTick(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(tmpDir, tmpDir)
	runner := &spyGHRunner{}

	app := NewApp(AppOptions{
		CWD:       tmpDir,
		Version:   "v1.0.0",
		Store:     st,
		Client:    gh.NewClient(runner),
		NoRefresh: true,
	})

	cmd := app.Init()
	if cmd == nil {
		t.Fatal("expected Init() to still return clock tick command")
	}
	// With NoRefresh=true, batch should only contain 1 command (clockTick), not fetchSnapshotCmd or autoRefreshTickCmd.
	if msg := cmd(); msg != nil {
		if batch, ok := msg.(tea.BatchMsg); ok && len(batch) != 1 {
			t.Fatalf("expected 1 cmd in Init() batch when NoRefresh=true, got %d", len(batch))
		}
	}
	if runner.ghCalls.Load() != 0 {
		t.Fatalf("expected 0 gh calls with NoRefresh=true, got %d", runner.ghCalls.Load())
	}

	// Manual refresh 'r' should still work
	_, refCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	if refCmd == nil || !app.refreshing {
		t.Fatal("expected manual 'r' refresh to still work when NoRefresh=true")
	}
	if msg := refCmd(); msg != nil {
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				if sub != nil {
					_ = sub()
				}
			}
		}
	}
	if runner.ghCalls.Load() == 0 {
		t.Fatal("expected manual 'r' refresh to invoke gh")
	}
}

func TestAppPartialFailurePreservesCachedDataAndDiskCache(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(tmpDir, tmpDir)
	t1 := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

	cached := model.Snapshot{
		RepoContext:      model.RepoContext{Name: "tmp", Path: tmpDir, IsGitRepo: false},
		WaitingForReview: []model.PullRequest{{Number: 9, Title: "Cached Review", Repository: "org/repo", Author: "alice"}},
		LastRefreshed:    t1,
	}
	if err := st.SaveCache("default", cached); err != nil {
		t.Fatalf("SaveCache failed: %v", err)
	}

	runner := &spyGHRunner{failGH: true}
	app := NewApp(AppOptions{
		CWD:     tmpDir,
		Version: "v1.0.0",
		Store:   st,
		Client:  gh.NewClient(runner),
	})

	// Run fetchSnapshotCmd (which fails gh and saves to disk cache)
	msg := app.fetchSnapshotCmd()()
	_, _ = app.Update(msg)

	if len(app.snap.WaitingForReview) != 1 || app.snap.WaitingForReview[0].Number != 9 {
		t.Fatalf("expected in-memory cached WaitingForReview preserved on failure, got %+v", app.snap.WaitingForReview)
	}
	if app.snap.ReviewsErr == "" {
		t.Fatal("expected ReviewsErr populated")
	}
	if !app.snap.LastRefreshed.Equal(t1) {
		t.Fatalf("expected LastRefreshed preserved as %v, got %v", t1, app.snap.LastRefreshed)
	}

	onDisk, found, err := st.LoadCache("default")
	if err != nil || !found {
		t.Fatalf("expected cache on disk, found=%v err=%v", found, err)
	}
	if len(onDisk.WaitingForReview) != 1 || onDisk.WaitingForReview[0].Number != 9 {
		t.Fatalf("expected disk cache WaitingForReview preserved on failure, got %+v", onDisk.WaitingForReview)
	}
}

func TestAppCtrlCQuitsInsideModals(t *testing.T) {
	app := NewApp(AppOptions{
		CWD:     t.TempDir(),
		Version: "v1.0.0",
		Client:  gh.NewClient(mockGHRunner{}),
	})
	app.width = 100
	app.height = 30

	// Settings modal
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	if app.modal != modalSettings {
		t.Fatal("expected modalSettings")
	}
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("expected tea.Quit cmd on ctrl+c in Settings modal")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg, got %T", cmd())
	}

	// About modal
	app.modal = modalAbout
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("expected tea.Quit cmd on ctrl+c in About modal")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg, got %T", cmd())
	}

	aboutView := renderAboutPopup("v1.0.0", "v1.0.0", false, "", 80, 24)
	if !strings.Contains(aboutView, "esc / q / enter to close") {
		t.Fatalf("expected aligned About modal close hint, got:\n%s", aboutView)
	}
	if strings.Contains(aboutView, "press any key to close") {
		t.Fatalf("unexpected outdated hint in About modal:\n%s", aboutView)
	}
}

func TestAppDarkBgDefault(t *testing.T) {
	appDefault := NewApp(AppOptions{
		CWD:    t.TempDir(),
		Client: gh.NewClient(mockGHRunner{}),
	})
	if appDefault.darkBg != lipgloss.HasDarkBackground() {
		t.Fatalf("expected darkBg to match lipgloss.HasDarkBackground() (%v), got %v", lipgloss.HasDarkBackground(), appDefault.darkBg)
	}

	light := false
	appExplicit := NewApp(AppOptions{
		CWD:    t.TempDir(),
		Client: gh.NewClient(mockGHRunner{}),
		DarkBg: &light,
	})
	if appExplicit.darkBg {
		t.Fatal("expected explicit DarkBg=false to be respected")
	}
}
