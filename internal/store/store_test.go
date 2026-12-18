package store

import (
	"path/filepath"
	"testing"

	"sshm/internal/model"
)

func TestStoreSaveLoadAndGroupOps(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "store.json")

	st, err := Load(path)
	if err != nil {
		t.Fatalf("Load missing file: %v", err)
	}
	if len(st.Groups) != 1 || st.Groups[0] != model.DefaultGroup {
		t.Fatalf("expected default group only, got %v", st.Groups)
	}

	if err := AddGroup(st, "gpu"); err != nil {
		t.Fatalf("AddGroup: %v", err)
	}
	if err := AddGroup(st, "gpu"); err == nil {
		t.Fatalf("expected duplicate group error")
	}
	if err := RenameGroup(st, model.DefaultGroup, "other"); err == nil {
		t.Fatalf("expected error renaming ungrouped")
	}
	if err := DeleteGroup(st, model.DefaultGroup); err == nil {
		t.Fatalf("expected error deleting ungrouped")
	}

	err = AddHost(st, model.Host{
		Alias:    "jump-01",
		HostName: "10.8.0.1",
		User:     "ops",
		Group:    "gpu",
		Type:     model.HostTypeSync,
		Active:   true,
	})
	if err != nil {
		t.Fatalf("AddHost jump-01: %v", err)
	}
	err = AddHost(st, model.Host{
		Alias:     "gpu-01",
		HostName:  "10.8.0.10",
		User:      "dev",
		ProxyJump: "jump-01",
		Group:     "gpu",
		Type:      model.HostTypeLocal,
		Active:    true,
	})
	if err != nil {
		t.Fatalf("AddHost gpu-01: %v", err)
	}

	// Rename group updates hosts.
	if err := RenameGroup(st, "gpu", "compute"); err != nil {
		t.Fatalf("RenameGroup: %v", err)
	}
	if st.Hosts[0].Group != "compute" || st.Hosts[1].Group != "compute" {
		t.Fatalf("expected hosts moved to compute, got %q / %q", st.Hosts[0].Group, st.Hosts[1].Group)
	}

	// Rename jump host alias updates ProxyJump references.
	updatedJump := st.Hosts[0]
	updatedJump.Alias = "bastion"
	if err := UpdateHost(st, "jump-01", updatedJump); err != nil {
		t.Fatalf("UpdateHost rename: %v", err)
	}
	if st.Hosts[1].ProxyJump != "bastion" {
		t.Fatalf("expected ProxyJump updated to bastion, got %q", st.Hosts[1].ProxyJump)
	}

	// Inactive jump host triggers JumpWarning.
	if _, err := ToggleActive(st, "bastion"); err != nil {
		t.Fatalf("ToggleActive: %v", err)
	}
	if warn := JumpWarning(st, st.Hosts[1]); warn == "" {
		t.Fatalf("expected inactive jump host warning")
	}

	// Delete group moves hosts back to ungrouped.
	if err := DeleteGroup(st, "compute"); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}
	if st.Hosts[0].Group != model.DefaultGroup || st.Hosts[1].Group != model.DefaultGroup {
		t.Fatalf("expected hosts moved back to ungrouped")
	}

	if err := Save(path, st); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if len(reloaded.Hosts) != 2 || reloaded.Hosts[1].ProxyJump != "bastion" {
		t.Fatalf("unexpected reloaded store: %+v", reloaded)
	}
}
