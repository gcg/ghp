package gh

import (
	"context"
	"errors"
	"testing"
)

// fakeRunner removed from client_test.go, using fakeRunner in runner_test.go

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

func TestFetchRecentPRs_Deduplication(t *testing.T) {
	fr := &fakeRunner{
		fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
			// check args for state
			for i, arg := range args {
				if arg == "--state" && i+1 < len(args) {
					switch args[i+1] {
					case "open":
						return []byte(`[{"number":1,"title":"Open PR 1","state":"OPEN","author":{"login":"user"},"repository":{"name":"repo"}}]`), nil, nil
					case "merged":
						return []byte(`[{"number":1,"title":"Merged PR 1","state":"MERGED","author":{"login":"user"},"repository":{"name":"repo"}}, {"number":2,"title":"Merged PR 2","state":"MERGED","author":{"login":"user"},"repository":{"name":"repo"}}]`), nil, nil
					case "closed":
						return []byte(`[{"number":1,"title":"Closed PR 1","state":"CLOSED","author":{"login":"user"},"repository":{"name":"repo"}}]`), nil, nil
					}
				}
			}
			return nil, nil, nil
		},
	}
	client := NewClient(fr)
	prs, err := client.FetchRecentPRs(context.Background(), ".")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(prs) != 2 {
		t.Fatalf("expected 2 PRs after dedup, got %d", len(prs))
	}
	for _, pr := range prs {
		if pr.Number == 1 && pr.State != "OPEN" {
			t.Errorf("expected PR #1 state to be OPEN (precedence), got %s", pr.State)
		}
	}
}

func TestFetchAll_PartialFailure(t *testing.T) {
	fr := &fakeRunner{
		fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
			if name == "git" && args[0] == "rev-parse" {
				return []byte("true\n"), nil, nil
			}
			if name == "gh" && args[0] == "pr" {
				return nil, nil, errors.New("gh pr list failed")
			}
			if name == "gh" && args[0] == "api" {
				return []byte(`{"data":{"search":{"nodes":[{"number":10,"title":"Review PR","url":"https://github.com/o/r/pull/10","author":{"login":"u"},"repository":{"name":"r"}}]}}}`), nil, nil
			}
			if name == "gh" && args[0] == "issue" {
				return []byte(`[{"number":5,"title":"Issue 5","url":"https://github.com/o/r/issues/5","author":{"login":"u"},"repository":{"name":"r"}}]`), nil, nil
			}
			return nil, nil, nil
		},
	}
	client := NewClient(fr)
	snap := client.FetchAll(context.Background(), ".", "")
	if snap.PRsErr == "" {
		t.Errorf("expected PRsErr to be populated")
	}
	if snap.ReviewsErr != "" {
		t.Errorf("expected ReviewsErr to be empty, got %s", snap.ReviewsErr)
	}
	if len(snap.WaitingForReview) != 1 {
		t.Errorf("expected 1 waiting review, got %d", len(snap.WaitingForReview))
	}
	if len(snap.AssignedIssues) != 1 {
		t.Errorf("expected 1 assigned issue, got %d", len(snap.AssignedIssues))
	}
}
