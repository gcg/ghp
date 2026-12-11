package tui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		current     string
		latest      string
		expectedCmp int
		expectedOk  bool
	}{
		{"dev", "v1.0.0", 0, false},
		{"v1.0.0", "v1.0.0", 0, true},
		{"1.0.0", "v1.0.1", -1, true},
		{"v1.2.0", "1.1.0", 1, true},
		{"v1.0.0-3-gabc1234", "v1.0.0", 0, true},
		{"v1.0.1-dirty", "v1.0.0", 1, true},
	}

	for _, tt := range tests {
		cmp, ok := CompareVersions(tt.current, tt.latest)
		if ok != tt.expectedOk || cmp != tt.expectedCmp {
			t.Errorf("CompareVersions(%q, %q) = (%d, %v), expected (%d, %v)", tt.current, tt.latest, cmp, ok, tt.expectedCmp, tt.expectedOk)
		}
	}
}

func TestLatestReleaseFetcherSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "ghp" {
			t.Errorf("expected User-Agent 'ghp', got %q", r.Header.Get("User-Agent"))
		}
		if r.Header.Get("Accept") != "application/vnd.github+json" {
			t.Errorf("expected Accept 'application/vnd.github+json', got %q", r.Header.Get("Accept"))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"tag_name": "v1.2.3"}`))
	}))
	defer server.Close()

	fetcher := NewLatestReleaseFetcher(server.Client(), server.URL, "gcg/ghp", "")
	tag, err := fetcher(context.Background())
	if err != nil {
		t.Fatalf("unexpected error fetching release: %v", err)
	}
	if tag != "v1.2.3" {
		t.Fatalf("expected tag 'v1.2.3', got %q", tag)
	}
}

func TestLatestReleaseFetcherNon200(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	fetcher := NewLatestReleaseFetcher(server.Client(), server.URL, "gcg/ghp", "")
	_, err := fetcher(context.Background())
	if err == nil {
		t.Fatal("expected error for 404 response, got nil")
	}
}

func TestLatestReleaseFetcherEmptyTag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"tag_name": ""}`))
	}))
	defer server.Close()

	fetcher := NewLatestReleaseFetcher(server.Client(), server.URL, "gcg/ghp", "")
	_, err := fetcher(context.Background())
	if err == nil {
		t.Fatal("expected error for empty tag_name, got nil")
	}
}
