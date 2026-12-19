package tui

import (
	"path/filepath"
	"slices"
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
		Groups:   []string{model.DefaultGroup},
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
		Groups:   []string{model.DefaultGroup},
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

func TestTUIBatchGroupAndTypeMembership(t *testing.T) {
	home := t.TempDir()
	paths := store.PathsForHome(home, "")

	st := store.NewEmpty()
	_ = store.AddGroup(st, "gpu")
	_ = store.AddGroup(st, "lab")
	_ = store.AddHost(st, model.Host{
		Alias:    "h1",
		HostName: "10.0.0.1",
		Groups:   []string{model.DefaultGroup},
		Type:     model.HostTypeLocal,
		Active:   true,
	})
	_ = store.AddHost(st, model.Host{
		Alias:    "h2",
		HostName: "10.0.0.2",
		Groups:   []string{model.DefaultGroup},
		Type:     model.HostTypeLocal,
		Active:   true,
	})
	_ = store.Save(paths.StoreFile, st)

	m, err := newModel(paths)
	if err != nil {
		t.Fatal(err)
	}

	// Go to [2] Groups, move down to "gpu" (index 1), press Enter to open member checklist.
	updated, _ := m.Update(keyMsg("2"))
	m = updated.(*Model)
	updated, _ = m.Update(keyMsg("j"))
	m = updated.(*Model)
	updated, _ = m.Update(keyMsg("enter"))
	m = updated.(*Model)
	if m.modal != modalMemberChecklist || m.memberKind != memberTargetGroup || m.memberGroupName != "gpu" {
		t.Fatalf("expected group member checklist for gpu, got modal=%v kind=%v name=%q", m.modal, m.memberKind, m.memberGroupName)
	}

	// Press 'a' to select all hosts into "gpu", then Enter to save.
	updated, _ = m.Update(keyMsg("a"))
	m = updated.(*Model)
	updated, _ = m.Update(keyMsg("enter"))
	m = updated.(*Model)
	if !store.HostHasGroup(m.st.Hosts[0], "gpu") || !store.HostHasGroup(m.st.Hosts[1], "gpu") {
		t.Fatalf("expected both hosts in gpu, got %v / %v", m.st.Hosts[0].Groups, m.st.Hosts[1].Groups)
	}

	// Move down to "lab" (index 2), add h1 so h1 belongs to both ["gpu", "lab"].
	updated, _ = m.Update(keyMsg("j"))
	m = updated.(*Model)
	updated, _ = m.Update(keyMsg("enter"))
	m = updated.(*Model)
	updated, _ = m.Update(keyMsg(" ")) // toggle h1
	m = updated.(*Model)
	updated, _ = m.Update(keyMsg("enter"))
	m = updated.(*Model)
	if !slices.Equal(m.st.Hosts[0].Groups, []string{"gpu", "lab"}) {
		t.Fatalf("expected h1 in [gpu lab], got %v", m.st.Hosts[0].Groups)
	}

	// Move down to "sync" under TYPES (index 3), press Enter, toggle all ('a'), save.
	updated, _ = m.Update(keyMsg("j"))
	m = updated.(*Model)
	updated, _ = m.Update(keyMsg("enter"))
	m = updated.(*Model)
	if m.modal != modalMemberChecklist || m.memberKind != memberTargetType || m.memberHostType != model.HostTypeSync {
		t.Fatalf("expected type member checklist for sync, got modal=%v kind=%v type=%q", m.modal, m.memberKind, m.memberHostType)
	}
	updated, _ = m.Update(keyMsg("a"))
	m = updated.(*Model)
	updated, _ = m.Update(keyMsg("enter"))
	m = updated.(*Model)
	if m.st.Hosts[0].Type != model.HostTypeSync || m.st.Hosts[1].Type != model.HostTypeSync {
		t.Fatalf("expected both hosts set to sync, got %v / %v", m.st.Hosts[0].Type, m.st.Hosts[1].Type)
	}
}

func TestTUIPatternHostPromptOnEnter(t *testing.T) {
	home := t.TempDir()
	paths := store.PathsForHome(home, "")

	st := store.NewEmpty()
	_ = store.AddHost(st, model.Host{
		Alias:        "c00*",
		HostName:     "%h",
		User:         "liuyang",
		IdentityFile: "~/.ssh/amax",
		Groups:       []string{model.DefaultGroup},
		Type:         model.HostTypeLocal,
		Active:       true,
	})
	_ = store.Save(paths.StoreFile, st)

	m, err := newModel(paths)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(m.View(), "[pattern]") {
		t.Fatalf("expected [pattern] badge in Hosts view")
	}

	updated, _ := m.Update(keyMsg("enter"))
	m = updated.(*Model)
	if m.modal != modalPatternSSH {
		t.Fatalf("expected modalPatternSSH on Enter, got %v", m.modal)
	}
	if m.promptInput.Value() != "c00" {
		t.Fatalf("expected prefilled prefix \"c00\", got %q", m.promptInput.Value())
	}
}
