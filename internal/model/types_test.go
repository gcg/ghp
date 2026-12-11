package model

import (
	"testing"
	"time"
)

func TestSortReviews(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name     string
		prs      []PullRequest
		wantNums []int
	}{
		{
			name: "priority order: review needed (empty or REVIEW_REQUIRED) < changes requested < approved < draft",
			prs: []PullRequest{
				{Number: 1, Title: "Draft PR", IsDraft: true, UpdatedAt: now},
				{Number: 2, Title: "Approved PR", ReviewDecision: "APPROVED", UpdatedAt: now},
				{Number: 3, Title: "Changes Requested PR", ReviewDecision: "CHANGES_REQUESTED", UpdatedAt: now},
				{Number: 4, Title: "Review Required PR", ReviewDecision: "REVIEW_REQUIRED", UpdatedAt: now},
				{Number: 5, Title: "Empty Decision PR", ReviewDecision: "", UpdatedAt: now},
			},
			// Both 4 and 5 have priority 1. Since sort.SliceStable preserves relative input order for equal priorities,
			// input order [1, 2, 3, 4, 5] sorted by priority yields 4 and 5 in their input order or test expectation.
			// Let's adjust expected order to match stable sort on input: [4, 5, 3, 2, 1] or explicitly test distinct inputs.
			wantNums: []int{4, 5, 3, 2, 1},
		},
		{
			name: "tie-breaking by UpdatedAt when priorities match",
			prs: []PullRequest{
				{Number: 10, ReviewDecision: "REVIEW_REQUIRED", UpdatedAt: now.Add(-1 * time.Hour)},
				{Number: 20, ReviewDecision: "REVIEW_REQUIRED", UpdatedAt: now}, // newer should come first
			},
			wantNums: []int{20, 10},
		},
		{
			name: "draft PR with review decision still gets lowest draft priority (4)",
			prs: []PullRequest{
				{Number: 1, IsDraft: true, ReviewDecision: "APPROVED", UpdatedAt: now},
				{Number: 2, IsDraft: false, ReviewDecision: "APPROVED", UpdatedAt: now},
			},
			wantNums: []int{2, 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prs := make([]PullRequest, len(tt.prs))
			copy(prs, tt.prs)
			SortReviews(prs)

			var gotNums []int
			for _, p := range prs {
				gotNums = append(gotNums, p.Number)
			}

			if len(gotNums) != len(tt.wantNums) {
				t.Fatalf("got length %d, want %d", len(gotNums), len(tt.wantNums))
			}
			for i := range gotNums {
				if gotNums[i] != tt.wantNums[i] {
					t.Errorf("at index %d: got %d, want %d (full got: %v, want: %v)", i, gotNums[i], tt.wantNums[i], gotNums, tt.wantNums)
				}
			}
		})
	}
}

func TestFindBranchPR(t *testing.T) {
	tests := []struct {
		name       string
		branch     string
		prs        []PullRequest
		wantNumber int
		wantNil    bool
	}{
		{
			name:   "prefers OPEN over CLOSED",
			branch: "feature-branch",
			prs: []PullRequest{
				{Number: 10, HeadRefName: "feature-branch", State: "CLOSED"},
				{Number: 20, HeadRefName: "feature-branch", State: "OPEN"},
			},
			wantNumber: 20,
		},
		{
			name:   "prefers OPEN over MERGED",
			branch: "feature-branch",
			prs: []PullRequest{
				{Number: 10, HeadRefName: "feature-branch", State: "MERGED"},
				{Number: 20, HeadRefName: "feature-branch", State: "OPEN"},
			},
			wantNumber: 20,
		},
		{
			name:   "OPEN appearing before CLOSED",
			branch: "feature-branch",
			prs: []PullRequest{
				{Number: 20, HeadRefName: "feature-branch", State: "OPEN"},
				{Number: 10, HeadRefName: "feature-branch", State: "CLOSED"},
			},
			wantNumber: 20,
		},
		{
			name:    "empty branch input returns nil",
			branch:  "",
			prs:     []PullRequest{{Number: 1, HeadRefName: "feature-branch", State: "OPEN"}},
			wantNil: true,
		},
		{
			name:    "nonexistent branch returns nil",
			branch:  "missing",
			prs:     []PullRequest{{Number: 1, HeadRefName: "feature-branch", State: "OPEN"}},
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FindBranchPR(tt.branch, tt.prs)
			if tt.wantNil {
				if got != nil {
					t.Errorf("FindBranchPR() = %v, want nil", got)
				}
			} else {
				if got == nil || got.Number != tt.wantNumber {
					t.Errorf("FindBranchPR() = %v, want PR #%d", got, tt.wantNumber)
				}
			}
		})
	}
}

