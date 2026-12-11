package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func renderTitledPane(leftTitle, rightMeta, body string, width, height int, focused bool) string {
	if width < 5 {
		width = 5
	}
	if height < 3 {
		height = 3
	}

	borderColorStyle := styleBorder
	if focused {
		borderColorStyle = styleBorderFocused
	}

	innerW := width - 2
	innerH := height - 2

	maxTitleW := innerW - 2
	if maxTitleW < 1 {
		maxTitleW = 1
	}

	leftPart := " " + ansi.Truncate(leftTitle, maxTitleW, "…") + " "
	rightPart := ""
	if rightMeta != "" {
		remW := maxTitleW - ansi.StringWidth(leftPart)
		if remW > 2 {
			rightPart = " " + ansi.Truncate(rightMeta, remW-2, "…") + " "
		}
	}

	dashLen := innerW - ansi.StringWidth(leftPart) - ansi.StringWidth(rightPart)
	if dashLen < 1 {
		dashLen = 1
	}
	dashes := strings.Repeat("─", dashLen)

	topLine := "╭" + leftPart + dashes + rightPart + "╮"
	topLine = ansi.Truncate(topLine, width, "")
	if ansi.StringWidth(topLine) < width {
		topLine += strings.Repeat("─", width-ansi.StringWidth(topLine))
	}
	topLine = borderColorStyle.Render(topLine)

	bottomLine := "╰" + strings.Repeat("─", innerW) + "╯"
	bottomLine = borderColorStyle.Render(bottomLine)

	bodyLines := strings.Split(body, "\n")
	var formattedBody []string
	for i := 0; i < innerH; i++ {
		line := ""
		if i < len(bodyLines) {
			line = bodyLines[i]
		}
		line = ansi.Truncate(line, innerW, "")
		pad := innerW - ansi.StringWidth(line)
		if pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		side := borderColorStyle.Render("│")
		formattedBody = append(formattedBody, side+line+side)
	}

	var sb strings.Builder
	sb.WriteString(topLine)
	sb.WriteString("\n")
	for _, l := range formattedBody {
		sb.WriteString(l)
		sb.WriteString("\n")
	}
	sb.WriteString(bottomLine)

	return sb.String()
}
