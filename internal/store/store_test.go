package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gcg/ghp/internal/model"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.RefreshInterval != "5m" {
		t.Errorf("expected refresh interval '5m', got %q", cfg.RefreshInterval)
	}
	if cfg.RefreshDuration() != 5*time.Minute {
		t.Errorf("expected 5m duration, got %v", cfg.RefreshDuration())
	}
}

func TestRefreshDuration(t *testing.T) {
	tests := []struct {
		interval string
		expected time.Duration
	}{
		{"", 5 * time.Minute},
		{"1m", 1 * time.Minute},
		{"30m", 30 * time.Minute},
		{"off", 0},
		{"0", 0},
		{"-5m", 5 * time.Minute},
		{"invalid", 5 * time.Minute},
	}

	for _, tt := range tests {
		cfg := Config{RefreshInterval: tt.interval}
		if got := cfg.RefreshDuration(); got != tt.expected {
			t.Errorf("RefreshInterval %q: expected %v, got %v", tt.interval, tt.expected, got)
		}
	}
}

func TestConfigRoundTrip(t *testing.T) {
	tmpDir := t.TempDir()
	st := New(tmpDir, tmpDir)

	// Load missing config returns default
	cfg, err := st.LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error loading missing config: %v", err)
	}
	if cfg.RefreshInterval != "5m" {
		t.Errorf("expected default refresh interval '5m', got %q", cfg.RefreshInterval)
	}

	// Save and load
	cfg.RefreshInterval = "15m"
	cfg.Repos = map[string]RepoConfig{
		"owner/repo": {IssuesRepo: "owner/issues-repo"},
	}

	if err := st.SaveConfig(cfg); err != nil {
		t.Fatalf("unexpected error saving config: %v", err)
	}

	loaded, err := st.LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error loading saved config: %v", err)
	}
	if loaded.RefreshInterval != "15m" {
		t.Errorf("expected '15m', got %q", loaded.RefreshInterval)
	}
	if loaded.Repos["owner/repo"].IssuesRepo != "owner/issues-repo" {
		t.Errorf("expected issues repo 'owner/issues-repo', got %q", loaded.Repos["owner/repo"].IssuesRepo)
	}
}

func TestIssuesRepoResolveAndSet(t *testing.T) {
	tmpDir := t.TempDir()
	st := New(tmpDir, tmpDir)

	repoKey := "org/myrepo"
	if got := st.ResolveIssuesRepo(repoKey); got != "" {
		t.Errorf("expected empty resolved issues repo, got %q", got)
	}

	if err := st.SetIssuesRepo(repoKey, "org/other"); err != nil {
		t.Fatalf("unexpected error setting issues repo: %v", err)
	}

	if got := st.ResolveIssuesRepo(repoKey); got != "org/other" {
		t.Errorf("expected 'org/other', got %q", got)
	}

	// Clear override
	if err := st.SetIssuesRepo(repoKey, ""); err != nil {
		t.Fatalf("unexpected error clearing issues repo: %v", err)
	}

	if got := st.ResolveIssuesRepo(repoKey); got != "" {
		t.Errorf("expected empty after clearing, got %q", got)
	}
}

func TestCacheRoundTrip(t *testing.T) {
	tmpDir := t.TempDir()
	st := New(tmpDir, tmpDir)

	repoKey := "org/repo"
	_, found, err := st.LoadCache(repoKey)
	if err != nil {
		t.Fatalf("unexpected error loading missing cache: %v", err)
	}
	if found {
		t.Errorf("expected cache not found")
	}

	now := time.Now().Truncate(time.Second)
	expectedSnap := model.Snapshot{
		RepoContext: model.RepoContext{
			Owner: "org",
			Name:  "repo",
			Path:  "/path/to/repo",
		},
		LastRefreshed: now,
		RecentPRs: []model.PullRequest{
			{Number: 42, Title: "Fix bug", State: "OPEN"},
		},
	}

	if err := st.SaveCache(repoKey, expectedSnap); err != nil {
		t.Fatalf("unexpected error saving cache: %v", err)
	}

	loadedSnap, found, err := st.LoadCache(repoKey)
	if err != nil {
		t.Fatalf("unexpected error loading saved cache: %v", err)
	}
	if !found {
		t.Fatalf("expected cache to be found")
	}
	if len(loadedSnap.RecentPRs) != 1 || loadedSnap.RecentPRs[0].Number != 42 {
		t.Errorf("loaded snapshot mismatch: %+v", loadedSnap)
	}
}

func TestCorruptFilesFallback(t *testing.T) {
	tmpDir := t.TempDir()
	st := New(tmpDir, tmpDir)

	// Write corrupt YAML to config
	cfgPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("invalid: [yaml: unclosed"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := st.LoadConfig()
	if err != nil {
		t.Errorf("expected no error on corrupt config fallback, got %v", err)
	}
	if cfg.RefreshInterval != "5m" {
		t.Errorf("expected default config fallback, got %+v", cfg)
	}

	// Write corrupt JSON to cache
	repoKey := "org/repo"
	if err := st.SaveCache(repoKey, model.Snapshot{}); err != nil {
		t.Fatal(err)
	}
	// Overwrite cache file with corrupt json
	cachePath := st.cachePath(repoKey)
	if err := os.WriteFile(cachePath, []byte("{invalid json"), 0644); err != nil {
		t.Fatal(err)
	}

	_, found, err := st.LoadCache(repoKey)
	if err != nil {
		t.Errorf("expected no error on corrupt cache fallback, got %v", err)
	}
	if found {
		t.Errorf("expected found=false on corrupt cache fallback")
	}
}

func TestNotificationsCacheRoundTripAndCorrupt(t *testing.T) {
	tmpDir := t.TempDir()
	st := New(tmpDir, tmpDir)

	// Missing cache returns found=false, nil error
	_, found, err := st.LoadNotificationsCache()
	if err != nil || found {
		t.Fatalf("expected missing cache (false, nil), got (%v, %v)", found, err)
	}

	now := time.Now().Truncate(time.Second)
	snap := model.NotificationsSnapshot{
		Notifications: []model.Notification{
			{ID: "101", Title: "Review PR #51", Type: "PullRequest", Reason: "review_requested", Repository: "gcg/ghp", URL: "https://github.com/gcg/ghp/pull/51", Unread: true, UpdatedAt: now},
		},
		LastRefreshed: now,
	}
	if err := st.SaveNotificationsCache(snap); err != nil {
		t.Fatalf("SaveNotificationsCache failed: %v", err)
	}

	loaded, found, err := st.LoadNotificationsCache()
	if err != nil || !found {
		t.Fatalf("LoadNotificationsCache failed: found=%v err=%v", found, err)
	}
	if len(loaded.Notifications) != 1 || loaded.Notifications[0].ID != "101" {
		t.Errorf("loaded notifications mismatch: %+v", loaded.Notifications)
	}

	// Corrupt JSON falls back cleanly
	if err := os.WriteFile(st.notificationsCachePath(), []byte("{broken"), 0644); err != nil {
		t.Fatal(err)
	}
	_, found, err = st.LoadNotificationsCache()
	if err != nil || found {
		t.Errorf("expected corrupt fallback (false, nil), got (%v, %v)", found, err)
	}
}
