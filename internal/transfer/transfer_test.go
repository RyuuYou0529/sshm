package transfer

import (
	"path/filepath"
	"slices"
	"testing"

	"sshm/internal/model"
	"sshm/internal/store"
)

func TestExportAndImportConflictFlow(t *testing.T) {
	// Source machine store: 2 sync hosts (one with multiple groups) + 1 local host.
	src := store.NewEmpty()
	_ = store.AddGroup(src, "gpu")
	_ = store.AddGroup(src, "lab")
	_ = store.AddHost(src, model.Host{
		Alias:        "gpu-01",
		HostName:     "10.8.0.10",
		User:         "alice",
		IdentityFile: "~/.ssh/id_src",
		Groups:       []string{"gpu", "lab"},
		Type:         model.HostTypeSync,
		Active:       true,
	})
	_ = store.AddHost(src, model.Host{
		Alias:    "gpu-02",
		HostName: "10.8.0.11",
		User:     "alice",
		Groups:   []string{"gpu"},
		Type:     model.HostTypeSync,
		Active:   false,
	})
	_ = store.AddHost(src, model.Host{
		Alias:    "local-only",
		HostName: "10.8.0.99",
		User:     "local",
		Groups:   []string{"ungrouped"},
		Type:     model.HostTypeLocal,
		Active:   true,
	})

	exportPath := filepath.Join(t.TempDir(), "sync.json")
	bundle, err := ExportToFile(src, exportPath)
	if err != nil {
		t.Fatalf("ExportToFile: %v", err)
	}
	if len(bundle.Hosts) != 2 {
		t.Fatalf("expected 2 sync hosts exported, got %d", len(bundle.Hosts))
	}

	loaded, err := LoadExportFile(exportPath)
	if err != nil {
		t.Fatalf("LoadExportFile: %v", err)
	}

	// Target machine already has IP 10.8.0.10 under a different alias.
	dst := store.NewEmpty()
	_ = store.AddHost(dst, model.Host{
		Alias:        "old-gpu",
		HostName:     "10.8.0.10",
		User:         "bob",
		IdentityFile: "~/.ssh/id_dst",
		Groups:       []string{"ungrouped"},
		Type:         model.HostTypeLocal,
		Active:       true,
	})

	nonConflicts, conflicts := SplitByIPConflict(dst, loaded.Hosts)
	if len(nonConflicts) != 1 || nonConflicts[0].Alias != "gpu-02" {
		t.Fatalf("expected gpu-02 non-conflict, got %+v", nonConflicts)
	}
	if len(conflicts) != 1 || conflicts[0].Existing.Alias != "old-gpu" {
		t.Fatalf("expected 10.8.0.10 IP conflict, got %+v", conflicts)
	}

	// Import non-conflict: becomes local + active, auto-creates "gpu" group.
	if err := ApplyNonConflict(dst, nonConflicts[0], ""); err != nil {
		t.Fatalf("ApplyNonConflict: %v", err)
	}
	idx := store.FindHostIndexByAlias(dst, "gpu-02")
	if idx < 0 || dst.Hosts[idx].Type != model.HostTypeLocal || !dst.Hosts[idx].Active || !slices.Equal(dst.Hosts[idx].Groups, []string{"gpu"}) {
		t.Fatalf("unexpected imported non-conflict host: %+v", dst.Hosts[idx])
	}

	// Test KeepBoth first on a copy, then Overwrite on dst.
	dstKeep := *dst
	dstKeep.Hosts = append([]model.Host(nil), dst.Hosts...)
	dstKeep.Groups = append([]string(nil), dst.Groups...)
	if _, err := ApplyConflictDecision(&dstKeep, ImportDecision{
		Conflict:   conflicts[0],
		Resolution: model.ConflictKeepBoth,
		NewAlias:   "gpu-01-imported",
	}); err != nil {
		t.Fatalf("KeepBoth: %v", err)
	}
	if store.FindHostIndexByAlias(&dstKeep, "old-gpu") < 0 || store.FindHostIndexByAlias(&dstKeep, "gpu-01-imported") < 0 {
		t.Fatalf("expected both hosts present after KeepBoth: %+v", dstKeep.Hosts)
	}

	// Overwrite completely replaces local entry with imported multi-group fields, type=local, active=true.
	if _, err := ApplyConflictDecision(dst, ImportDecision{
		Conflict:   conflicts[0],
		Resolution: model.ConflictOverwrite,
	}); err != nil {
		t.Fatalf("Overwrite: %v", err)
	}
	overIdx := store.FindHostIndexByIP(dst, "10.8.0.10")
	if overIdx < 0 {
		t.Fatalf("overwritten host not found")
	}
	h := dst.Hosts[overIdx]
	if h.Alias != "gpu-01" || h.User != "alice" || h.IdentityFile != "~/.ssh/id_src" ||
		!slices.Equal(h.Groups, []string{"gpu", "lab"}) || h.Type != model.HostTypeLocal || !h.Active {
		t.Fatalf("expected full overwrite with multi-group + local + active, got %+v", h)
	}
}
