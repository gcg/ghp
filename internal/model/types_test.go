package model

import (
	"testing"
	"time"
)

func TestSortReviews(t *testing.T) {
	// Priority order: review needed < changes requested < approved < draft / none
	now := time.Now()
	prs := []PullRequest{
		{Number: 1, Title: "Draft PR", IsDraft: true, UpdatedAt: now},
		{Number: 2, Title: "Approved PR", ReviewDecision: "APPROVED", UpdatedAt: now},
		{Number: 3, Title: "Changes Requested PR", ReviewDecision: "CHANGES_REQUESTED", UpdatedAt: now},
		{Number: 4, Title: "Review Needed PR", ReviewDecision: "REVIEW_REQUIRED", UpdatedAt: now},
	}

	SortReviews(prs)

	// Expected order:
	// 1. Review Needed (4)
	// 2. Changes Requested (3)
	// 3. Approved (2)
	// 4. Draft (1)
	if prs[0].Number != 4 || prs[1].Number != 3 || prs[2].Number != 2 || prs[3].Number != 1 {
		t.Errorf("unexpected sort order: got [%d, %d, %d, %d], want [4, 3, 2, 1]",
			prs[0].Number, prs[1].Number, prs[2].Number, prs[3].Number)
	}
}

func TestFindBranchPR(t *testing.T) {
	prs := []PullRequest{
		{Number: 10, HeadRefName: "feature-branch", State: "CLOSED"},
		{Number: 20, HeadRefName: "feature-branch", State: "OPEN"},
		{Number: 30, HeadRefName: "other-branch", State: "OPEN"},
	}

	// Should prefer OPEN PR over CLOSED PR for the same branch
	pr := FindBranchPR("feature-branch", prs)
	if pr == nil || pr.Number != 20 {
		t.Errorf("FindBranchPR('feature-branch') = %v, want PR #20", pr)
	}

	nilPr := FindBranchPR("nonexistent", prs)
	if nilPr != nil {
		t.Errorf("FindBranchPR('nonexistent') = %v, want nil", nilPr)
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
		{"just now", base.Add(-5 * time.Second), "just now"},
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
