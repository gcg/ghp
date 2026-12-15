package tui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/gcg/ghp/internal/gh"
	"github.com/gcg/ghp/internal/model"
	"github.com/gcg/ghp/internal/store"
)

type recordingRunner struct {
	mu    sync.Mutex
	calls [][]string
	fn    func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error)
}

func (r *recordingRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
	r.mu.Lock()
	r.calls = append(r.calls, append([]string{name}, args...))
	r.mu.Unlock()
	if r.fn != nil {
		return r.fn(ctx, dir, name, args...)
	}
	return []byte("[]"), nil, nil
}

func (r *recordingRunner) lastCall() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.calls) == 0 {
		return nil
	}
	return r.calls[len(r.calls)-1]
}

func TestInboxTabsLazyFetchAndTriage(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(tmpDir, tmpDir)
	now := time.Date(2026, 12, 13, 16, 0, 0, 0, time.UTC)

	cached := model.NotificationsSnapshot{
		Notifications: []model.Notification{
			{
				ID:         "101",
				Title:      "Review PR #51",
				Type:       "PullRequest",
				Reason:     "review_requested",
				Repository: "gcg/ghp",
				URL:        "https://github.com/gcg/ghp/pull/51",
				Unread:     true,
				UpdatedAt:  now.Add(-5 * time.Minute),
			},
			{
				ID:         "102",
				Title:      "Mention on issue #34",
				Type:       "Issue",
				Reason:     "mention",
				Repository: "gcg/ghp",
				URL:        "https://github.com/gcg/ghp/issues/34",
				Unread:     true,
				UpdatedAt:  now.Add(-20 * time.Minute),
			},
		},
		LastRefreshed: now.Add(-1 * time.Minute),
	}
	if err := st.SaveNotificationsCache(cached); err != nil {
		t.Fatalf("SaveNotificationsCache failed: %v", err)
	}

	runner := &recordingRunner{}
	var openedURL string
	app := NewApp(AppOptions{
		CWD:         ".",
		Store:       st,
		Client:      gh.NewClient(runner),
		OpenBrowser: func(u string) error { openedURL = u; return nil },
		Now:         func() time.Time { return now },
		NoRefresh:   true,
	})
	app.width = 116
	app.height = 28

	// 1. Dashboard view shows GitHub Pulse + Dashboard + Inbox (2) badge
	dashView := ansi.Strip(app.View())
	if !strings.Contains(dashView, "GitHub Pulse") || !strings.Contains(dashView, "Dashboard") || !strings.Contains(dashView, "Inbox (2)") {
		t.Fatalf("expected brand + tabs + unread badge in header, got:\n%s", dashView)
	}

	// 2. Switch to Inbox via Tab
	app.Update(tea.KeyMsg{Type: tea.KeyTab})
	if app.activeTab != tabInbox {
		t.Fatalf("expected activeTab=tabInbox after Tab")
	}
	inboxView := ansi.Strip(app.View())
	if !strings.Contains(inboxView, "NOTIFICATIONS INBOX (2)") || !strings.Contains(inboxView, "Review PR #51") {
		t.Fatalf("expected inbox notifications rendered, got:\n%s", inboxView)
	}
	if !strings.Contains(inboxView, "open+done") {
		t.Fatalf("expected inbox footer hints, got:\n%s", inboxView)
	}

	// 3. Open + auto-done ('o') opens browser and optimistically removes thread 101
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	if openedURL != "https://github.com/gcg/ghp/pull/51" {
		t.Fatalf("expected browser opened to PR 51, got %q", openedURL)
	}
	if len(app.inboxSnap.Notifications) != 1 || app.inboxSnap.Notifications[0].ID != "102" {
		t.Fatalf("expected optimistic removal of 101, got %+v", app.inboxSnap.Notifications)
	}
	if cmd == nil {
		t.Fatal("expected async mark-done cmd")
	}
	msg := cmd()
	app.Update(msg)
	call := runner.lastCall()
	if strings.Join(call, " ") != "gh api -X DELETE /notifications/threads/101" {
		t.Fatalf("unexpected gh call: %v", call)
	}

	// 4. Mark read ('m') removes remaining item -> Inbox Zero
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if len(app.inboxSnap.Notifications) != 0 {
		t.Fatalf("expected 0 notifications after mark read, got %d", len(app.inboxSnap.Notifications))
	}
	if cmd == nil {
		t.Fatal("expected async mark-read cmd")
	}
	app.Update(cmd())
	call = runner.lastCall()
	if strings.Join(call, " ") != "gh api -X PATCH /notifications/threads/102" {
		t.Fatalf("unexpected gh call: %v", call)
	}

	zeroView := ansi.Strip(app.View())
	if !strings.Contains(zeroView, "Inbox zero") {
		t.Fatalf("expected Inbox zero state, got:\n%s", zeroView)
	}

	// 5. Switch back to Dashboard via '1' and to Inbox via mouse click on top border
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	if app.activeTab != tabDashboard {
		t.Fatalf("expected tabDashboard after '1'")
	}
	app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 31, Y: 0})
	if app.activeTab != tabInbox {
		t.Fatalf("expected tabInbox after clicking Inbox tab in top border")
	}
}

