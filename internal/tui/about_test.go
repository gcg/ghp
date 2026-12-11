package tui

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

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

func TestLatestReleaseFetcher(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.Header.Get("User-Agent") != "ghp" {
				t.Errorf("expected User-Agent 'ghp', got %q", req.Header.Get("User-Agent"))
			}
			if req.Header.Get("Accept") != "application/vnd.github+json" {
				t.Errorf("expected Accept 'application/vnd.github+json', got %q", req.Header.Get("Accept"))
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"tag_name": "v1.2.3"}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	fetcher := NewLatestReleaseFetcher(client, "https://api.github.com", "gcg/ghp", "")
	tag, err := fetcher(context.Background())
	if err != nil {
		t.Fatalf("unexpected error fetching release: %v", err)
	}
	if tag != "v1.2.3" {
		t.Fatalf("expected tag 'v1.2.3', got %q", tag)
	}
}
