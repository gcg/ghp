package gh

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/gcg/ghp/internal/model"
)

func TestDetectRepo_URLs(t *testing.T) {
	tests := []struct {
		name          string
		remoteURL     string
		expectedOwner string
		expectedRepo  string
	}{
		{"SSH git@", "git@github.com:owner/repo.git", "owner", "repo"},
		{"SSH ssh://", "ssh://git@github.com/owner/repo.git", "owner", "repo"},
		{"HTTPS", "https://github.com/owner/repo.git", "owner", "repo"},
		{"HTTPS without .git", "https://github.com/owner/repo", "owner", "repo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fr := &fakeRunner{
				fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
					if name == "git" && len(args) > 0 && args[0] == "rev-parse" {
						return []byte("true\n"), nil, nil
					}
					if name == "git" && len(args) > 0 && args[0] == "config" {
						return []byte(tt.remoteURL + "\n"), nil, nil
					}
					return nil, nil, errors.New("not found")
				},
			}
			client := NewClient(fr)
			rc := client.DetectRepo(context.Background(), "/tmp/myrepo")
			if rc.Owner != tt.expectedOwner || rc.Name != tt.expectedRepo {
				t.Errorf("got owner/repo = %s/%s, want %s/%s", rc.Owner, rc.Name, tt.expectedOwner, tt.expectedRepo)
			}
			if !rc.IsGitRepo {
				t.Errorf("expected IsGitRepo = true")
			}
		})
	}
}

func TestDetectRepo_NonGit(t *testing.T) {
	fr := &fakeRunner{
		fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
			return nil, nil, errors.New("not a git repository")
		},
	}
	client := NewClient(fr)
	rc := client.DetectRepo(context.Background(), "/tmp/somedir")
	if rc.IsGitRepo {
		t.Errorf("expected IsGitRepo = false")
	}
	if rc.Name != "somedir" {
		t.Errorf("expected fallback name 'somedir', got %s", rc.Name)
	}
}

func TestFetchRecentPRs_DeduplicationAndSorting(t *testing.T) {
	fr := &fakeRunner{
		fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
			for i, arg := range args {
				if arg == "--state" && i+1 < len(args) {
					switch args[i+1] {
					case "open":
						return []byte(`[{"number":1,"title":"Open PR 1","state":"OPEN","author":{"login":"user"},"updatedAt":"2026-12-11T10:00:00Z"}]`), nil, nil
					case "merged":
						return []byte(`[{"number":1,"title":"Merged PR 1","state":"MERGED","author":{"login":"user"},"updatedAt":"2026-12-11T09:00:00Z"}, {"number":2,"title":"Merged PR 2","state":"MERGED","author":{"login":"user"},"updatedAt":"2026-12-11T11:00:00Z"}]`), nil, nil
					case "closed":
						return []byte(`[{"number":1,"title":"Closed PR 1","state":"CLOSED","author":{"login":"user"},"updatedAt":"2026-12-11T08:00:00Z"}]`), nil, nil
					}
				}
			}
			return nil, nil, nil
		},
	}
	client := NewClient(fr)
	prs, err := client.FetchRecentPRs(context.Background(), ".", 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(prs) != 2 {
		t.Fatalf("expected 2 PRs after dedup, got %d", len(prs))
	}
	// PR 1 should be OPEN (precedence over merged/closed)
	if prs[0].Number != 1 || prs[0].State != "OPEN" {
		t.Errorf("expected first PR to be #1 OPEN, got #%d %s", prs[0].Number, prs[0].State)
	}
}

func TestCheckRollup_Reductions(t *testing.T) {
	tests := []struct {
		name           string
		inputJSON      string
		expectedStatus model.CheckState
	}{
		{"String Success", `"SUCCESS"`, model.CheckSuccess},
		{"String Failure", `"FAILURE"`, model.CheckFailure},
		{"Array Failure over Pending", `[{"state":"PENDING"},{"state":"FAILURE"}]`, model.CheckFailure},
		{"Array Pending over Success", `[{"state":"SUCCESS"},{"state":"PENDING"}]`, model.CheckPending},
		{"Array All Success", `[{"state":"SUCCESS"},{"state":"SUCCESS"}]`, model.CheckSuccess},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fr := &fakeRunner{
				fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
					jsonBytes := []byte(`[{"number":1,"title":"PR","state":"OPEN","statusCheckRollup":` + tt.inputJSON + `}]`)
					return jsonBytes, nil, nil
				},
			}
			client := NewClient(fr)
			prs, err := client.FetchRecentPRs(context.Background(), ".", 50)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(prs) != 1 {
				t.Fatalf("expected 1 PR, got %d", len(prs))
			}
			if prs[0].CheckState != tt.expectedStatus {
				t.Errorf("got check state %s, want %s", prs[0].CheckState, tt.expectedStatus)
			}
		})
	}
}

