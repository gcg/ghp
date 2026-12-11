package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gcg/ghp/internal/store"
)

func TestSettingsModelCyclingAndSaving(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(tmpDir, tmpDir)
	repoKey := "gcg/ghp"

	// Initial config save
	cfg := store.DefaultConfig()
	cfg.RefreshInterval = "5m"
	_ = st.SaveConfig(cfg)
	_ = st.SetIssuesRepo(repoKey, "gcg/issues-repo")

	model := NewSettingsModel(st, repoKey)
	if model.refreshInterval != "5m" {
		t.Fatalf("expected refreshInterval '5m', got %q", model.refreshInterval)
	}
	if model.inputs[1].Value() != "gcg/issues-repo" {
		t.Fatalf("expected issues repo 'gcg/issues-repo', got %q", model.inputs[1].Value())
	}

	// Cycle refresh interval right (space or right arrow)
	updatedModel, _ := model.Update(tea.KeyMsg{Type: tea.KeySpace})
	sm := updatedModel.(SettingsModel)
	if sm.refreshInterval != "10m" {
		t.Fatalf("expected refreshInterval to cycle to '10m', got %q", sm.refreshInterval)
	}

	// Switch to field 1 (text input) via tab
	updatedModel, _ = sm.Update(tea.KeyMsg{Type: tea.KeyTab})
	sm = updatedModel.(SettingsModel)
	if sm.activeField != 1 {
		t.Fatalf("expected activeField 1, got %d", sm.activeField)
	}

	// Save via Enter
	saved, cancelled, cmd := sm.Save()
	if !saved || cancelled || cmd != nil {
		t.Fatalf("expected saved=true, cancelled=false, cmd=nil on save, got saved=%v, cancelled=%v, cmd=%v", saved, cancelled, cmd)
	}

	loadedCfg, _ := st.LoadConfig()
	if loadedCfg.RefreshInterval != "10m" {
		t.Fatalf("expected saved config refresh interval '10m', got %q", loadedCfg.RefreshInterval)
	}
	if st.ResolveIssuesRepo(repoKey) != "gcg/issues-repo" {
		t.Fatalf("expected issues repo preserved, got %q", st.ResolveIssuesRepo(repoKey))
	}
}

func TestSettingsModelCancel(t *testing.T) {
	tmpDir := t.TempDir()
	st := store.New(tmpDir, tmpDir)
	model := NewSettingsModel(st, "gcg/ghp")

	updatedModel, _ := model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	sm := updatedModel.(SettingsModel)
	if !sm.Cancelled() {
		t.Fatal("expected cancelled=true on Esc")
	}
}
