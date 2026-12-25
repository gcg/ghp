package gh

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/gcg/ghp/internal/model"
)

// FetchAll calls DetectRepo, then concurrently fetches RecentPRs (when IsGitRepo),
// WaitingForReview (always), and AssignedIssues (when IsGitRepo || issuesRepo != ""),
// with at most limit items each, capturing per-section errors and setting LastRefreshed / FetchedAt.
func (c *Client) FetchAll(ctx context.Context, cwd, issuesRepo string, limit int) model.Snapshot {
	repoCtx := c.DetectRepo(ctx, cwd)

	var (
		wg                            sync.WaitGroup
		prs                           []model.PullRequest
		reviews                       []model.PullRequest
		issues                        []model.Issue
		prsErr, reviewsErr, issuesErr error
	)

	// 1. Recent PRs
	if repoCtx.IsGitRepo {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			prs, err = c.FetchRecentPRs(ctx, cwd, limit)
			if err != nil {
				prsErr = err
			}
		}()
	}

	// 2. Waiting Reviews
	wg.Add(1)
	go func() {
		defer wg.Done()
		var err error
		reviews, err = c.FetchWaitingReviews(ctx, cwd, limit)
		if err != nil {
			reviewsErr = err
		}
	}()

	trimmedIssuesRepo := strings.TrimSpace(issuesRepo)

	// 3. Assigned Issues
	if repoCtx.IsGitRepo || trimmedIssuesRepo != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			issues, err = c.FetchAssignedIssues(ctx, cwd, trimmedIssuesRepo, limit)
			if err != nil {
				issuesErr = err
			}
		}()
	}

	wg.Wait()

	now := time.Now()
	snap := model.Snapshot{
		RepoContext:      repoCtx,
		IssuesRepo:       trimmedIssuesRepo,
		RecentPRs:        prs,
		WaitingForReview: reviews,
		AssignedIssues:   issues,
		LastRefreshed:    now,
	}

	if prsErr != nil {
		snap.PRsErr = prsErr.Error()
	}
	if reviewsErr != nil {
		snap.ReviewsErr = reviewsErr.Error()
	}
	if issuesErr != nil {
		snap.IssuesErr = issuesErr.Error()
	}

	return snap
}
