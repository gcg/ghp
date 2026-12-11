package tui

import (
	"errors"

	"github.com/charmbracelet/lipgloss"
)

var (
	styleAccent        = lipgloss.NewStyle().Foreground(lipgloss.Color("4")).Bold(true)
	styleCyan          = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	styleSuccess       = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleWarn          = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleDanger        = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	stylePurple        = lipgloss.NewStyle().Foreground(lipgloss.Color("5"))
	styleMuted         = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleSection       = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Bold(true)
	styleSectionPR     = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	styleSectionReview = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Bold(true)
	styleSectionIssue  = lipgloss.NewStyle().Foreground(lipgloss.Color("5")).Bold(true)
	styleDivider       = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleBorder        = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleBorderFocused = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
	styleRow           = lipgloss.NewStyle()
	styleRowSelected   = lipgloss.NewStyle().Bold(true)
	styleRowMuted      = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Faint(true)
	styleFooter        = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleFooterKey     = lipgloss.NewStyle().Bold(true)
)

var errInvalidColor = errors.New("invalid color")

func labelHexStyle(hex string, darkBg bool) lipgloss.Style {
	hex = cleanHex(hex)
	r, g, b, err := parseHexRGB(hex)
	if err != nil {
		return styleMuted
	}

	if darkBg {
		sum := r + g + b
		if sum < 150 {
			r = addInt(r, 90)
			g = addInt(g, 90)
			b = addInt(b, 90)
		}
	} else {
		sum := r + g + b
		if sum > 560 {
			r = subInt(r, 90)
			g = subInt(g, 90)
			b = subInt(b, 90)
		}
	}

	colHex := hexRGBToString(r, g, b)
	return lipgloss.NewStyle().Foreground(lipgloss.Color(colHex))
}

func addInt(v, delta int) int {
	v += delta
	if v > 255 {
		return 255
	}
	return v
}

func subInt(v, delta int) int {
	v -= delta
	if v < 0 {
		return 0
	}
	return v
}

var repoColorPalette = []string{"2", "3", "4", "5", "6", "12", "13", "14"}

func repoColorStyle(repoName string) lipgloss.Style {
	h := fnv32(repoName)
	idx := int(h) % len(repoColorPalette)
	return lipgloss.NewStyle().Foreground(lipgloss.Color(repoColorPalette[idx]))
}

func cleanHex(hex string) string {
	if len(hex) > 0 && hex[0] == '#' {
		hex = hex[1:]
	}
	return hex
}

func parseHexRGB(hex string) (int, int, int, error) {
	if len(hex) != 6 {
		return 0, 0, 0, errInvalidColor
	}
	var r, g, b int
	err := sscanfHex(hex, &r, &g, &b)
	if err != nil {
		return 0, 0, 0, err
	}
	return r, g, b, nil
}

func sscanfHex(s string, r, g, b *int) error {
	var n1, n2, n3 byte
	var err error
	n1, err = parseHexPair(s[0:2])
	if err != nil {
		return err
	}
	n2, err = parseHexPair(s[2:4])
	if err != nil {
		return err
	}
	n3, err = parseHexPair(s[4:6])
	if err != nil {
		return err
	}
	*r = int(n1)
	*g = int(n2)
	*b = int(n3)
	return nil
}

func parseHexPair(s string) (byte, error) {
	var b byte
	for i := 0; i < 2; i++ {
		b *= 16
		c := s[i]
		if c >= '0' && c <= '9' {
			b += c - '0'
		} else if c >= 'a' && c <= 'f' {
			b += c - 'a' + 10
		} else if c >= 'A' && c <= 'F' {
			b += c - 'A' + 10
		} else {
			return 0, errInvalidColor
		}
	}
	return b, nil
}

func hexRGBToString(r, g, b int) string {
	chars := "0123456789abcdef"
	return string([]byte{
		'#',
		chars[r>>4], chars[r&0xf],
		chars[g>>4], chars[g&0xf],
		chars[b>>4], chars[b&0xf],
	})
}

func fnv32(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}
