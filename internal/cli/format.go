package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gcg/ghp/internal/model"
)

func FormatJSON(snap model.Snapshot) ([]byte, error) {
	return json.MarshalIndent(snap, "", "  ")
}

func FormatPlain(snap model.Snapshot, now time.Time) string {
	var sb strings.Builder

	repoLabel := snap.RepoContext.Owner + "/" + snap.RepoContext.Name
	if snap.RepoContext.Owner == "" && snap.RepoContext.Name == "" {
		repoLabel = "cwd"
	}
	if snap.RepoContext.Branch != "" {
		repoLabel += " (" + snap.RepoContext.Branch + ")"
	}

	sb.WriteString(fmt.Sprintf("=== ghp: %s ===\n", repoLabel))

	// Recent PRs
	sb.WriteString("\n## Recent PRs\n")
	if snap.PRsErr != "" {
		sb.WriteString(fmt.Sprintf("Error: %s\n", snap.PRsErr))
	} else if len(snap.RecentPRs) == 0 {
		sb.WriteString("No recent pull requests found.\n")
	} else {
		for _, pr := range snap.RecentPRs {
			draftTag := ""
			if pr.IsDraft {
				draftTag = " [Draft]"
			}
			sb.WriteString(fmt.Sprintf("- [#%d %s](%s) (%s)%s\n", pr.Number, pr.Title, pr.URL, pr.State, draftTag))
		}
	}

	// Waiting for Review
	sb.WriteString("\n## Waiting for Review\n")
	if snap.ReviewsErr != "" {
		sb.WriteString(fmt.Sprintf("Error: %s\n", snap.ReviewsErr))
	} else if len(snap.WaitingForReview) == 0 {
		sb.WriteString("No pull requests waiting for review.\n")
	} else {
		for _, pr := range snap.WaitingForReview {
			sb.WriteString(fmt.Sprintf("- [%s#%d %s](%s) (Author: %s)\n", pr.Repository, pr.Number, pr.Title, pr.URL, pr.Author))
		}
	}

	// Assigned Issues
	sb.WriteString("\n## Assigned Issues\n")
	if snap.IssuesErr != "" {
		sb.WriteString(fmt.Sprintf("Error: %s\n", snap.IssuesErr))
	} else if len(snap.AssignedIssues) == 0 {
		sb.WriteString("No assigned issues found.\n")
	} else {
		for _, issue := range snap.AssignedIssues {
			sb.WriteString(fmt.Sprintf("- [%s#%d %s](%s)\n", issue.Repository, issue.Number, issue.Title, issue.URL))
		}
	}

	if !snap.LastRefreshed.IsZero() {
		freshness := ""
		if !now.IsZero() {
			diff := now.Sub(snap.LastRefreshed)
			if diff < 0 {
				diff = 0
			}
			freshness = fmt.Sprintf(" (refreshed %s ago)", diff.Round(time.Second))
		}
		sb.WriteString(fmt.Sprintf("\nLast refreshed: %s%s\n", snap.LastRefreshed.Format(time.RFC3339), freshness))
	}

	return sb.String()
}
