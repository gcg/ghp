package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

type LatestReleaseFetcher func(ctx context.Context) (string, error)

type LatestReleaseMsg struct {
	Tag string
	Err error
}

func NewLatestReleaseFetcher(client *http.Client, apiBase, repo, token string) LatestReleaseFetcher {
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	if apiBase == "" {
		apiBase = "https://api.github.com"
	}
	if repo == "" {
		repo = "gcg/ghp"
	}

	return func(ctx context.Context) (string, error) {
		reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()

		url := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimSuffix(apiBase, "/"), repo)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", "ghp")
		req.Header.Set("Accept", "application/vnd.github+json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}

		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("github api status %d", resp.StatusCode)
		}

		var data struct {
			TagName string `json:"tag_name"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
			return "", err
		}
		if data.TagName == "" {
			return "", fmt.Errorf("empty tag_name in response")
		}
		return data.TagName, nil
	}
}

func defaultLatestReleaseFetcher() LatestReleaseFetcher {
	return NewLatestReleaseFetcher(nil, "https://api.github.com", "gcg/ghp", "")
}

func CompareVersions(current, latest string) (int, bool) {
	currClean := cleanVersion(current)
	latClean := cleanVersion(latest)

	if currClean == "" || latClean == "" || current == "dev" || latest == "dev" {
		return 0, false
	}

	cMaj, cMin, cPat, cOk := parseSemver(currClean)
	lMaj, lMin, lPat, lOk := parseSemver(latClean)
	if !cOk || !lOk {
		return 0, false
	}

	if cMaj != lMaj {
		if cMaj < lMaj {
			return -1, true
		}
		return 1, true
	}
	if cMin != lMin {
		if cMin < lMin {
			return -1, true
		}
		return 1, true
	}
	if cPat != lPat {
		if cPat < lPat {
			return -1, true
		}
		return 1, true
	}
	return 0, true
}

func cleanVersion(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		v = v[1:]
	}
	// Strip git-describe / pre-release suffixes (e.g. 1.0.0-3-gabc1234, 1.0.0-dirty, 1.0.0-rc1)
	if idx := strings.IndexAny(v, "-+"); idx != -1 {
		v = v[:idx]
	}
	return v
}

func parseSemver(v string) (int, int, int, bool) {
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, 0, 0, false
	}
	maj, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, 0, false
	}
	min, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, 0, false
	}
	pat := 0
	if len(parts) == 3 {
		p, err := strconv.Atoi(parts[2])
		if err != nil {
			return 0, 0, 0, false
		}
		pat = p
	}
	return maj, min, pat, true
}

func renderAboutPopup(version, latest string, loading bool, fetchErr string, width, paneH int) string {
	boxW := 56
	boxH := 10

	tagline := styleMuted.Render("GitHub Pulse / Pane — CWD-aware GitHub dashboard")
	verStr := version
	if verStr == "" {
		verStr = "dev"
	}
	verLine := styleAccent.Render("Version:   ") + verStr

	latestDisplay := latest
	if loading {
		latestDisplay = styleMuted.Render("checking…")
	} else if fetchErr != "" || latest == "" {
		latestDisplay = styleMuted.Render("unavailable")
	} else {
		cmp, ok := CompareVersions(version, latest)
		if !ok {
			latestDisplay = latest
		} else if cmp < 0 {
			latestDisplay = styleWarn.Render(latest + " (↑ update available)")
		} else {
			latestDisplay = styleSuccess.Render(latest + " (✓ up to date)")
		}
	}
	latestLine := styleAccent.Render("Latest:    ") + latestDisplay

	repoLine := styleAccent.Render("Repo:      ") + styleCyan.Render("https://github.com/gcg/ghp")

	body := fmt.Sprintf("\n  %s\n\n  %s\n  %s\n  %s\n\n  %s", tagline, verLine, latestLine, repoLine, styleMuted.Render("press any key to close"))

	pane := renderTitledPane("About ghp", "ESC close", body, boxW, boxH, true)
	return lipgloss.Place(boxW+4, boxH+2, lipgloss.Center, lipgloss.Center, pane)
}
