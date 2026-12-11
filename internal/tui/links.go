package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func hyperlink(url, text string) string {
	if strings.TrimSpace(url) == "" {
		return text
	}
	return ansi.SetHyperlink(url) + text + ansi.ResetHyperlink()
}
