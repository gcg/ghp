package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

var blockFont = map[rune][3]string{
	'A': {" ▄▀▄ ", "█▀█▀█", "▀   ▀"},
	'B': {"█▀▀▄ ", "█▀▀▄ ", "▀▀▀  "},
	'C': {"▄_▀▀ ", "█    ", "▀▀▀  "},
	'D': {"█▀▀▄ ", "█  █ ", "▀▀▀  "},
	'E': {"█▀▀▀ ", "█▀▀  ", "▀▀▀▀ "},
	'F': {"█▀▀▀ ", "█▀▀  ", "▀    "},
	'G': {"▄_▀▀ ", "█ ▀█ ", "▀▀▀▀ "},
	'H': {"█  █ ", "█▀▀█ ", "▀  ▀ "},
	'I': {"▀█▀", " █ ", "▀▀▀"},
	'J': {"  ██ ", "  ██ ", "▀▀▀  "},
	'K': {"█ ▄▀ ", "█▀▄  ", "▀ ▀  "},
	'L': {"█    ", "█    ", "▀▀▀▀ "},
	'M': {"█ █ █", "█ █ █", "▀ ▀ ▀"},
	'N': {"█▄ █ ", "█ ▀█ ", "▀  ▀ "},
	'O': {"▄_▀▄ ", "█  █ ", "▀▀▀▀ "},
	'P': {"█▀▀▄ ", "█▀▀▀ ", "▀    "},
	'Q': {"▄_▀▄ ", "█ █▄ ", "▀▀▀ ▀"},
	'R': {"█▀▀▄ ", "█▀▀▄ ", "▀  ▀ "},
	'S': {"▄_▀▀ ", " ▀▀▄ ", "▀▀▀  "},
	'T': {"▀█▀", " █ ", " ▀ "},
	'U': {"█  █ ", "█  █ ", "▀▀▀▀ "},
	'V': {"█  █ ", "█  █ ", " ▀▀  "},
	'W': {"█ █ █", "█ █ █", "▀ ▀ ▀"},
	'X': {"█ █ ", " ▀  ", "█ █ "},
	'Y': {"█  █ ", " ▀█  ", " ▀   "},
	'Z': {"▀▀▀█ ", "  █  ", "▀▀▀▀ "},
	'0': {"▄_▀▄ ", "█ █ █", "▀▀▀▀ "},
	'1': {" ▄█  ", "  █  ", " ▀▀▀ "},
	'2': {"▀▀▀▄ ", "▄▀▀  ", "▀▀▀▀ "},
	'3': {"▀▀▀▄ ", " ▀▀▄ ", "▀▀▀  "},
	'4': {"█  █ ", "▀▀▀█ ", "   ▀ "},
	'5': {"█▀▀▀ ", "▀▀▀▄ ", "▀▀▀  "},
	'6': {"▄_▀▀ ", "█▀▀▄ ", "▀▀▀  "},
	'7': {"▀▀▀█ ", "  █  ", " ▀   "},
	'8': {"▄_▀▄ ", "█▀▀█ ", "▀▀▀▀ "},
	'9': {"▄_▀▄ ", " ▀▀▀█", "▀▀▀  "},
	'/': {"  ▄  ", " ▄   ", "▀    "},
	'-': {"     ", "▀▀▀  ", "     "},
	'_': {"     ", "     ", "▀▀▀▀ "},
	'.': {"     ", "     ", " ▄   "},
	' ': {"   ", "   ", "   "},
}

func RenderBanner(label string, maxWidth int) []string {
	label = strings.ToUpper(label)
	if label == "" {
		return []string{""}
	}

	var l1, l2, l3 strings.Builder
	for _, ch := range label {
		glyph, ok := blockFont[ch]
		if !ok {
			glyph = blockFont[' ']
		}
		l1.WriteString(glyph[0] + " ")
		l2.WriteString(glyph[1] + " ")
		l3.WriteString(glyph[2] + " ")
	}

	s1 := strings.TrimRight(l1.String(), " ")
	s2 := strings.TrimRight(l2.String(), " ")
	s3 := strings.TrimRight(l3.String(), " ")

	maxW := ansi.StringWidth(s1)
	if maxW > maxWOf(s2) {
		maxW = maxWOf(s2)
	}
	if maxW > maxWOf(s3) {
		maxW = maxWOf(s3)
	}

	if maxW > maxWidth || maxWidth < 10 {
		// Fallback to compact rounded box or single line
		if maxWidth < 5 {
			return []string{ansi.Truncate(label, maxWidth, "")}
		}
		boxText := " " + label + " "
		if ansi.StringWidth(boxText)+2 > maxWidth {
			boxText = " " + ansi.Truncate(label, maxWidth-4, "…") + " "
		}
		w := ansi.StringWidth(boxText)
		top := "╭" + strings.Repeat("─", w) + "╮"
		mid := "│" + boxText + "│"
		bot := "╰" + strings.Repeat("─", w) + "╯"
		return []string{top, mid, bot}
	}

	return []string{s1, s2, s3}
}

func maxWOf(s string) int {
	return ansi.StringWidth(s)
}
