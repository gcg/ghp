package gh

import (
	"context"
	"errors"
	"reflect"
	"strings"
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

	gqlResp := `{
		"data": {
			"r0": {
				"n0": {"state": "MERGED", "isDraft": false},
				"n1": {"state": "CLOSED", "stateReason": "COMPLETED"}
			}
		}
	}`

	var calls [][]string
	fr := &fakeRunner{
		fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
			calls = append(calls, append([]string{name}, args...))
			if len(args) >= 2 && args[0] == "api" && args[1] == "graphql" {
				return []byte(gqlResp), nil, nil
			}
			return []byte(payload), nil, nil
		},
	}

	client := NewClient(fr)
	notifs, err := client.FetchNotifications(context.Background(), ".")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(calls) != 2 {
		t.Fatalf("expected 2 gh calls (REST + GraphQL), got %d: %v", len(calls), calls)
	}
	if !reflect.DeepEqual(calls[0], []string{"gh", "api", "/notifications?per_page=50"}) {
		t.Fatalf("unexpected first command: %v", calls[0])
	}
	if calls[1][0] != "gh" || calls[1][1] != "api" || calls[1][2] != "graphql" {
		t.Fatalf("unexpected second command: %v", calls[1])
	}
	if len(notifs) != 2 {
		t.Fatalf("expected 2 notifications, got %d", len(notifs))
	}
	// Newest first (102 before 101)
	if notifs[0].ID != "102" || notifs[0].URL != "https://github.com/gcg/ghp/pull/51" || notifs[0].SubjectState != "MERGED" {
		t.Errorf("unexpected first notification: %+v", notifs[0])
	}
	if notifs[1].ID != "101" || notifs[1].URL != "https://github.com/gcg/ghp/issues/34" || notifs[1].SubjectState != "CLOSED" || notifs[1].StateReason != "COMPLETED" {
		t.Errorf("unexpected second notification: %+v", notifs[1])
	}
}

func TestFetchNotifications_StateEnrichmentResilience(t *testing.T) {
	payload := `[
		{
			"id": "1",
			"unread": true,
			"reason": "review_requested",
			"updated_at": "2026-12-13T12:00:00Z",
			"subject": {"title": "Open draft PR", "url": "https://api.github.com/repos/org/a/pulls/10", "type": "PullRequest"},
			"repository": {"full_name": "org/a", "html_url": "https://github.com/org/a"}
		},
		{
			"id": "2",
			"unread": true,
			"reason": "mention",
			"updated_at": "2026-12-13T11:00:00Z",
			"subject": {"title": "Inaccessible issue", "url": "https://api.github.com/repos/org/b/issues/20", "type": "Issue"},
			"repository": {"full_name": "org/b", "html_url": "https://github.com/org/b"}
		},
		{
			"id": "3",
			"unread": true,
			"reason": "ci_activity",
			"updated_at": "2026-12-13T10:00:00Z",
			"subject": {"title": "CI failed", "url": "", "type": "CheckSuite"},
			"repository": {"full_name": "org/a", "html_url": "https://github.com/org/a"}
		}
	]`

	t.Run("partial graphql error still enriches accessible items", func(t *testing.T) {
		partial := `{"data":{"r0":{"n0":{"state":"OPEN","isDraft":true}},"r1":{"n1":null}},"errors":[{"message":"Resource protected by SAML"}]}`
		var gotQuery string
		fr := &fakeRunner{
			fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
				if len(args) >= 4 && args[1] == "graphql" {
					gotQuery = args[3]
					return []byte(partial), []byte("gh: Resource protected by SAML"), errors.New("exit status 1")
				}
				return []byte(payload), nil, nil
			},
		}
		notifs, err := NewClient(fr).FetchNotifications(context.Background(), ".")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(gotQuery, `r0: repository(owner: "org", name: "a")`) || !strings.Contains(gotQuery, `r1: repository(owner: "org", name: "b")`) {
			t.Errorf("expected batched repos in query, got %q", gotQuery)
		}
		if notifs[0].SubjectState != "OPEN" || !notifs[0].IsDraft {
			t.Errorf("expected draft OPEN PR, got %+v", notifs[0])
		}
		if notifs[1].SubjectState != "" {
			t.Errorf("expected empty state for unresolved issue, got %+v", notifs[1])
		}
		if notifs[2].SubjectState != "" {
			t.Errorf("expected empty state for CheckSuite, got %+v", notifs[2])
		}
	})

	t.Run("total graphql failure falls back cleanly", func(t *testing.T) {
		fr := &fakeRunner{
			fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
				if len(args) >= 2 && args[1] == "graphql" {
					return nil, []byte("HTTP 502"), errors.New("exit status 1")
				}
				return []byte(payload), nil, nil
			},
		}
		notifs, err := NewClient(fr).FetchNotifications(context.Background(), ".")
		if err != nil {
			t.Fatalf("expected non-fatal fallback, got error: %v", err)
		}
		if len(notifs) != 3 {
			t.Fatalf("expected 3 notifications, got %d", len(notifs))
		}
	})

	t.Run("skips graphql when no PR or issue notifications", func(t *testing.T) {
		onlyRelease := `[{"id":"9","unread":true,"reason":"subscribed","updated_at":"2026-12-13T10:00:00Z","subject":{"title":"v1.0.0","url":"","type":"Release"},"repository":{"full_name":"org/a","html_url":"https://github.com/org/a"}}]`
		callCount := 0
		fr := &fakeRunner{
			fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
				callCount++
				return []byte(onlyRelease), nil, nil
			},
		}
		notifs, err := NewClient(fr).FetchNotifications(context.Background(), ".")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if callCount != 1 || len(notifs) != 1 {
			t.Fatalf("expected 1 REST call and 1 notification, got calls=%d len=%d", callCount, len(notifs))
		}
	})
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
