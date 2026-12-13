package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// paneHorizontalPadding returns the left/right inner space count inside renderTitledPane.
func paneHorizontalPadding(width int) int {
	if width >= 12 {
		return 2
	}
	if width >= 8 {
		return 1
	}
	return 0
}

// renderTitledPane renders a rounded Charm box of exact display dimensions (width x height)
// with independently styled leftTitle and rightMeta embedded in the top border and
// generous horizontal padding inside the walls.
func renderTitledPane(leftTitle, rightMeta, body string, width, height int, focused bool) string {
	if width < 6 {
		width = 6
	}
	if height < 3 {
		height = 3
	}

	bs := styleBorder
	if focused {
		bs = styleBorderFocused
	}

	topLine := renderTopBorder(leftTitle, rightMeta, width, bs)

	hPad := paneHorizontalPadding(width)
	padStr := strings.Repeat(" ", hPad)
	innerW := width - 2 - (2 * hPad)
	if innerW < 1 {
		innerW = 1
	}
	innerH := height - 2

	leftWall := bs.Render("│") + padStr
	rightWall := padStr + bs.Render("│")

	bodyLines := strings.Split(body, "\n")
	lines := make([]string, 0, height)
	lines = append(lines, topLine)
	for i := 0; i < innerH; i++ {
		line := ""
		if i < len(bodyLines) {
			line = bodyLines[i]
		}
		w := lipgloss.Width(line)
		if w > innerW {
			line = ansi.Truncate(line, innerW, "")
			w = lipgloss.Width(line)
		}
		if pad := innerW - w; pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		lines = append(lines, leftWall+line+rightWall)
	}
	lines = append(lines, bs.Render("╰"+strings.Repeat("─", width-2)+"╯"))
	return strings.Join(lines, "\n")
}

func renderTopBorder(leftTitle, rightMeta string, width int, bs lipgloss.Style) string {
	// Outer caps: "╭─" (2) and "─╮" (2) => budget = width - 4.
	budget := width - 4
	if budget < 4 {
		return bs.Render("╭" + strings.Repeat("─", width-2) + "╮")
	}

	left := strings.TrimSpace(leftTitle)
	right := strings.TrimSpace(rightMeta)

	leftW, rightW := 0, 0
	if left != "" {
		leftW = lipgloss.Width(left) + 2 // " " + left + " "
	}
	if right != "" {
		rightW = lipgloss.Width(right) + 2 // " " + right + " "
	}

	if right != "" && leftW+rightW+1 > budget {
		maxLeft := budget - rightW - 3
		if maxLeft >= 4 {
			left = ansi.Truncate(left, maxLeft, "…")
			leftW = lipgloss.Width(left) + 2
		} else {
			right, rightW = "", 0
		}
	}
	if left != "" && leftW > budget {
		maxL := budget - 2
		if maxL < 1 {
			maxL = 1
		}
		left = ansi.Truncate(left, maxL, "…")
		leftW = lipgloss.Width(left) + 2
	}

	fill := budget - leftW - rightW
	if fill < 0 {
		fill = 0
	}

	var b strings.Builder
	b.WriteString(bs.Render("╭─"))
	if left != "" {
		b.WriteString(" " + left + " ")
	}
	if fill > 0 {
		b.WriteString(bs.Render(strings.Repeat("─", fill)))
	}
	if right != "" {
		b.WriteString(" " + right + " ")
	}
	b.WriteString(bs.Render("─╮"))
	return b.String()
}

func renderFooterBar(statusMsg string, activeTab tabState, width int) string {
	var footer string
	if statusMsg != "" {
		footer = "  " + styleDanger.Render(statusMsg)
	} else {
		key := func(k, label string) string {
			return styleFooterKey.Render(k) + " " + styleFooter.Render(label)
		}
		if activeTab == tabInbox {
			footer = "  " + strings.Join([]string{
				key("tab", "dashboard"),
				key("j/k", "move"),
				key("o", "open+done"),
				key("d", "done"),
				key("m", "read"),
				key("r", "refresh"),
				key("q", "quit"),
			}, "  ")
		} else {
			footer = "  " + strings.Join([]string{
				key("tab", "inbox"),
				key("j/k", "move"),
				key("o", "open"),
				key("r", "refresh"),
				key("s", "settings"),
				key("a", "about"),
				key("q", "quit"),
			}, "  ")
		}
	}
	w := lipgloss.Width(footer)
	if w > width {
		footer = ansi.Truncate(footer, width, "")
		w = lipgloss.Width(footer)
	}
	if pad := width - w; pad > 0 {
		footer += strings.Repeat(" ", pad)
	}
	return footer
}
