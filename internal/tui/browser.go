package tui

import (
	"errors"
	"net/url"
	"os/exec"
	"runtime"
)

type BrowserOpener func(url string) error

func DefaultBrowserOpener(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("invalid or non-http url")
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rawURL)
	case "linux":
		cmd = exec.Command("xdg-open", rawURL)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", rawURL)
	default:
		return errors.New("unsupported platform")
	}

	return cmd.Start()
}
