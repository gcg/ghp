package gh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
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
	for _, r := range rawList {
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

	return out, nil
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
