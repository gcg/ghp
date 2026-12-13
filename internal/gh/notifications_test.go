package gh

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestFetchNotifications_ParsingSortingAndURLs(t *testing.T) {
	payload := `[
		{
			"id": "101",
			"unread": true,
			"reason": "mention",
			"updated_at": "2026-12-13T10:00:00Z",
			"subject": {
				"title": "Issue title",
				"url": "https://api.github.com/repos/gcg/ghp/issues/34",
				"type": "Issue"
			},
			"repository": {
				"full_name": "gcg/ghp",
				"html_url": "https://github.com/gcg/ghp"
			}
		},
		{
			"id": "102",
			"unread": true,
			"reason": "review_requested",
			"updated_at": "2026-12-13T12:00:00Z",
			"subject": {
				"title": "PR title",
				"url": "https://api.github.com/repos/gcg/ghp/pulls/51",
				"type": "PullRequest"
			},
			"repository": {
				"full_name": "gcg/ghp",
				"html_url": "https://github.com/gcg/ghp"
			}
		}
	]`

	var gotName string
	var gotArgs []string
	fr := &fakeRunner{
		fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
			gotName = name
			gotArgs = args
			return []byte(payload), nil, nil
		},
	}

	client := NewClient(fr)
	notifs, err := client.FetchNotifications(context.Background(), ".")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotName != "gh" || !reflect.DeepEqual(gotArgs, []string{"api", "/notifications?per_page=50"}) {
		t.Fatalf("unexpected command: %s %v", gotName, gotArgs)
	}
	if len(notifs) != 2 {
		t.Fatalf("expected 2 notifications, got %d", len(notifs))
	}
	// Newest first (102 before 101)
	if notifs[0].ID != "102" || notifs[0].URL != "https://github.com/gcg/ghp/pull/51" {
		t.Errorf("unexpected first notification: %+v", notifs[0])
	}
	if notifs[1].ID != "101" || notifs[1].URL != "https://github.com/gcg/ghp/issues/34" {
		t.Errorf("unexpected second notification: %+v", notifs[1])
	}
}

func TestNotificationHTMLURL(t *testing.T) {
	tests := []struct {
		name        string
		subjectType string
		subjectURL  string
		repoFull    string
		repoHTML    string
		want        string
	}{
		{
			name:        "pull request",
			subjectType: "PullRequest",
			subjectURL:  "https://api.github.com/repos/gcg/ghp/pulls/42",
			repoFull:    "gcg/ghp",
			repoHTML:    "https://github.com/gcg/ghp",
			want:        "https://github.com/gcg/ghp/pull/42",
		},
		{
			name:        "issue",
			subjectType: "Issue",
			subjectURL:  "https://api.github.com/repos/gcg/ghp/issues/12",
			repoFull:    "gcg/ghp",
			repoHTML:    "https://github.com/gcg/ghp",
			want:        "https://github.com/gcg/ghp/issues/12",
		},
		{
			name:        "commit",
			subjectType: "Commit",
			subjectURL:  "https://api.github.com/repos/gcg/ghp/commits/abc1234",
			repoFull:    "gcg/ghp",
			repoHTML:    "https://github.com/gcg/ghp",
			want:        "https://github.com/gcg/ghp/commit/abc1234",
		},
		{
			name:        "discussion",
			subjectType: "Discussion",
			subjectURL:  "https://api.github.com/repos/charmbracelet/bubbletea/discussions/99",
			repoFull:    "charmbracelet/bubbletea",
			repoHTML:    "https://github.com/charmbracelet/bubbletea",
			want:        "https://github.com/charmbracelet/bubbletea/discussions/99",
		},
		{
			name:        "release",
			subjectType: "Release",
			subjectURL:  "https://api.github.com/repos/cli/cli/releases/555",
			repoFull:    "cli/cli",
			repoHTML:    "https://github.com/cli/cli",
			want:        "https://github.com/cli/cli/releases",
		},
		{
			name:        "github enterprise host",
			subjectType: "PullRequest",
			subjectURL:  "https://git.corp.example/api/v3/repos/team/app/pulls/7",
			repoFull:    "team/app",
			repoHTML:    "https://git.corp.example/team/app",
			want:        "https://git.corp.example/team/app/pull/7",
		},
		{
			name:        "check suite falls back to repo",
			subjectType: "CheckSuite",
			subjectURL:  "",
			repoFull:    "gcg/ghp",
			repoHTML:    "https://github.com/gcg/ghp",
			want:        "https://github.com/gcg/ghp",
		},
		{
			name:        "empty falls back to notifications page",
			subjectType: "Unknown",
			subjectURL:  "",
			repoFull:    "",
			repoHTML:    "",
			want:        "https://github.com/notifications",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := notificationHTMLURL(tt.subjectType, tt.subjectURL, tt.repoFull, tt.repoHTML)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFetchNotifications_MissingScope(t *testing.T) {
	fr := &fakeRunner{
		fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
			return nil, []byte("gh: Resource not accessible by integration (HTTP 403)\nThis API operation needs the \"notifications\" scope."), errors.New("exit status 1")
		},
	}
	client := NewClient(fr)
	_, err := client.FetchNotifications(context.Background(), ".")
	if !errors.Is(err, ErrMissingNotificationsScope) {
		t.Fatalf("expected ErrMissingNotificationsScope, got %v", err)
	}
}

func TestMarkNotificationReadAndDone(t *testing.T) {
	var calls [][]string
	fr := &fakeRunner{
		fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
			calls = append(calls, append([]string{name}, args...))
			return nil, nil, nil
		},
	}
	client := NewClient(fr)

	if err := client.MarkNotificationRead(context.Background(), ".", "12345"); err != nil {
		t.Fatalf("MarkNotificationRead failed: %v", err)
	}
	if err := client.MarkNotificationDone(context.Background(), ".", "12345"); err != nil {
		t.Fatalf("MarkNotificationDone failed: %v", err)
	}

	want := [][]string{
		{"gh", "api", "-X", "PATCH", "/notifications/threads/12345"},
		{"gh", "api", "-X", "DELETE", "/notifications/threads/12345"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}

	if err := client.MarkNotificationDone(context.Background(), ".", "../bad"); err == nil {
		t.Errorf("expected error for invalid thread ID")
	}
}