func TestInboxTriageRollbackOnError(t *testing.T) {
	now := time.Date(2026, 12, 13, 16, 0, 0, 0, time.UTC)
	runner := &recordingRunner{
		fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
			return nil, []byte("HTTP 500"), errors.New("exit status 1")
		},
	}

	app := NewApp(AppOptions{
		CWD:       ".",
		Client:    gh.NewClient(runner),
		Now:       func() time.Time { return now },
		NoRefresh: true,
	})
	app.width = 100
	app.height = 25
	app.activeTab = tabInbox
	app.inboxSnap = model.NotificationsSnapshot{
		Notifications: []model.Notification{
			{ID: "201", Title: "Will fail to mark done", Type: "Issue", Reason: "mention", Repository: "gcg/ghp", UpdatedAt: now},
		},
	}

	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if len(app.inboxSnap.Notifications) != 0 {
		t.Fatalf("expected optimistic removal before error")
	}
	if cmd == nil {
		t.Fatal("expected async cmd")
	}
	app.Update(cmd())

	if len(app.inboxSnap.Notifications) != 1 || app.inboxSnap.Notifications[0].ID != "201" {
		t.Fatalf("expected rollback restoring item 201, got %+v", app.inboxSnap.Notifications)
	}
	if !strings.Contains(app.statusMsg, "Failed to mark done") {
		t.Fatalf("expected error status message, got %q", app.statusMsg)
	}
}

func TestInboxNarrowAndScopeErrorRendering(t *testing.T) {
	now := time.Date(2026, 12, 13, 16, 0, 0, 0, time.UTC)
	snap := model.NotificationsSnapshot{
		Notifications: []model.Notification{
			{
				ID:         "301",
				Title:      "A very long notification title that should truncate gracefully in a narrow tmux pane",
				Type:       "PullRequest",
				Reason:     "review_requested",
				Repository: "organization/very-long-repository-name",
				URL:        "https://github.com/organization/very-long-repository-name/pull/99",
				UpdatedAt:  now.Add(-3 * time.Hour),
			},
		},
	}

	for _, width := range []int{66, 116} {
		lines, itemMap := renderInboxBody(snap, 0, width, false, now)
		if len(itemMap) != 1 {
			t.Fatalf("width %d: expected 1 item line, got %d", width, len(itemMap))
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w > width {
				t.Errorf("width %d: line %d exceeds width (%d > %d): %q", width, i, w, width, ansi.Strip(l))
			}
		}
	}

	errSnap := model.NotificationsSnapshot{
		Err: gh.ErrMissingNotificationsScope.Error(),
	}
	lines, _ := renderInboxBody(errSnap, 0, 90, false, now)
	joined := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(joined, "gh auth refresh -s notifications") {
		t.Fatalf("expected scope refresh hint, got:\n%s", joined)
	}
}

func TestNotificationTypeAndStateMeta(t *testing.T) {
	tests := []struct {
		name      string
		notif     model.Notification
		wantType  string
		wantState string
		wantMuted bool
	}{
		{
			name:      "open PR",
			notif:     model.Notification{Type: "PullRequest", SubjectState: "OPEN"},
			wantType:  "⇄",
			wantState: "●",
			wantMuted: false,
		},
		{
			name:      "draft PR",
			notif:     model.Notification{Type: "PullRequest", SubjectState: "OPEN", IsDraft: true},
			wantType:  "⇄",
			wantState: "◌",
			wantMuted: true,
		},
		{
			name:      "merged PR",
			notif:     model.Notification{Type: "PullRequest", SubjectState: "MERGED"},
			wantType:  "⇄",
			wantState: "✓",
			wantMuted: true,
		},
		{
			name:      "closed PR",
			notif:     model.Notification{Type: "PullRequest", SubjectState: "CLOSED"},
			wantType:  "⇄",
			wantState: "×",
			wantMuted: true,
		},
		{
			name:      "open issue",
			notif:     model.Notification{Type: "Issue", SubjectState: "OPEN"},
			wantType:  "◎",
			wantState: "●",
			wantMuted: false,
		},
		{
			name:      "closed completed issue",
			notif:     model.Notification{Type: "Issue", SubjectState: "CLOSED", StateReason: "COMPLETED"},
			wantType:  "◎",
			wantState: "✓",
			wantMuted: true,
		},
		{
			name:      "closed not planned issue",
			notif:     model.Notification{Type: "Issue", SubjectState: "CLOSED", StateReason: "NOT_PLANNED"},
			wantType:  "◎",
			wantState: "⊘",
			wantMuted: true,
		},
		{
			name:      "unresolved PR fallback",
			notif:     model.Notification{Type: "PullRequest"},
			wantType:  "⇄",
			wantState: " ",
			wantMuted: false,
		},
		{
			name:      "release has blank state slot",
			notif:     model.Notification{Type: "Release"},
			wantType:  "★",
			wantState: " ",
			wantMuted: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			typeSym, _ := notificationTypeMeta(tt.notif.Type)
			if typeSym != tt.wantType {
				t.Errorf("typeSym = %q, want %q", typeSym, tt.wantType)
			}
			if w := ansi.StringWidth(typeSym); w != 1 {
				t.Errorf("typeSym %q width = %d, want 1", typeSym, w)
			}
			stateSym, _, muted := notificationStateMeta(tt.notif)
			if stateSym != tt.wantState || muted != tt.wantMuted {
				t.Errorf("state = (%q, muted=%v), want (%q, muted=%v)", stateSym, muted, tt.wantState, tt.wantMuted)
			}
			if w := ansi.StringWidth(stateSym); w != 1 {
				t.Errorf("stateSym %q width = %d, want 1", stateSym, w)
			}
		})
	}
}
