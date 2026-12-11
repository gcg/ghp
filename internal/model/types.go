package model

import (
	"sort"
	"strings"
	"time"
)

// CheckState represents GitHub CI check status.
type CheckState string

const (
	CheckNone    CheckState = "NONE"
	CheckSuccess CheckState = "SUCCESS"
	CheckFailure CheckState = "FAILURE"
	CheckPending CheckState = "PENDING"
)

// Label represents a GitHub issue or PR label.
type Label struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

// PullRequest represents a GitHub pull request.
type PullRequest struct {
	Number         int        `json:"number"`
	Title          string     `json:"title"`
	URL            string     `json:"url"`
	State          string     `json:"state"` // OPEN, CLOSED, MERGED
	IsDraft        bool       `json:"isDraft"`
	Author         string     `json:"author"`
	HeadRefName    string     `json:"headRefName"`
	BaseRefName    string     `json:"baseRefName"`
	Repository     string     `json:"repository"`     // owner/repo
	ReviewDecision string     `json:"reviewDecision"` // APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED, etc.
	CheckState     CheckState `json:"checkState"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	Additions      int        `json:"additions"`
	Deletions      int        `json:"deletions"`
}

// Issue represents a GitHub issue.
type Issue struct {
	Number     int       `json:"number"`
	Title      string    `json:"title"`
	URL        string    `json:"url"`
	State      string    `json:"state"`
	Author     string    `json:"author"`
	Repository string    `json:"repository"`
	Labels     []Label   `json:"labels"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// RepoContext represents the current working repository context.
type RepoContext struct {
	Owner     string `json:"owner"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	IsGitRepo bool   `json:"isGitRepo"`
	Branch    string `json:"branch"`
	Ahead     int    `json:"ahead"`
	Behind    int    `json:"behind"`
}

// Snapshot represents a cached dashboard snapshot.
type Snapshot struct {
	RepoContext      RepoContext   `json:"repoContext"`
	IssuesRepo       string        `json:"issues_repo,omitempty"`
	RecentPRs        []PullRequest `json:"recentPRs"`
	WaitingForReview []PullRequest `json:"waitingForReview"`
	AssignedIssues   []Issue       `json:"assignedIssues"`
	LastRefreshed    time.Time     `json:"lastRefreshed"`
	PRsErr           string        `json:"prsErr,omitempty"`
	ReviewsErr       string        `json:"reviewsErr,omitempty"`
	IssuesErr        string        `json:"issuesErr,omitempty"`
}

// MergeSnapshot merges a freshly fetched snapshot with a previously cached one.
// For each section that errored in next, the previous cached slice is preserved
// while keeping the new error message. LastRefreshed is only updated when at
// least one attempted section succeeded (otherwise prev.LastRefreshed is kept
// if non-zero).
func MergeSnapshot(prev, next Snapshot) Snapshot {
	merged := next

	if merged.RepoContext.Path == "" && prev.RepoContext.Path != "" {
		merged.RepoContext = prev.RepoContext
	}

	if next.PRsErr != "" {
		merged.RecentPRs = prev.RecentPRs
	}
	if next.ReviewsErr != "" {
		merged.WaitingForReview = prev.WaitingForReview
	}
	if next.IssuesErr != "" {
		merged.AssignedIssues = prev.AssignedIssues
		if strings.TrimSpace(merged.IssuesRepo) == "" && strings.TrimSpace(prev.IssuesRepo) != "" {
			merged.IssuesRepo = prev.IssuesRepo
		}
	}

	anySuccess := next.ReviewsErr == "" ||
		(next.RepoContext.IsGitRepo && next.PRsErr == "") ||
		((next.RepoContext.IsGitRepo || strings.TrimSpace(next.IssuesRepo) != "") && next.IssuesErr == "")
	if !anySuccess && !prev.LastRefreshed.IsZero() {
		merged.LastRefreshed = prev.LastRefreshed
	}

	return merged
}

// SortReviews sorts pull requests by review priority:
// review needed (empty or REVIEW_REQUIRED) < changes requested < approved < draft
func SortReviews(prs []PullRequest) {
	sort.SliceStable(prs, func(i, j int) bool {
		pi := reviewPriority(prs[i])
		pj := reviewPriority(prs[j])
		if pi != pj {
			return pi < pj
		}
		return prs[i].UpdatedAt.After(prs[j].UpdatedAt)
	})
}

func reviewPriority(pr PullRequest) int {
	if pr.IsDraft {
		return 4
	}
	switch pr.ReviewDecision {
	case "", "REVIEW_REQUIRED":
		return 1
	case "CHANGES_REQUESTED":
		return 2
	case "APPROVED":
		return 3
	default:
		return 1
	}
}

// FindBranchPR finds a pull request matching the given branch name from a list,
// preferring open PRs over closed/merged ones.
func FindBranchPR(branch string, prs []PullRequest) *PullRequest {
	if branch == "" {
		return nil
	}
	var best *PullRequest
	for i := range prs {
		if prs[i].HeadRefName != branch {
			continue
		}
		if best == nil {
			best = &prs[i]
		} else if prs[i].State == "OPEN" && best.State != "OPEN" {
			best = &prs[i]
		}
	}
	return best
}

// FormatRelativeTime formats a time.Time relative to now in a concise format
// (e.g., "just now", "2s ago", "45s ago", "12m ago", "3h ago", "4d ago"). Returns "never" for zero time.
func FormatRelativeTime(t, now time.Time) string {
	if t.IsZero() {
		return "never"
	}
	diff := now.Sub(t)
	if diff < 0 {
		diff = 0
	}

	if diff < time.Second {
		return "just now"
	}
	if diff < time.Minute {
		return formatInt(int(diff.Seconds())) + "s ago"
	}
	if diff < time.Hour {
		return formatInt(int(diff.Minutes())) + "m ago"
	}
	if diff < 24*time.Hour {
		return formatInt(int(diff.Hours())) + "h ago"
	}
	return formatInt(int(diff.Hours()/24)) + "d ago"
}

func formatInt(n int) string {
	if n < 0 {
		n = 0
	}
	buf := [20]byte{}
	i := len(buf)
	for n >= 10 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	i--
	buf[i] = byte('0' + n)
	return string(buf[i:])
}