func TestFormatRelativeTime(t *testing.T) {
	base := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		t    time.Time
		want string
	}{
		{"zero time", time.Time{}, "never"},
		{"just now (< 1s)", base.Add(-500 * time.Millisecond), "just now"},
		{"2s ago", base.Add(-2 * time.Second), "2s ago"},
		{"seconds ago", base.Add(-45 * time.Second), "45s ago"},
		{"minutes ago", base.Add(-12 * time.Minute), "12m ago"},
		{"hours ago", base.Add(-3 * time.Hour), "3h ago"},
		{"days ago", base.Add(-4 * 24 * time.Hour), "4d ago"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatRelativeTime(tt.t, base)
			if got != tt.want {
				t.Errorf("FormatRelativeTime() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMergeSnapshot(t *testing.T) {
	t1 := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC)

	prev := Snapshot{
		RepoContext:      RepoContext{Owner: "gcg", Name: "ghp", Path: "/repo", IsGitRepo: true},
		IssuesRepo:       "gcg/issues",
		RecentPRs:        []PullRequest{{Number: 1, Title: "Cached PR"}},
		WaitingForReview: []PullRequest{{Number: 2, Title: "Cached Review"}},
		AssignedIssues:   []Issue{{Number: 3, Title: "Cached Issue"}},
		LastRefreshed:    t1,
	}

	t.Run("partial failure preserves errored section and updates LastRefreshed", func(t *testing.T) {
		next := Snapshot{
			RepoContext:      RepoContext{Owner: "gcg", Name: "ghp", Path: "/repo", IsGitRepo: true},
			IssuesRepo:       "gcg/issues",
			PRsErr:           "gh pr list failed",
			WaitingForReview: []PullRequest{{Number: 20, Title: "Fresh Review"}},
			AssignedIssues:   []Issue{{Number: 30, Title: "Fresh Issue"}},
			LastRefreshed:    t2,
		}
		got := MergeSnapshot(prev, next)
		if len(got.RecentPRs) != 1 || got.RecentPRs[0].Number != 1 {
			t.Fatalf("expected cached RecentPRs preserved, got %+v", got.RecentPRs)
		}
		if got.PRsErr != "gh pr list failed" {
			t.Fatalf("expected PRsErr kept, got %q", got.PRsErr)
		}
		if len(got.WaitingForReview) != 1 || got.WaitingForReview[0].Number != 20 {
			t.Fatalf("expected fresh WaitingForReview, got %+v", got.WaitingForReview)
		}
		if !got.LastRefreshed.Equal(t2) {
			t.Fatalf("expected LastRefreshed updated to %v, got %v", t2, got.LastRefreshed)
		}
	})

	t.Run("total failure preserves all cached slices and prev LastRefreshed", func(t *testing.T) {
		next := Snapshot{
			RepoContext:   RepoContext{Owner: "gcg", Name: "ghp", Path: "/repo", IsGitRepo: true},
			PRsErr:        "auth failed",
			ReviewsErr:    "auth failed",
			IssuesErr:     "auth failed",
			LastRefreshed: t2,
		}
		got := MergeSnapshot(prev, next)
		if len(got.RecentPRs) != 1 || len(got.WaitingForReview) != 1 || len(got.AssignedIssues) != 1 {
			t.Fatalf("expected all cached slices preserved, got prs=%d reviews=%d issues=%d", len(got.RecentPRs), len(got.WaitingForReview), len(got.AssignedIssues))
		}
		if got.IssuesRepo != "gcg/issues" {
			t.Fatalf("expected prev IssuesRepo preserved on IssuesErr, got %q", got.IssuesRepo)
		}
		if !got.LastRefreshed.Equal(t1) {
			t.Fatalf("expected prev LastRefreshed %v preserved on total failure, got %v", t1, got.LastRefreshed)
		}
	})

	t.Run("non-git CWD with only reviews attempted and failing keeps prev LastRefreshed", func(t *testing.T) {
		prevNonGit := Snapshot{
			RepoContext:      RepoContext{Name: "tmp", Path: "/tmp", IsGitRepo: false},
			WaitingForReview: []PullRequest{{Number: 2, Title: "Cached Review"}},
			LastRefreshed:    t1,
		}
		nextNonGit := Snapshot{
			RepoContext:   RepoContext{Name: "tmp", Path: "/tmp", IsGitRepo: false},
			ReviewsErr:    "not logged in",
			LastRefreshed: t2,
		}
		got := MergeSnapshot(prevNonGit, nextNonGit)
		if len(got.WaitingForReview) != 1 {
			t.Fatalf("expected cached WaitingForReview preserved")
		}
		if !got.LastRefreshed.Equal(t1) {
			t.Fatalf("expected prev LastRefreshed %v preserved when only attempted section failed, got %v", t1, got.LastRefreshed)
		}
	})
}
