package gh

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gcg/ghp/internal/model"
)

// Client interacts with git and gh CLI.
type Client struct {
	runner Runner
}

// NewClient creates a new Client with the given Runner.
func NewClient(r Runner) *Client {
	if r == nil {
		r = ExecRunner{}
	}
	return &Client{runner: r}
}

type ghPRRaw struct {
	Number            int             `json:"number"`
	Title             string          `json:"title"`
	URL               string          `json:"url"`
	State             string          `json:"state"`
	IsDraft           bool            `json:"isDraft"`
	Author            jsonAuthor      `json:"author"`
	HeadRefName       string          `json:"headRefName"`
	BaseRefName       string          `json:"baseRefName"`
	Repository        jsonRepo        `json:"repository"`
	ReviewDecision    string          `json:"reviewDecision"`
	StatusCheckRollup jsonCheckRollup `json:"statusCheckRollup"`
	UpdatedAt         time.Time       `json:"updatedAt"`
}

type jsonAuthor struct {
	Login string `json:"login"`
}

type jsonRepo struct {
	Name          string `json:"name"`
	NameWithOwner string `json:"nameWithOwner"`
}

type jsonCheckRollup struct {
	State string `json:"state"` // GraphQL rollup state or REST rollup array/object
	// For REST API (gh pr list --json statusCheckRollup), statusCheckRollup might be a list of objects or a string or object.
	// Actually gh CLI documentation / github REST API returns statusCheckRollup as an array or object depending on version,
	// but let's handle both or flexible unmarshaling if needed, or parse state.
}

