package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gcg/ghp/internal/gh"
	"github.com/gcg/ghp/internal/model"
	"github.com/gcg/ghp/internal/store"
)

type dummyRunner struct{}

func (dummyRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
	return []byte(""), []byte(""), nil
}

func TestVersionFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	opts := Options{
		Version: "v1.2.3",
		IsTTY:   func() bool { return false },
	}
	code := Run([]string{"--version"}, &stdout, &stderr, opts)
	if code != 0 {
		t.Errorf("expected exit code 0, got %d", code)
	}
	got := stdout.String()
	if !strings.Contains(got, "v1.2.3") {
		t.Errorf("expected version v1.2.3 in output, got %q", got)
	}
}

func TestCompletionZsh(t *testing.T) {
	var stdout, stderr bytes.Buffer
	opts := Options{
		Version: "v1.0.0",
		IsTTY:   func() bool { return false },
	}
	code := Run([]string{"completion", "zsh"}, &stdout, &stderr, opts)
	if code != 0 {
		t.Errorf("expected exit code 0, got %d", code)
	}
	if !strings.Contains(stdout.String(), "compdef") && !strings.Contains(stdout.String(), "ghp") {
		t.Errorf("expected zsh completion script output, got %q", stdout.String())
	}
}

func TestFormatJSON(t *testing.T) {
	snap := model.Snapshot{
		RepoContext:   model.RepoContext{Owner: "test", Name: "repo", IsGitRepo: true},
		LastRefreshed: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC),
	}
	data, err := FormatJSON(snap)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var decoded model.Snapshot
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("failed to unmarshal JSON: %v", err)
	}
	if decoded.RepoContext.Owner != "test" {
		t.Errorf("expected owner test, got %q", decoded.RepoContext.Owner)
	}
}

func TestFormatPlain(t *testing.T) {
	snap := model.Snapshot{
		RepoContext:   model.RepoContext{Owner: "owner", Name: "repo", IsGitRepo: true, Branch: "main"},
		RecentPRs:     []model.PullRequest{{Number: 1, Title: "Fix bug", State: "OPEN", Author: "alice", UpdatedAt: time.Now()}},
		LastRefreshed: time.Now(),
	}
	now := time.Now()
	plain := FormatPlain(snap, now)
	if !strings.Contains(plain, "owner/repo") || !strings.Contains(plain, "Fix bug") {
		t.Errorf("expected plain text to contain repo and PR title, got:\n%s", plain)
	}
}

func TestRunTUI(t *testing.T) {
	var stdout, stderr bytes.Buffer
	tuiCalled := false
	var calledCtx context.Context
	var calledCwd string

	opts := Options{
		Version: "v1.0.0",
		IsTTY:   func() bool { return true },
		RunTUI: func(ctx context.Context, cwd string) error {
			tuiCalled = true
			calledCtx = ctx
			calledCwd = cwd
			return nil
		},
	}

	code := Run([]string{}, &stdout, &stderr, opts)
	if code != 0 {
		t.Errorf("expected exit code 0, got %d", code)
	}
	if !tuiCalled {
		t.Errorf("expected RunTUI to be called when TTY and no flags")
	}
	if calledCtx == nil {
		t.Errorf("expected context passed to RunTUI")
	}
	if calledCwd == "" {
		t.Errorf("expected cwd passed to RunTUI")
	}
}

func TestNonTTYPlain(t *testing.T) {
	tmpDir := t.TempDir()
	var stdout, stderr bytes.Buffer

	st := store.New(filepath.Join(tmpDir, "config"), filepath.Join(tmpDir, "cache"))
	snap := model.Snapshot{
		RepoContext:   model.RepoContext{Owner: "foo", Name: "bar", IsGitRepo: true, Path: tmpDir},
		LastRefreshed: time.Now(),
	}
	_ = st.SaveCache("default", snap)

	opts := Options{
		Version: "v1.0.0",
		IsTTY:   func() bool { return false },
		Store:   st,
		Client:  gh.NewClient(dummyRunner{}),
	}

	code := Run([]string{"--no-refresh", "-C", tmpDir}, &stdout, &stderr, opts)
	if code != 0 {
		t.Errorf("expected exit code 0, got %d, stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "ghp:") {
		t.Errorf("expected plain text output starting with ghp:, got %q", stdout.String())
	}
}

func TestTTYPlainBypassesTUI(t *testing.T) {
	tmpDir := t.TempDir()
	var stdout, stderr bytes.Buffer
	tuiCalled := false

	st := store.New(filepath.Join(tmpDir, "config"), filepath.Join(tmpDir, "cache"))
	snap := model.Snapshot{
		RepoContext:   model.RepoContext{Owner: "foo", Name: "bar", IsGitRepo: true, Path: tmpDir},
		LastRefreshed: time.Now(),
	}
	_ = st.SaveCache("default", snap)

	opts := Options{
		Version: "v1.0.0",
		IsTTY:   func() bool { return true },
		Store:   st,
		Client:  gh.NewClient(dummyRunner{}),
		RunTUI: func(ctx context.Context, cwd string) error {
			tuiCalled = true
			return nil
		},
	}

	code := Run([]string{"--plain", "--no-refresh", "-C", tmpDir}, &stdout, &stderr, opts)
	if code != 0 {
		t.Errorf("expected exit code 0, got %d", code)
	}
	if tuiCalled {
		t.Errorf("expected --plain to bypass RunTUI even when TTY is true")
	}
	if !strings.Contains(stdout.String(), "ghp:") {
		t.Errorf("expected plain text output, got %q", stdout.String())
	}
}

func TestDirForwarding(t *testing.T) {
	var stdout, stderr bytes.Buffer
	var forwardedCwd string

	opts := Options{
		Version: "v1.0.0",
		IsTTY:   func() bool { return true },
		RunTUI: func(ctx context.Context, cwd string) error {
			forwardedCwd = cwd
			return nil
		},
	}

	targetDir := "/some/custom/dir"
	code := Run([]string{"-C", targetDir}, &stdout, &stderr, opts)
	if code != 0 {
		t.Errorf("expected exit code 0, got %d", code)
	}
	if forwardedCwd != targetDir {
		t.Errorf("expected -C directory %q to be forwarded to RunTUI, got %q", targetDir, forwardedCwd)
	}
}

type funcRunner struct {
	fn func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error)
}

