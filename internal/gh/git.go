package gh

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gcg/ghp/internal/model"
)

var (
	sshRegex   = regexp.MustCompile(`^(?:ssh://)?git@([^:/]+)[:/]([^/]+)/(.+?)(?:\.git)?$`)
	httpsRegex = regexp.MustCompile(`^https?://([^/]+)/([^/]+)/(.+?)(?:\.git)?$`)
)

// DetectRepo inspects the given directory using git commands and returns model.RepoContext.
func (c *Client) DetectRepo(ctx context.Context, cwd string) model.RepoContext {
	ctxToken := cwd
	if ctxToken == "" {
		ctxToken = "."
	}

	fallbackName := filepath.Base(cwd)
	if fallbackName == "" || fallbackName == "." || fallbackName == "/" {
		fallbackName = "ghp"
	}

	rc := model.RepoContext{
		Path: cwd,
		Name: fallbackName,
	}

	// Check if inside work tree
	out, _, err := c.runner.Run(ctx, cwd, "git", "rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(string(out)) != "true" {
		return rc
	}
	rc.IsGitRepo = true

	// Get remote origin url
	// Get remote origin url
	out, _, err = c.runner.Run(ctx, cwd, "git", "config", "--get", "remote.origin.url")
	if err == nil {
		urlStr := strings.TrimSpace(string(out))
		if owner, repo := parseRepoURL(urlStr); owner != "" && repo != "" {
			rc.Owner = owner
			rc.Name = repo
		}
	}

	if rc.Name == "" || rc.Name == "." {
		rc.Name = fallbackName
	}

	// Branch
	out, _, err = c.runner.Run(ctx, cwd, "git", "branch", "--show-current")
	if err == nil {
		rc.Branch = strings.TrimSpace(string(out))
	}

	// Ahead/Behind upstream
	out, _, err = c.runner.Run(ctx, cwd, "git", "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	if err == nil {
		parts := strings.Fields(string(out))
		if len(parts) == 2 {
			var ahead, behind int
			_, _ = fmt.Sscanf(parts[0], "%d", &ahead)
			_, _ = fmt.Sscanf(parts[1], "%d", &behind)
			rc.Ahead = ahead
			rc.Behind = behind
		}
	}

	return rc
}

func parseRepoURL(rawURL string) (owner, repo string) {
	rawURL = strings.TrimSpace(rawURL)
	if m := sshRegex.FindStringSubmatch(rawURL); len(m) == 4 {
		return m[2], m[3]
	}
	if m := httpsRegex.FindStringSubmatch(rawURL); len(m) == 4 {
		return m[2], m[3]
	}
	return "", ""
}
