package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"sshm/internal/model"
	"sshm/internal/store"
	"sshm/internal/transfer"
)

func keyMsg(k string) tea.KeyMsg {
	switch k {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
}

func TestTUIModuleNavigationAndImportWizard(t *testing.T) {
	home := t.TempDir()
	paths := store.PathsForHome(home, "")

	st := store.NewEmpty()
	_ = store.AddHost(st, model.Host{
		Alias:    "local-gpu",
		HostName: "10.8.0.10",
		User:     "bob",
		Group:    model.DefaultGroup,
		Type:     model.HostTypeLocal,
		Active:   true,
	})
	if err := store.Save(paths.StoreFile, st); err != nil {
		t.Fatal(err)
	}

	m, err := newModel(paths)
	if err != nil {
		t.Fatalf("newModel: %v", err)
	}

	// Verify all 5 modules render cleanly.
	for _, tab := range []string{"1", "2", "3", "4", "5", "1"} {
		updated, _ := m.Update(keyMsg(tab))
		m = updated.(*Model)
		if out := m.View(); out == "" {
			t.Fatalf("empty View on tab %s", tab)
		}
	}

	// Toggle active & type on local-gpu.
	updated, _ := m.Update(keyMsg(" "))
	m = updated.(*Model)
	if m.st.Hosts[0].Active {
		t.Fatalf("expected local-gpu inactive after Space")
	}
	updated, _ = m.Update(keyMsg("t"))
	m = updated.(*Model)
	if m.st.Hosts[0].Type != model.HostTypeSync {
		t.Fatalf("expected local-gpu type=sync after 't'")
	}

	// Export sync host, then run Import Wizard against a second home with conflicting IP.
	exportFile := filepath.Join(t.TempDir(), "bundle.json")
	if _, err := transfer.ExportToFile(m.st, exportFile); err != nil {
		t.Fatalf("ExportToFile: %v", err)
	}

	home2 := t.TempDir()
	paths2 := store.PathsForHome(home2, "")
	st2 := store.NewEmpty()
	_ = store.AddHost(st2, model.Host{
		Alias:    "existing-box",
		HostName: "10.8.0.10",
		User:     "old",
		Group:    model.DefaultGroup,
		Type:     model.HostTypeLocal,
		Active:   true,
	})
	_ = store.Save(paths2.StoreFile, st2)

	m2, err := newModel(paths2)
	if err != nil {
		t.Fatal(err)
	}
	if err := m2.startImportWizard(exportFile); err != nil {
		t.Fatalf("startImportWizard: %v", err)
	}
	if m2.modal != modalImportSelect {
		t.Fatalf("expected modalImportSelect, got %v", m2.modal)
	}
	if !strings.Contains(m2.View(), "Select Hosts") {
		t.Fatalf("expected step 1 select view")
	}

	// Step 1 -> Enter proceeds to duplicate-IP conflict review.
	updated, _ = m2.Update(keyMsg("enter"))
	m2 = updated.(*Model)
	if m2.modal != modalImportConflict {
		t.Fatalf("expected modalImportConflict, got %v", m2.modal)
	}
	if !strings.Contains(m2.View(), "Duplicate IP Conflict") {
		t.Fatalf("expected step 2 conflict view")
	}

	// Press 'o' to overwrite completely; result should be local + active with incoming alias.
	updated, _ = m2.Update(keyMsg("o"))
	m2 = updated.(*Model)
	if m2.modal != modalNone {
		t.Fatalf("expected wizard finished, got modal %v", m2.modal)
	}
	if len(m2.st.Hosts) != 1 || m2.st.Hosts[0].Alias != "local-gpu" || m2.st.Hosts[0].Type != model.HostTypeLocal || !m2.st.Hosts[0].Active {
		t.Fatalf("unexpected store after overwrite: %+v", m2.st.Hosts)
	}
}