func TestFetchWaitingReviews(t *testing.T) {
	fr := &fakeRunner{
		fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
			resp := `{"data":{"search":{"nodes":[
				{"number":1,"title":"Draft PR","url":"https://github.com/o/r/pull/1","isDraft":true,"reviewDecision":"","updatedAt":"2026-12-11T12:00:00Z","author":{"login":"u"},"repository":{"nameWithOwner":"o/r"},"commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"SUCCESS"}}}]}},
				{"number":2,"title":"Approved PR","url":"https://github.com/o/r/pull/2","isDraft":false,"reviewDecision":"APPROVED","updatedAt":"2026-12-11T12:00:00Z","author":{"login":"u"},"repository":{"nameWithOwner":"o/r"},"commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"SUCCESS"}}}]}},
				{"number":3,"title":"Changes Requested PR","url":"https://github.com/o/r/pull/3","isDraft":false,"reviewDecision":"CHANGES_REQUESTED","updatedAt":"2026-12-11T12:00:00Z","author":{"login":"u"},"repository":{"nameWithOwner":"o/r"},"commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"SUCCESS"}}}]}},
				{"number":4,"title":"Review Required PR","url":"https://github.com/o/r/pull/4","isDraft":false,"reviewDecision":"REVIEW_REQUIRED","updatedAt":"2026-12-11T12:00:00Z","author":{"login":"u"},"repository":{"nameWithOwner":"o/r"},"commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"FAILURE"}}}]}}
			]}}}`
			return []byte(resp), nil, nil
		},
	}
	client := NewClient(fr)
	prs, err := client.FetchWaitingReviews(context.Background(), ".", 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(prs) != 4 {
		t.Fatalf("expected 4 PRs, got %d", len(prs))
	}
	// Priority order: Review Required (1) < Changes Requested (2) < Approved (3) < Draft (4)
	if prs[0].Number != 4 || prs[0].CheckState != model.CheckFailure {
		t.Errorf("expected first PR to be #4 with CheckFailure, got #%d with %s", prs[0].Number, prs[0].CheckState)
	}
	if prs[1].Number != 3 {
		t.Errorf("expected second PR to be #3 (Changes Requested), got #%d", prs[1].Number)
	}
	if prs[2].Number != 2 {
		t.Errorf("expected third PR to be #2 (Approved), got #%d", prs[2].Number)
	}
	if prs[3].Number != 1 {
		t.Errorf("expected fourth PR to be #1 (Draft), got #%d", prs[3].Number)
	}
}

func TestFetchAssignedIssues(t *testing.T) {
	t.Run("Without -R", func(t *testing.T) {
		fr := &fakeRunner{
			fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
				return []byte(`[{"number":5,"title":"Issue 5","url":"https://github.com/o/r/issues/5","state":"OPEN","updatedAt":"2026-12-11T12:00:00Z","author":{"login":"u"},"labels":[]}]`), nil, nil
			},
		}
		client := NewClient(fr)
		issues, err := client.FetchAssignedIssues(context.Background(), "/tmp/myrepo", "", 50)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(issues) != 1 {
			t.Fatalf("expected 1 issue, got %d", len(issues))
		}
		if issues[0].Repository != "myrepo" {
			t.Errorf("expected repository fallback 'myrepo', got %s", issues[0].Repository)
		}
	})

	t.Run("With -R", func(t *testing.T) {
		var capturedArgs []string
		fr := &fakeRunner{
			fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
				capturedArgs = args
				return []byte(`[{"number":5,"title":"Issue 5","url":"https://github.com/o/r/issues/5","state":"OPEN","updatedAt":"2026-12-11T12:00:00Z","author":{"login":"u"},"labels":[]}]`), nil, nil
			},
		}
		client := NewClient(fr)
		_, err := client.FetchAssignedIssues(context.Background(), ".", "other/repo", 50)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		foundR := false
		for i, arg := range capturedArgs {
			if arg == "-R" && i+1 < len(capturedArgs) && capturedArgs[i+1] == "other/repo" {
				foundR = true
			}
		}
		if !foundR {
			t.Errorf("expected -R other/repo in args, got %v", capturedArgs)
		}
	})
}

