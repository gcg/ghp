package model

import "time"

// Notification represents a GitHub notification thread in the user's inbox.
type Notification struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Type         string    `json:"type"`                   // PullRequest, Issue, Discussion, Release, Commit, CheckSuite, etc.
	Reason       string    `json:"reason"`                 // review_requested, mention, assign, comment, ci_activity, subscribed, etc.
	Repository   string    `json:"repository"`             // owner/repo
	URL          string    `json:"url"`                    // Browser HTML URL
	Unread       bool      `json:"unread"`
	UpdatedAt    time.Time `json:"updatedAt"`
	SubjectState string    `json:"subjectState,omitempty"` // OPEN, CLOSED, MERGED
	IsDraft      bool      `json:"isDraft,omitempty"`      // PullRequest draft status
	StateReason  string    `json:"stateReason,omitempty"`  // Issue stateReason: COMPLETED, NOT_PLANNED, REOPENED
}

// NotificationsSnapshot represents a cached notifications inbox snapshot.
type NotificationsSnapshot struct {
	Notifications []Notification `json:"notifications"`
	LastRefreshed time.Time      `json:"lastRefreshed"`
	Err           string         `json:"err,omitempty"`
}

// MergeNotificationsSnapshot merges a freshly fetched notifications snapshot with
// a previously cached one. When next contains an error, previous notifications and
// non-zero LastRefreshed are preserved while keeping next.Err.
func MergeNotificationsSnapshot(prev, next NotificationsSnapshot) NotificationsSnapshot {
	merged := next
	if next.Err != "" {
		merged.Notifications = prev.Notifications
		if !prev.LastRefreshed.IsZero() {
			merged.LastRefreshed = prev.LastRefreshed
		}
	}
	return merged
}
