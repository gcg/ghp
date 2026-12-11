package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// blockFont matches the clean 3-line solid half-block font from the Neovim dashboard.
var blockFont = map[rune][3]string{
	'A': {"▄▀█", "█▀█", "▀ ▀"},
	'B': {"█▀▄", "█▀▄", "▀▀ "},
	'C': {"█▀▀", "█  ", "▀▀▀"},
	'D': {"█▀▄", "█ █", "▀▀ "},
	'E': {"█▀▀", "█▀▀", "▀▀▀"},
	'F': {"█▀▀", "█▀▀", "▀  "},
	'G': {"█▀▀", "█▄█", "▀▀▀"},
	'H': {"█ █", "█▀█", "▀ ▀"},
	'I': {"█", "█", "▀"},
	'J': {"  █", "  █", "▀▀ "},
	'K': {"█ █", "█▀▄", "▀ ▀"},
	'L': {"█  ", "█  ", "▀▀▀"},
	'M': {"█▄ ▄█", "█ ▀ █", "▀   ▀"},
	'N': {"█▄ █", "█ ▀█", "▀  ▀"},
	'O': {"█▀█", "█ █", "▀▀▀"},
	'P': {"█▀█", "█▀▀", "▀  "},
	'Q': {"█▀█", "█▄█", "  ▀"},
	'R': {"█▀█", "█▀▄", "▀ ▀"},
	'S': {"█▀▀", "▀▀█", "▀▀▀"},
	'T': {"▀█▀", " █ ", " ▀ "},
	'U': {"█ █", "█ █", "▀▀▀"},
	'V': {"█ █", "█ █", " ▀ "},
	'W': {"█   █", "█ █ █", " ▀ ▀ "},
	'X': {"█ █", " █ ", "▀ ▀"},
	'Y': {"█ █", " █ ", " ▀ "},
	'Z': {"▀▀█", " █ ", "▀▀▀"},
	'0': {"█▀█", "█ █", "▀▀▀"},
	'1': {"▄█ ", " █ ", "▀▀▀"},
	'2': {"▀▀█", "▄▀▀", "▀▀▀"},
	'3': {"▀▀█", " ▀█", "▀▀▀"},
	'4': {"█ █", "▀▀█", "  ▀"},
	'5': {"█▀▀", "▀▀█", "▀▀▀"},
	'6': {"█▀▀", "█▀█", "▀▀▀"},
	'7': {"▀▀█", "  █", "  ▀"},
	'8': {"█▀█", "█▀█", "▀▀▀"},
	'9': {"█▀█", "▀▀█", "▀▀▀"},
	'/': {" ▄▀", "▄▀ ", "▀  "},
	'-': {"   ", "▀▀▀", "   "},
	'_': {"   ", "   ", "▀▀▀"},
	'.': {" ", " ", "▀"},
	' ': {"  ", "  ", "  "},
}

func RenderBanner(label string, maxWidth int) []string {
	label = strings.ToUpper(strings.TrimSpace(label))
	if label == "" {
		return []string{""}
	}

	var r1, r2, r3 []string
	for _, ch := range label {
		glyph, ok := blockFont[ch]
		if !ok {
			glyph = blockFont[' ']
		}
		r1 = append(r1, glyph[0])
		r2 = append(r2, glyph[1])
		r3 = append(r3, glyph[2])
	}

	s1 := strings.Join(r1, " ")
	s2 := strings.Join(r2, " ")
	s3 := strings.Join(r3, " ")

	maxW := ansi.StringWidth(s1)
	if w2 := ansi.StringWidth(s2); w2 > maxW {
		maxW = w2
	}
	if w3 := ansi.StringWidth(s3); w3 > maxW {
		maxW = w3
	}

	if maxW > maxWidth || maxWidth < 10 {
		if maxWidth < 5 {
			return []string{ansi.Truncate(label, maxWidth, "")}
		}
		boxText := "  " + label + "  "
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
