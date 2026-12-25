package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/ghp/internal/store"
)

const (
	fieldRefresh = iota
	fieldIssuesRepo
	fieldMaxItems
	fieldCount
)

type SettingsModel struct {
	store           *store.Store
	repoKey         string
	refreshInterval string
	maxItems        int
	inputs          []textinput.Model
	activeField     int
	saved           bool
	cancelled       bool
	errMsg          string
	width           int
	height          int
}

func NewSettingsModel(st *store.Store, repoKey string) SettingsModel {
	repoKey = strings.TrimSpace(repoKey)
	if repoKey == "" {
		repoKey = "default"
	}

	cfg := store.DefaultConfig()
	if st != nil {
		if c, err := st.LoadConfig(); err == nil {
			cfg = c
		}
	}
	if cfg.RefreshInterval == "" {
		cfg.RefreshInterval = "5m"
	}

	ti := textinput.New()
	ti.Placeholder = "(current repo, e.g. org/repo)"
	ti.CharLimit = 128
	ti.Width = 36
	ti.PlaceholderStyle = styleMuted
	ti.TextStyle = lipgloss.NewStyle()

	if st != nil {
		ti.SetValue(st.ResolveIssuesRepo(repoKey))
	}
	ti.Blur()

	return SettingsModel{
		store:           st,
		repoKey:         repoKey,
		refreshInterval: cfg.RefreshInterval,
		maxItems:        cfg.ItemLimit(),
		inputs:          []textinput.Model{textinput.New(), ti},
		activeField:     0,
		width:           80,
		height:          24,
	}
}

func (m *SettingsModel) SetSize(w, h int) {
	if w > 0 {
		m.width = w
	}
	if h > 0 {
		m.height = h
	}
	if len(m.inputs) > 1 {
		m.inputs[1].Width = m.inputWidth(m.boxWidth())
	}
}

func (m SettingsModel) boxWidth() int {
	boxW := m.width - 4
	if boxW < 32 {
		boxW = 32
	}
	if boxW > 68 {
		boxW = 68
	}
	return boxW
}

func (m SettingsModel) inputWidth(boxW int) int {
	w := boxW - 26
	if w < 6 {
		w = 6
	}
	return w
}

func (m SettingsModel) Init() tea.Cmd {
	return nil
}

func (m SettingsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.Type == tea.KeyEsc {
			m.cancelled = true
			return m, nil
		}
		if msg.Type == tea.KeyEnter {
			return m.SaveAndReturn()
		}

		s := msg.String()
		switch s {
		case "esc":
			m.cancelled = true
			return m, nil
		case "ctrl+s", "enter":
			return m.SaveAndReturn()
		case "space", " ", "right":
			if m.cycleActive(1) {
				return m, nil
			}
		case "left":
			if m.cycleActive(-1) {
				return m, nil
			}
		case "tab", "shift+tab", "down", "j", "up", "k":
			if m.activeField == fieldIssuesRepo && (s == "j" || s == "k") {
				var cmd tea.Cmd
				m.inputs[1], cmd = m.inputs[1].Update(msg)
				return m, cmd
			}

			if s == "tab" || s == "down" || s == "j" {
				m.activeField = (m.activeField + 1) % fieldCount
			} else {
				m.activeField = (m.activeField + fieldCount - 1) % fieldCount
			}

			if m.activeField == fieldIssuesRepo {
				m.inputs[1].Focus()
			} else {
				m.inputs[1].Blur()
			}
			return m, nil
		}
	}

	if m.activeField == fieldIssuesRepo {
		var cmd tea.Cmd
		m.inputs[1], cmd = m.inputs[1].Update(msg)
		return m, cmd
	}

	return m, nil
}

// cycleActive steps the active field's option; it reports false for text fields.
func (m *SettingsModel) cycleActive(delta int) bool {
	switch m.activeField {
	case fieldRefresh:
		m.refreshInterval = cycleOption(store.RefreshOptions, m.refreshInterval, delta)
	case fieldMaxItems:
		m.maxItems = cycleOption(store.MaxItemsOptions, m.maxItems, delta)
	default:
		return false
	}
	return true
}

func cycleOption[T comparable](opts []T, current T, delta int) T {
	idx := max(0, slices.Index(opts, current))
	return opts[(idx+delta+len(opts))%len(opts)]
}

func (m SettingsModel) SaveAndReturn() (SettingsModel, tea.Cmd) {
	saved, _, cmd := m.Save()
	if saved {
		m.saved = true
	}
	return m, cmd
}

func (m *SettingsModel) Save() (bool, bool, tea.Cmd) {
	if m.store == nil {
		return true, false, nil
	}
	cfg, err := m.store.LoadConfig()
	if err != nil {
		cfg = store.DefaultConfig()
	}
	cfg.RefreshInterval = m.refreshInterval
	cfg.MaxItems = m.maxItems
	if cfg.Repos == nil {
		cfg.Repos = make(map[string]store.RepoConfig)
	}

	trimmedRepo := strings.TrimSpace(m.inputs[1].Value())
	rKey := m.repoKey
	if rKey == "" {
		rKey = "default"
	}
	if trimmedRepo == "" {
		delete(cfg.Repos, rKey)
	} else {
		rc := cfg.Repos[rKey]
		rc.IssuesRepo = trimmedRepo
		cfg.Repos[rKey] = rc
	}

	if err := m.store.SaveConfig(cfg); err != nil {
		m.errMsg = err.Error()
		return false, false, nil
	}
	return true, false, nil
}

func (m SettingsModel) Cancelled() bool {
	return m.cancelled
}

func (m SettingsModel) Saved() bool {
	return m.saved
}

func (m SettingsModel) View() string {
	boxW := m.boxWidth()
	boxH := 10

	lblStyle := lipgloss.NewStyle().Width(18)
	activeLblStyle := lipgloss.NewStyle().Width(18).Foreground(lipgloss.Color("4")).Bold(true)

	optionLine := func(field int, label, value string) string {
		if m.activeField == field {
			return activeLblStyle.Render(label) + " " + styleAccent.Render("[ < "+value+" > ]")
		}
		return lblStyle.Render(label) + "  < " + value + " >"
	}
	refreshLine := optionLine(fieldRefresh, "Refresh interval:", m.refreshInterval)
	maxItemsLine := optionLine(fieldMaxItems, "Max items:", fmt.Sprintf("%d per section", m.maxItems))

	ti := m.inputs[1]
	ti.Width = m.inputWidth(boxW)
	issuesView := ti.View()
	issuesLine := ""
	if m.activeField == fieldIssuesRepo {
		issuesLine = activeLblStyle.Render("Issues repo:") + " " + issuesView
	} else {
		issuesLine = lblStyle.Render("Issues repo:") + "  " + issuesView
	}

	errMsgLine := ""
	if m.errMsg != "" {
		errMsgLine = "\n" + styleDanger.Render("Error: "+m.errMsg)
	}

	body := "\n" + refreshLine + "\n" + issuesLine + "\n" + maxItemsLine + errMsgLine + "\n\n" + styleMuted.Render("tab move · space cycle · enter save · esc cancel")

	pane := renderTitledPane(styleAccent.Render("Settings"), styleMuted.Render("enter save · esc cancel"), body, boxW, boxH, true)
	w := m.width
	if w < 1 {
		w = 1
	}
	h := m.height
	if h < 1 {
		h = 1
	}
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, pane)
}