func TestFetchAll_NonGitAndPartialFailure(t *testing.T) {
	t.Run("NonGit CWD with empty issuesRepo", func(t *testing.T) {
		fr := &fakeRunner{
			fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
				if name == "git" {
					return nil, nil, errors.New("not a git repo")
				}
				if name == "gh" && args[0] == "api" {
					return []byte(`{"data":{"search":{"nodes":[]}}}`), nil, nil
				}
				return nil, nil, nil
			},
		}
		client := NewClient(fr)
		snap := client.FetchAll(context.Background(), "/tmp/nongit", "", 50)
		if snap.RepoContext.IsGitRepo {
			t.Errorf("expected IsGitRepo = false")
		}
		if len(snap.RecentPRs) != 0 {
			t.Errorf("expected 0 recent PRs for non-git repo")
		}
		if len(snap.AssignedIssues) != 0 {
			t.Errorf("expected 0 assigned issues when issuesRepo is empty and non-git")
		}
	})

	t.Run("NonGit CWD with explicit issuesRepo", func(t *testing.T) {
		fr := &fakeRunner{
			fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
				if name == "git" {
					return nil, nil, errors.New("not a git repo")
				}
				if name == "gh" && args[0] == "api" {
					return []byte(`{"data":{"search":{"nodes":[]}}}`), nil, nil
				}
				if name == "gh" && args[0] == "issue" {
					return []byte(`[{"number":12,"title":"Issue 12","url":"https://github.com/o/r/issues/12","state":"OPEN","updatedAt":"2026-12-11T12:00:00Z","author":{"login":"u"},"labels":[]}]`), nil, nil
				}
				return nil, nil, nil
			},
		}
		client := NewClient(fr)
		snap := client.FetchAll(context.Background(), "/tmp/nongit", " owner/repo ", 50)
		if len(snap.AssignedIssues) != 1 {
			t.Errorf("expected 1 assigned issue when issuesRepo is provided, got %d", len(snap.AssignedIssues))
		}
		if snap.IssuesRepo != "owner/repo" {
			t.Errorf("expected trimmed IssuesRepo 'owner/repo', got %q", snap.IssuesRepo)
		}
	})

	t.Run("Partial failure isolation", func(t *testing.T) {
		fr := &fakeRunner{
			fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
				if name == "git" && args[0] == "rev-parse" {
					return []byte("true\n"), nil, nil
				}
				if name == "gh" && args[0] == "pr" {
					return nil, []byte("network error\n"), errors.New("exit status 1")
				}
				if name == "gh" && args[0] == "api" {
					return []byte(`{"data":{"search":{"nodes":[]}}}`), nil, nil
				}
				if name == "gh" && args[0] == "issue" {
					return []byte(`[]`), nil, nil
				}
				return nil, nil, nil
			},
		}
		client := NewClient(fr)
		snap := client.FetchAll(context.Background(), ".", "", 50)
		if snap.PRsErr == "" {
			t.Errorf("expected PRsErr to be populated")
		}
		if snap.ReviewsErr != "" {
			t.Errorf("expected ReviewsErr to be empty, got %s", snap.ReviewsErr)
		}
		if snap.IssuesErr != "" {
			t.Errorf("expected IssuesErr to be empty, got %s", snap.IssuesErr)
		}
	})
}

func TestFetchLimits(t *testing.T) {
	var calls []string
	var mu sync.Mutex
	client := NewClient(runnerFunc(func(args string) string {
		mu.Lock()
		calls = append(calls, args)
		mu.Unlock()
		if strings.Contains(args, "--state open --limit") {
			return `[{"number":1,"state":"OPEN"},{"number":2,"state":"OPEN"}]`
		}
		if strings.Contains(args, "--state merged") {
			return `[{"number":3,"state":"MERGED"},{"number":4,"state":"MERGED"}]`
		}
		return `[]`
	}))
	prs, err := client.FetchRecentPRs(context.Background(), ".", 3)
	if err != nil || len(prs) != 3 || prs[2].State != "MERGED" {
		t.Fatalf("want 2 open + 1 merged, got %v, %v", prs, err)
	}
	_, _ = client.FetchAssignedIssues(context.Background(), ".", "", 3)
	_, _ = client.FetchWaitingReviews(context.Background(), ".", 3)
	for _, c := range calls {
		if !strings.Contains(c, "--limit 3 ") && !strings.Contains(c, "first: 3)") {
			t.Errorf("limit not passed: %s", c)
		}
	}
}

type runnerFunc func(args string) string

func (f runnerFunc) Run(_ context.Context, _, _ string, args ...string) ([]byte, []byte, error) {
	return []byte(f(strings.Join(args, " "))), nil, nil
}
