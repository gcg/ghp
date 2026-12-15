package gh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gcg/ghp/internal/model"
)

// ErrMissingNotificationsScope is returned when the gh auth token lacks the notifications OAuth scope.
var ErrMissingNotificationsScope = errors.New("missing notifications scope — run: gh auth refresh -s notifications")

type ghNotificationRaw struct {
	ID        string    `json:"id"`
	Unread    bool      `json:"unread"`
	Reason    string    `json:"reason"`
	UpdatedAt time.Time `json:"updated_at"`
	Subject   struct {
		Title string `json:"title"`
		URL   string `json:"url"`
		Type  string `json:"type"`
	} `json:"subject"`
	Repository struct {
		FullName string `json:"full_name"`
		HTMLURL  string `json:"html_url"`
	} `json:"repository"`
}

// FetchNotifications fetches unread notifications from the GitHub REST API via gh CLI.
func (c *Client) FetchNotifications(ctx context.Context, cwd string) ([]model.Notification, error) {
	stdout, stderr, err := c.runner.Run(ctx, cwd, "gh", "api", "/notifications?per_page=50")
	if err != nil {
		return nil, classifyNotificationErr(stderr, err)
	}

	var rawList []ghNotificationRaw
	if err := json.Unmarshal(stdout, &rawList); err != nil {
		return nil, err
	}

	out := make([]model.Notification, 0, len(rawList))
	subjectURLs := make(map[string]string, len(rawList))
	for _, r := range rawList {
		subjectURLs[r.ID] = r.Subject.URL
		out = append(out, model.Notification{
			ID:         r.ID,
			Title:      r.Subject.Title,
			Type:       r.Subject.Type,
			Reason:     r.Reason,
			Repository: r.Repository.FullName,
			URL:        notificationHTMLURL(r.Subject.Type, r.Subject.URL, r.Repository.FullName, r.Repository.HTMLURL),
			Unread:     r.Unread,
			UpdatedAt:  r.UpdatedAt,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
		return out[i].ID > out[j].ID
	})

	c.enrichNotificationStates(ctx, cwd, out, subjectURLs)

	return out, nil
}

type notificationSubjectRef struct {
	owner  string
	repo   string
	kind   string // "PullRequest" or "Issue"
	number int
	idx    int
}

func parseNotificationSubjectRef(subjectType, subjectURL string) (owner, repo, kind string, number int, ok bool) {
	if subjectType != "PullRequest" && subjectType != "Issue" {
		return "", "", "", 0, false
	}
	if subjectURL == "" {
		return "", "", "", 0, false
	}
	u, err := url.Parse(subjectURL)
	if err != nil {
		return "", "", "", 0, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := 0; i+4 < len(parts); i++ {
		if parts[i] != "repos" {
			continue
		}
		o, r, pathKind, idStr := parts[i+1], parts[i+2], parts[i+3], parts[i+4]
		if o == "" || r == "" {
			return "", "", "", 0, false
		}
		if (subjectType == "PullRequest" && pathKind != "pulls") || (subjectType == "Issue" && pathKind != "issues") {
			return "", "", "", 0, false
		}
		num, err := strconv.Atoi(idStr)
		if err != nil || num <= 0 {
			return "", "", "", 0, false
		}
		return o, r, subjectType, num, true
	}
	return "", "", "", 0, false
}

type gqlSubjectState struct {
	State       string `json:"state"`
	IsDraft     bool   `json:"isDraft"`
	StateReason string `json:"stateReason"`
}

type gqlNotificationStatesResp struct {
	Data map[string]map[string]*gqlSubjectState `json:"data"`
}

// enrichNotificationStates resolves PR/Issue states in a single batched GraphQL query.
// Failures and partial errors are ignored so notifications still render with fallback icons.
func (c *Client) enrichNotificationStates(ctx context.Context, cwd string, notifs []model.Notification, subjectURLs map[string]string) {
	byRepo := make(map[string][]notificationSubjectRef)
	var repoKeys []string

	for i, n := range notifs {
		owner, repo, kind, num, ok := parseNotificationSubjectRef(n.Type, subjectURLs[n.ID])
		if !ok {
			continue
		}
		key := owner + "/" + repo
		if _, exists := byRepo[key]; !exists {
			repoKeys = append(repoKeys, key)
		}
		byRepo[key] = append(byRepo[key], notificationSubjectRef{
			owner:  owner,
			repo:   repo,
			kind:   kind,
			number: num,
			idx:    i,
		})
	}
	if len(repoKeys) == 0 {
		return
	}
	sort.Strings(repoKeys)

	var q strings.Builder
	q.WriteString("query {")
	for rIdx, key := range repoKeys {
		refs := byRepo[key]
		fmt.Fprintf(&q, " r%d: repository(owner: %s, name: %s) {", rIdx, strconv.Quote(refs[0].owner), strconv.Quote(refs[0].repo))
		for _, ref := range refs {
			if ref.kind == "PullRequest" {
				fmt.Fprintf(&q, " n%d: pullRequest(number: %d) { state isDraft }", ref.idx, ref.number)
			} else {
				fmt.Fprintf(&q, " n%d: issue(number: %d) { state stateReason }", ref.idx, ref.number)
			}
		}
		q.WriteString(" }")
	}
	q.WriteString(" }")

	stdout, _, _ := c.runner.Run(ctx, cwd, "gh", "api", "graphql", "-f", "query="+q.String())
	if len(stdout) == 0 {
		return
	}

	var resp gqlNotificationStatesResp
	if err := json.Unmarshal(stdout, &resp); err != nil {
		return
	}
	for _, repoData := range resp.Data {
		for itemAlias, st := range repoData {
			if st == nil || !strings.HasPrefix(itemAlias, "n") {
				continue
			}
			idx, err := strconv.Atoi(itemAlias[1:])
			if err != nil || idx < 0 || idx >= len(notifs) {
				continue
			}
			notifs[idx].SubjectState = strings.ToUpper(strings.TrimSpace(st.State))
			notifs[idx].IsDraft = st.IsDraft
			notifs[idx].StateReason = strings.ToUpper(strings.TrimSpace(st.StateReason))
		}
	}
}

// MarkNotificationRead marks a notification thread as read via gh api.
func (c *Client) MarkNotificationRead(ctx context.Context, cwd, threadID string) error {
	id, err := sanitizeThreadID(threadID)
	if err != nil {
		return err
	}
	_, stderr, err := c.runner.Run(ctx, cwd, "gh", "api", "-X", "PATCH", "/notifications/threads/"+id)
	if err != nil {
		return classifyNotificationErr(stderr, err)
	}
	return nil
}

// MarkNotificationDone marks a notification thread as done (removing it from the inbox) via gh api.
func (c *Client) MarkNotificationDone(ctx context.Context, cwd, threadID string) error {
	id, err := sanitizeThreadID(threadID)
	if err != nil {
		return err
	}
	_, stderr, err := c.runner.Run(ctx, cwd, "gh", "api", "-X", "DELETE", "/notifications/threads/"+id)
	if err != nil {
		return classifyNotificationErr(stderr, err)
	}
	return nil
}

func sanitizeThreadID(threadID string) (string, error) {
	id := strings.TrimSpace(threadID)
	if id == "" || strings.ContainsAny(id, "/\\?# \t\r\n") {
		return "", fmt.Errorf("invalid notification thread id: %q", threadID)
	}
	return id, nil
}

func classifyNotificationErr(stderr []byte, err error) error {
	msg := strings.TrimSpace(string(stderr))
	if msg == "" {
		msg = err.Error()
	}
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "notifications") && (strings.Contains(lower, "scope") || strings.Contains(lower, "403")) {
		return ErrMissingNotificationsScope
	}
	if strings.Contains(lower, "http 403") && (strings.Contains(lower, "requires one of") || strings.Contains(lower, "resource not accessible")) {
		return ErrMissingNotificationsScope
	}
	return fmt.Errorf("%s", msg)
}

// notificationHTMLURL converts a GitHub API subject URL to a browser-openable web URL
// without making extra API calls.
func notificationHTMLURL(subjectType, subjectURL, repoFullName, repoHTMLURL string) string {
	baseRepo := strings.TrimRight(strings.TrimSpace(repoHTMLURL), "/")
	if baseRepo == "" && repoFullName != "" {
		baseRepo = "https://github.com/" + strings.TrimPrefix(repoFullName, "/")
	}

	if subjectURL != "" {
		if u, err := url.Parse(subjectURL); err == nil {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			// Look for .../repos/{owner}/{repo}/{kind}/{id}
			for i := 0; i+4 < len(parts); i++ {
				if parts[i] != "repos" {
					continue
				}
				owner, repo, kind, id := parts[i+1], parts[i+2], parts[i+3], parts[i+4]
				repoBase := baseRepo
				if repoBase == "" {
					repoBase = fmt.Sprintf("https://github.com/%s/%s", owner, repo)
				}
				switch kind {
				case "pulls":
					return repoBase + "/pull/" + id
				case "issues":
					return repoBase + "/issues/" + id
				case "commits":
					return repoBase + "/commit/" + id
				case "discussions":
					return repoBase + "/discussions/" + id
				case "releases":
					return repoBase + "/releases"
				}
			}
		}
	}

	if subjectType == "Release" && baseRepo != "" {
		return baseRepo + "/releases"
	}
	if baseRepo != "" {
		return baseRepo
	}
	return "https://github.com/notifications"
}