func (f funcRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
	return f.fn(ctx, dir, name, args...)
}

func TestNonGitDefaultIssuesRepoAndPartialFailurePreservesCache(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(filepath.Join(tmpDir, "config"), filepath.Join(tmpDir, "cache"))
	if err := st.SetIssuesRepo("default", "org/issues"); err != nil {
		t.Fatalf("SetIssuesRepo failed: %v", err)
	}

	cached := model.Snapshot{
		RepoContext:      model.RepoContext{Name: "nongit", Path: tmpDir, IsGitRepo: false},
		IssuesRepo:       "org/issues",
		WaitingForReview: []model.PullRequest{{Number: 42, Title: "Cached Review PR", Repository: "org/app", Author: "alice"}},
		LastRefreshed:    time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC),
	}
	if err := st.SaveCache("default", cached); err != nil {
		t.Fatalf("SaveCache failed: %v", err)
	}

	var sawIssuesRepoFlag bool
	runner := funcRunner{
		fn: func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
			if name == "git" {
				return nil, nil, errors.New("not a git repo")
			}
			if name == "gh" && len(args) > 0 && args[0] == "api" {
				return nil, []byte("gh auth required"), errors.New("exit status 1")
			}
			if name == "gh" && len(args) > 0 && args[0] == "issue" {
				for i, a := range args {
					if a == "-R" && i+1 < len(args) && args[i+1] == "org/issues" {
						sawIssuesRepoFlag = true
					}
				}
				return []byte(`[{"number":7,"title":"Fresh Issue","url":"https://github.com/org/issues/7","state":"OPEN","updatedAt":"2026-12-11T12:00:00Z","author":{"login":"bob"},"labels":[]}]`), nil, nil
			}
			return nil, nil, nil
		},
	}

	var stdout, stderr bytes.Buffer
	code := Run([]string{"--json", "-C", tmpDir}, &stdout, &stderr, Options{
		Version: "v1.0.0",
		IsTTY:   func() bool { return false },
		Store:   st,
		Client:  gh.NewClient(runner),
	})
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr: %s)", code, stderr.String())
	}
	if !sawIssuesRepoFlag {
		t.Fatalf("expected CLI to resolve issues_repo 'org/issues' from 'default' key in non-git CWD")
	}

	var decoded model.Snapshot
	if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
		t.Fatalf("failed to unmarshal JSON: %v", err)
	}
	if decoded.ReviewsErr == "" {
		t.Fatalf("expected ReviewsErr populated")
	}
	if len(decoded.WaitingForReview) != 1 || decoded.WaitingForReview[0].Number != 42 {
		t.Fatalf("expected cached WaitingForReview preserved on error, got %+v", decoded.WaitingForReview)
	}
	if len(decoded.AssignedIssues) != 1 || decoded.AssignedIssues[0].Number != 7 {
		t.Fatalf("expected fresh AssignedIssues, got %+v", decoded.AssignedIssues)
	}

	// Verify disk cache also preserved cached review PR
	onDisk, found, err := st.LoadCache("default")
	if err != nil || !found {
		t.Fatalf("expected cache on disk, found=%v err=%v", found, err)
	}
	if len(onDisk.WaitingForReview) != 1 || onDisk.WaitingForReview[0].Number != 42 {
		t.Fatalf("expected disk cache to preserve WaitingForReview, got %+v", onDisk.WaitingForReview)
	}
}

func TestNoRefreshFlagDescription(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--help"}, &stdout, &stderr, Options{
		Version: "v1.0.0",
		IsTTY:   func() bool { return false },
	})
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if !strings.Contains(stdout.String(), "Use cached snapshot without automatic background refresh") {
		t.Fatalf("expected updated --no-refresh help description, got:\n%s", stdout.String())
	}
}
