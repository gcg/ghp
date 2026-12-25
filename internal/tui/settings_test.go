package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/ghp/internal/store"
)

func TestSettingsModelCyclingAllOptions(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(tmpDir, tmpDir)
	model := NewSettingsModel(st, "gcg/ghp")

	// Initial is 5m (default config)
	if model.refreshInterval != "5m" {
		t.Fatalf("expected '5m', got %q", model.refreshInterval)
	}

	expectedOrder := []string{"10m", "15m", "30m", "off", "1m", "2m", "5m"}
	for _, expected := range expectedOrder {
		upd, _ := model.Update(tea.KeyMsg{Type: tea.KeySpace})
		model = upd.(SettingsModel)
		if model.refreshInterval != expected {
			t.Fatalf("expected %q after space, got %q", expected, model.refreshInterval)
		}
	}

	// Test left arrow from "5m" goes to "2m"
	upd, _ := model.Update(tea.KeyMsg{Type: tea.KeyLeft})
	model = upd.(SettingsModel)
	if model.refreshInterval != "2m" {
		t.Fatalf("expected '2m' after left arrow, got %q", model.refreshInterval)
	}
}

func TestSettingsModelTypingAndSavingViaEnter(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(tmpDir, tmpDir)
	repoKey := "gcg/ghp"

	model := NewSettingsModel(st, repoKey)
	// Navigate to active field 1 (issues repo)
	upd, _ := model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = upd.(SettingsModel)
	if model.activeField != 1 {
		t.Fatalf("expected activeField 1, got %d", model.activeField)
	}

	// Type chars into textinput
	for _, ch := range "owner/repo-issues" {
		upd, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		model = upd.(SettingsModel)
	}

	// Press Enter to save
	upd, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = upd.(SettingsModel)

	if !model.Saved() {
		t.Fatal("expected model to be saved after Enter")
	}

	if st.ResolveIssuesRepo(repoKey) != "owner/repo-issues" {
		t.Fatalf("expected resolved issues repo 'owner/repo-issues', got %q", st.ResolveIssuesRepo(repoKey))
	}
}

func TestSettingsModelEscCancelUnchanged(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(tmpDir, tmpDir)
	repoKey := "gcg/ghp"
	_ = st.SetIssuesRepo(repoKey, "original/repo")

	model := NewSettingsModel(st, repoKey)
	// Change interval and input value
	upd, _ := model.Update(tea.KeyMsg{Type: tea.KeySpace}) // -> 10m
	model = upd.(SettingsModel)

	upd, _ = model.Update(tea.KeyMsg{Type: tea.KeyTab}) // -> field 1
	model = upd.(SettingsModel)
	upd, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("changed")})
	model = upd.(SettingsModel)

	// Press Esc
	upd, _ = model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	model = upd.(SettingsModel)

	if !model.Cancelled() {
		t.Fatal("expected model cancelled=true")
	}

	// Verify config unchanged on disk
	cfg, _ := st.LoadConfig()
	if cfg.RefreshInterval == "10m" {
		t.Fatal("expected refresh interval not written on cancel")
	}
	if st.ResolveIssuesRepo(repoKey) != "original/repo" {
		t.Fatal("expected issues repo unchanged on cancel")
	}
}

func TestSettingsModelEmptyRepoKeyFallback(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(tmpDir, tmpDir)

	model := NewSettingsModel(st, "   ")
	if model.repoKey != "default" {
		t.Fatalf("expected empty/whitespace repoKey normalized to 'default', got %q", model.repoKey)
	}

	saved, cancelled, cmd := model.Save()
	if !saved || cancelled || cmd != nil {
		t.Fatal("expected save with empty repoKey to succeed cleanly")
	}
}

func TestSettingsViewWidthAndHelpText(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(tmpDir, tmpDir)
	m := NewSettingsModel(st, "gcg/ghp")

	// Wide terminal: boxW should expand up to 68 and show unclipped help text
	m.SetSize(80, 24)
	if m.boxWidth() != 68 {
		t.Fatalf("expected boxWidth 68 at width 80, got %d", m.boxWidth())
	}
	wideInputW := m.inputs[1].Width
	wideView := m.View()
	if !strings.Contains(wideView, "tab move · space cycle · enter save · esc cancel") {
		t.Fatalf("expected unclipped help text in wide Settings view, got:\n%s", wideView)
	}

	// Narrow terminal: input width should shrink and lines should not exceed terminal width
	m.SetSize(40, 20)
	if m.inputs[1].Width >= wideInputW {
		t.Fatalf("expected narrow input width (%d) < wide input width (%d)", m.inputs[1].Width, wideInputW)
	}
	narrowView := m.View()
	for i, line := range strings.Split(narrowView, "\n") {
		if w := lipgloss.Width(line); w > 40 {
			t.Errorf("narrow view line %d width %d exceeds 40: %q", i, w, line)
		}
	}
}

func TestSettingsModelMaxItems(t *testing.T) {
	st := store.New(t.TempDir(), t.TempDir())
	_ = st.SaveConfig(store.Config{MaxItems: 500})
	model := NewSettingsModel(st, "gcg/ghp")
	if model.maxItems != store.MaxItemsCap {
		t.Fatalf("expected out-of-range value capped at %d, got %d", store.MaxItemsCap, model.maxItems)
	}
	for _, k := range []tea.KeyType{tea.KeyShiftTab, tea.KeyLeft, tea.KeyEnter} {
		upd, _ := model.Update(tea.KeyMsg{Type: k})
		model = upd.(SettingsModel)
	}
	if cfg, _ := st.LoadConfig(); cfg.ItemLimit() != 30 {
		t.Fatalf("expected saved limit 30, got %d", cfg.ItemLimit())
	}
}
