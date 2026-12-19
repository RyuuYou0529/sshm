package store

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"sshm/internal/model"
)

func TestStoreSaveLoadAndMultiGroupOps(t *testing.T) {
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
		t.Fatalf("AddGroup gpu: %v", err)
	}
	if err := AddGroup(st, "lab"); err != nil {
		t.Fatalf("AddGroup lab: %v", err)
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
		Groups:   []string{"gpu"},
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
		Groups:    []string{"gpu", "lab"},
		Type:      model.HostTypeLocal,
		Active:    true,
	})
	if err != nil {
		t.Fatalf("AddHost gpu-01: %v", err)
	}

	// Host in multiple groups is counted in both.
	counts := GroupCounts(st)
	if counts["gpu"] != 2 || counts["lab"] != 1 || counts[model.DefaultGroup] != 0 {
		t.Fatalf("unexpected group counts: %+v", counts)
	}

	// Batch SetGroupMembers: add jump-01 to lab, remove gpu-01 from lab.
	added, removed, err := SetGroupMembers(st, "lab", map[string]bool{"jump-01": true})
	if err != nil || added != 1 || removed != 1 {
		t.Fatalf("SetGroupMembers: added=%d removed=%d err=%v", added, removed, err)
	}
	if !HostHasGroup(st.Hosts[0], "lab") || HostHasGroup(st.Hosts[1], "lab") {
		t.Fatalf("unexpected group membership after batch update: %+v / %+v", st.Hosts[0].Groups, st.Hosts[1].Groups)
	}

	// Batch SetTypeMembers: set only gpu-01 to sync (jump-01 becomes local).
	tAdded, tRemoved, err := SetTypeMembers(st, model.HostTypeSync, map[string]bool{"gpu-01": true})
	if err != nil || tAdded != 1 || tRemoved != 1 {
		t.Fatalf("SetTypeMembers: added=%d removed=%d err=%v", tAdded, tRemoved, err)
	}
	if st.Hosts[0].Type != model.HostTypeLocal || st.Hosts[1].Type != model.HostTypeSync {
		t.Fatalf("unexpected types after SetTypeMembers: %v / %v", st.Hosts[0].Type, st.Hosts[1].Type)
	}

	// Rename group updates hosts across all their groups.
	if err := RenameGroup(st, "gpu", "compute"); err != nil {
		t.Fatalf("RenameGroup: %v", err)
	}
	if !HostHasGroup(st.Hosts[0], "compute") || !HostHasGroup(st.Hosts[1], "compute") {
		t.Fatalf("expected hosts updated to compute, got %v / %v", st.Hosts[0].Groups, st.Hosts[1].Groups)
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

	// Delete group: bastion keeps "lab", gpu-01 falls back to "ungrouped".
	if err := DeleteGroup(st, "compute"); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}
	if !slices.Equal(st.Hosts[0].Groups, []string{"lab"}) {
		t.Fatalf("expected bastion to keep [lab], got %v", st.Hosts[0].Groups)
	}
	if !slices.Equal(st.Hosts[1].Groups, []string{model.DefaultGroup}) {
		t.Fatalf("expected gpu-01 to fall back to [ungrouped], got %v", st.Hosts[1].Groups)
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

func TestLegacySingleGroupMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "store.json")
	legacyJSON := `{
  "version": 1,
  "groups": ["ungrouped", "dev"],
  "hosts": [
    {"alias": "old-box", "hostname": "10.0.0.8", "group": "dev", "type": "local", "active": true}
  ]
}`
	if err := os.WriteFile(path, []byte(legacyJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	st, err := Load(path)
	if err != nil {
		t.Fatalf("Load legacy store: %v", err)
	}
	if !slices.Equal(st.Hosts[0].Groups, []string{"dev"}) {
		t.Fatalf("expected legacy group migrated to [dev], got %v", st.Hosts[0].Groups)
	}
}