// UnmarshalJSON custom unmarshaler for jsonCheckRollup to handle various gh CLI JSON outputs for statusCheckRollup
func (c *jsonCheckRollup) UnmarshalJSON(data []byte) error {
	// Can be a string like "SUCCESS", or an array of objects, or an object with state.
	dataStr := strings.TrimSpace(string(data))
	if dataStr == "" || dataStr == "null" {
		c.State = ""
		return nil
	}
	if dataStr[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err == nil {
			c.State = s
			return nil
		}
	}
	var obj struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(data, &obj); err == nil && obj.State != "" {
		c.State = obj.State
		return nil
	}
	var arr []struct {
		State      string `json:"state"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
	}
	if err := json.Unmarshal(data, &arr); err == nil {
		// reduce checks
		worst := ""
		for _, item := range arr {
			st := item.State
			if st == "" {
				st = item.Conclusion
			}
			if st == "" {
				st = item.Status
			}
			st = strings.ToUpper(st)
			if isFailureState(st) {
				c.State = "FAILURE"
				return nil
			}
			if isPendingState(st) {
				worst = "PENDING"
			} else if st == "SUCCESS" && worst == "" {
				worst = "SUCCESS"
			}
		}
		if worst != "" {
			c.State = worst
		}
		return nil
	}
	return nil
}

func isFailureState(s string) bool {
	s = strings.ToUpper(s)
	return s == "FAILURE" || s == "ERROR" || s == "TIMED_OUT" || s == "ACTION_REQUIRED" || s == "STARTUP_FAILURE"
}

func isPendingState(s string) bool {
	s = strings.ToUpper(s)
	return s == "PENDING" || s == "IN_PROGRESS" || s == "QUEUED" || s == "EXPECTED" || s == "WAITING"
}

func reduceCheckState(stateStr string) model.CheckState {
	stateStr = strings.ToUpper(stateStr)
	if isFailureState(stateStr) {
		return model.CheckFailure
	}
	if isPendingState(stateStr) {
		return model.CheckPending
	}
	if stateStr == "SUCCESS" || stateStr == "NEUTRAL" || stateStr == "SKIPPED" {
		return model.CheckSuccess
	}
	return model.CheckNone
}

// FetchRecentPRs fetches open, merged, and closed PRs concurrently, deduplicates by Number (open > merged > closed).
func (c *Client) FetchRecentPRs(ctx context.Context, cwd string) ([]model.PullRequest, error) {
	jsonFields := "number,title,isDraft,author,reviewDecision,state,headRefName,baseRefName,url,statusCheckRollup,updatedAt"

	states := []string{"open", "merged", "closed"}
	limits := map[string]string{"open": "30", "merged": "5", "closed": "5"}

	var wg sync.WaitGroup
	results := make([][]model.PullRequest, 3)
	errs := make([]error, 3)

	for i, st := range states {
		wg.Add(1)
		go func(idx int, state string) {
			defer wg.Done()
			limit := limits[state]
			stdout, stderr, err := c.runner.Run(ctx, cwd, "gh", "pr", "list", "--state", state, "--limit", limit, "--json", jsonFields)
			if err != nil {
				errMsg := strings.TrimSpace(string(stderr))
				if errMsg == "" {
					errMsg = err.Error()
				}
				errs[idx] = fmt.Errorf("%s", errMsg)
				return
			}
			var rawList []ghPRRaw
			if err := json.Unmarshal(stdout, &rawList); err != nil {
				errs[idx] = err
				return
			}
			var prs []model.PullRequest
			for _, r := range rawList {
				repoName := r.Repository.NameWithOwner
				if repoName == "" {
					repoName = r.Repository.Name
				}
				prs = append(prs, model.PullRequest{
					Number:         r.Number,
					Title:          r.Title,
					URL:            r.URL,
					State:          strings.ToUpper(r.State),
					IsDraft:        r.IsDraft,
					Author:         r.Author.Login,
					HeadRefName:    r.HeadRefName,
					BaseRefName:    r.BaseRefName,
					Repository:     repoName,
					ReviewDecision: r.ReviewDecision,
					CheckState:     reduceCheckState(r.StatusCheckRollup.State),
					UpdatedAt:      r.UpdatedAt,
				})
			}
			results[idx] = prs
		}(i, st)
	}
	wg.Wait()

	// If ALL failed, return error
	allFailed := true
	for _, e := range errs {
		if e == nil {
			allFailed = false
			break
		}
	}
	if allFailed {
		return nil, fmt.Errorf("all pr list requests failed: open=%v, merged=%v, closed=%v", errs[0], errs[1], errs[2])
	}

	// Deduplicate by Number, prioritizing OPEN > MERGED > CLOSED
	statePriority := func(state string) int {
		switch strings.ToUpper(state) {
		case "OPEN":
			return 3
		case "MERGED":
			return 2
		case "CLOSED":
			return 1
		default:
			return 0
		}
	}

	prMap := make(map[int]model.PullRequest)
	for _, prList := range results {
		for _, pr := range prList {
			existing, ok := prMap[pr.Number]
			if !ok {
				prMap[pr.Number] = pr
			} else {
				if statePriority(pr.State) > statePriority(existing.State) {
					prMap[pr.Number] = pr
				}
			}
		}
	}

	var finalPRs []model.PullRequest
	for _, pr := range prMap {
		finalPRs = append(finalPRs, pr)
	}
	sort.SliceStable(finalPRs, func(i, j int) bool {
		pi := statePriority(finalPRs[i].State)
		pj := statePriority(finalPRs[j].State)
		if pi != pj {
			return pi > pj // OPEN (3) > MERGED (2) > CLOSED (1)
		}
		if !finalPRs[i].UpdatedAt.Equal(finalPRs[j].UpdatedAt) {
			return finalPRs[i].UpdatedAt.After(finalPRs[j].UpdatedAt)
		}
		return finalPRs[i].Number > finalPRs[j].Number
	})
	return finalPRs, nil
}

// FetchWaitingReviews fetches PRs awaiting user's review via GraphQL.
func (c *Client) FetchWaitingReviews(ctx context.Context, cwd string) ([]model.PullRequest, error) {
	query := `query { search(query: "is:pr is:open review-requested:@me", type: ISSUE, first: 20) { nodes { ... on PullRequest { number title url isDraft reviewDecision mergeable updatedAt author { login } repository { name nameWithOwner } commits(last: 1) { nodes { commit { statusCheckRollup { state } } } } } } } }`

	stdout, stderr, err := c.runner.Run(ctx, cwd, "gh", "api", "graphql", "-f", "query="+query)
	if err != nil {
		errMsg := strings.TrimSpace(string(stderr))
		if errMsg == "" {
			errMsg = err.Error()
		}
		return nil, fmt.Errorf("%s", errMsg)
	}

	var resp struct {
		Data struct {
			Search struct {
				Nodes []struct {
					Number         int       `json:"number"`
					Title          string    `json:"title"`
					URL            string    `json:"url"`
					IsDraft        bool      `json:"isDraft"`
					ReviewDecision string    `json:"reviewDecision"`
					Mergeable      string    `json:"mergeable"`
					UpdatedAt      time.Time `json:"updatedAt"`
					Author         struct {
						Login string `json:"login"`
					} `json:"author"`
					Repository struct {
						Name          string `json:"name"`
						NameWithOwner string `json:"nameWithOwner"`
					} `json:"repository"`
					Commits struct {
						Nodes []struct {
							Commit struct {
								StatusCheckRollup struct {
									State string `json:"state"`
								} `json:"statusCheckRollup"`
							} `json:"commit"`
						} `json:"nodes"`
					} `json:"commits"`
				} `json:"nodes"`
			} `json:"search"`
		} `json:"data"`
	}

	if err := json.Unmarshal(stdout, &resp); err != nil {
		return nil, err
	}

	var prs []model.PullRequest
	for _, node := range resp.Data.Search.Nodes {
		var checkState model.CheckState
		if len(node.Commits.Nodes) > 0 {
			st := node.Commits.Nodes[0].Commit.StatusCheckRollup.State
			st = strings.ToUpper(st)
			if st == "FAILURE" || st == "ERROR" {
				checkState = model.CheckFailure
			} else if st == "PENDING" || st == "EXPECTED" {
				checkState = model.CheckPending
			} else if st == "SUCCESS" {
				checkState = model.CheckSuccess
			}
		}

		repoName := node.Repository.NameWithOwner
		if repoName == "" {
			repoName = node.Repository.Name
		}

		prs = append(prs, model.PullRequest{
			Number:         node.Number,
			Title:          node.Title,
			URL:            node.URL,
			State:          "OPEN",
			IsDraft:        node.IsDraft,
			Author:         node.Author.Login,
			Repository:     repoName,
			ReviewDecision: node.ReviewDecision,
			CheckState:     checkState,
			UpdatedAt:      node.UpdatedAt,
		})
	}

	model.SortReviews(prs)
	return prs, nil
}

// FetchAssignedIssues fetches open issues assigned to the user.
func (c *Client) FetchAssignedIssues(ctx context.Context, cwd, issuesRepo string) ([]model.Issue, error) {
	args := []string{"issue", "list", "--state", "open", "--assignee", "@me", "--limit", "15", "--json", "number,title,labels,url,updatedAt,author"}
	if strings.TrimSpace(issuesRepo) != "" {
		args = append(args, "-R", issuesRepo)
	}

	stdout, stderr, err := c.runner.Run(ctx, cwd, "gh", args...)
	if err != nil {
		errMsg := strings.TrimSpace(string(stderr))
		if errMsg == "" {
			errMsg = err.Error()
		}
		return nil, fmt.Errorf("%s", errMsg)
	}

	var rawList []struct {
		Number    int           `json:"number"`
		Title     string        `json:"title"`
		URL       string        `json:"url"`
		State     string        `json:"state"`
		UpdatedAt time.Time     `json:"updatedAt"`
		Author    jsonAuthor    `json:"author"`
		Labels    []model.Label `json:"labels"`
	}

	if err := json.Unmarshal(stdout, &rawList); err != nil {
		return nil, err
	}

	repoFallback := issuesRepo
	if repoFallback == "" {
		repoFallback = filepath.Base(cwd)
	}

	var issues []model.Issue
	for _, r := range rawList {
		issues = append(issues, model.Issue{
			Number:     r.Number,
			Title:      r.Title,
			URL:        r.URL,
			State:      strings.ToUpper(r.State),
			Author:     r.Author.Login,
			Repository: repoFallback,
			Labels:     r.Labels,
			UpdatedAt:  r.UpdatedAt,
		})
	}
	return issues, nil
}

// SnapshotExt extends model.Snapshot to include section error fields if required by task description / tests.
// Let's check what model.Snapshot has. In internal/model/types.go:
// type Snapshot struct { RepoContext RepoContext, RecentPRs []PullRequest, WaitingForReview []PullRequest, AssignedIssues []Issue, LastRefreshed time.Time }
// Wait, does task description mention PRsErr, ReviewsErr, IssuesErr?
// Task description: "storing per-section error strings ('PRsErr', 'ReviewsErr', 'IssuesErr') without failing other sections, and setting 'FetchedAt: time.Now()'."
// Wait! Let's check if model.Snapshot or a local Snapshot struct or fields are expected. Let's inspect model/types.go or check if we should check model definition or add fields if needed.
// Wait, model/types.go has LastRefreshed time.Time. Does it have PRsErr, ReviewsErr, IssuesErr? Let's check model/types.go lines 61-68.
