package sshconfig

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"sshm/internal/model"
	"sshm/internal/store"
)

func TestInitRenderAndRollback(t *testing.T) {
	home := t.TempDir()
	paths := store.PathsForHome(home, "")

	originalConfig := `# Existing user SSH config
Host dev-a
    HostName 10.10.0.2
    User alice
    Port 2222
    IdentityFile ~/.ssh/id_dev_a
    ForwardAgent yes

Host dev-b
    HostName=10.10.0.3
    User=bob
    ProxyJump dev-a

Host *
    ServerAliveInterval 60
`
	if err := os.MkdirAll(paths.SSHDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.SSHConfigFile, []byte(originalConfig), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Init backs up ~/.ssh/config and imports hosts as (local, [ungrouped], active).
	res, err := Init(paths)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if res.ImportedHosts != 2 || res.BackupPath == "" {
		t.Fatalf("unexpected InitResult: %+v", res)
	}

	st, err := store.Load(paths.StoreFile)
	if err != nil {
		t.Fatalf("Load store: %v", err)
	}
	if len(st.Hosts) != 2 {
		t.Fatalf("expected 2 hosts, got %d", len(st.Hosts))
	}
	if !slices.Equal(st.Hosts[0].Groups, []string{model.DefaultGroup}) || st.Hosts[0].Type != model.HostTypeLocal || !st.Hosts[0].Active {
		t.Fatalf("unexpected host defaults: %+v", st.Hosts[0])
	}
	if st.Hosts[0].Port != 2222 || st.Hosts[0].ExtraOptions["ForwardAgent"] != "yes" {
		t.Fatalf("expected port/extra options preserved: %+v", st.Hosts[0])
	}
	if st.Hosts[1].ProxyJump != "dev-a" {
		t.Fatalf("expected ProxyJump preserved: %+v", st.Hosts[1])
	}
	if st.GlobalOptions["ServerAliveInterval"] != "60" {
		t.Fatalf("expected global option preserved: %+v", st.GlobalOptions)
	}

	// ~/.ssh/config now only contains Include.
	cfgBytes, err := os.ReadFile(paths.SSHConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfgBytes), "Include ~/.ssh/config.d/sshm.conf") {
		t.Fatalf("expected Include line in ~/.ssh/config, got:\n%s", string(cfgBytes))
	}
	if strings.Contains(string(cfgBytes), "Host dev-a") {
		t.Fatalf("expected ~/.ssh/config to be clean Include-only, got:\n%s", string(cfgBytes))
	}

	// 2. Assign dev-a to multiple groups ("lab", "gpu") and disable dev-b.
	// Managed config must emit active dev-a ONCE with a `# groups: lab, gpu` comment.
	_ = store.AddGroup(st, "lab")
	_ = store.AddGroup(st, "gpu")
	_ = store.SetHostGroups(st, "dev-a", []string{"lab", "gpu"})
	_, _ = store.ToggleActive(st, "dev-b")
	if err := WriteManaged(paths, st); err != nil {
		t.Fatalf("WriteManaged: %v", err)
	}
	managedBytes, err := os.ReadFile(paths.ManagedConfig)
	if err != nil {
		t.Fatal(err)
	}
	managedText := string(managedBytes)
	if strings.Count(managedText, "Host dev-a") != 1 {
		t.Fatalf("expected dev-a emitted exactly once, got:\n%s", managedText)
	}
	if !strings.Contains(managedText, "# groups: lab, gpu") {
		t.Fatalf("expected multi-group annotation in managed config:\n%s", managedText)
	}
	if strings.Contains(managedText, "Host dev-b") {
		t.Fatalf("managed config should omit inactive dev-b:\n%s", managedText)
	}

	// 3. Rollback option 2: flatten into ~/.ssh/config ordered by group.
	if err := RollbackFlatten(paths, st); err != nil {
		t.Fatalf("RollbackFlatten: %v", err)
	}
	flatBytes, err := os.ReadFile(paths.SSHConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	flatText := string(flatBytes)
	if !strings.Contains(flatText, "# === Group: ungrouped ===") || !strings.Contains(flatText, "# === Group: lab ===") {
		t.Fatalf("expected grouped headers in flattened config:\n%s", flatText)
	}
	if !strings.Contains(flatText, "# Host dev-b") {
		t.Fatalf("expected inactive host preserved as comment in flattened config:\n%s", flatText)
	}
	if _, err := os.Stat(paths.ManagedConfig); !os.IsNotExist(err) {
		t.Fatalf("expected sshm.conf removed after flatten rollback")
	}

	// 4. Rollback option 1: restore from backup.
	restored, err := RollbackFromBackup(paths, filepath.Base(res.BackupPath))
	if err != nil {
		t.Fatalf("RollbackFromBackup: %v", err)
	}
	if restored != res.BackupPath {
		t.Fatalf("expected backup %s, got %s", res.BackupPath, restored)
	}
	restoredBytes, err := os.ReadFile(paths.SSHConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(restoredBytes) != originalConfig {
		t.Fatalf("restored config mismatch:\n%s", string(restoredBytes))
	}
}

func TestWildcardHostPatternParseAndRenderOrder(t *testing.T) {
	home := t.TempDir()
	paths := store.PathsForHome(home, "")

	cfg := `Host c00*
  HostName %h
  Port 22
  User liuyang
  IdentityFile ~/.ssh/amax

Host c005
  HostName 10.100.8.92
  User ryuuyou

Host *
  ServerAliveInterval 10
`
	if err := os.MkdirAll(paths.SSHDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.SSHConfigFile, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := Init(paths)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if res.ImportedHosts != 2 {
		t.Fatalf("expected 2 hosts (c00* and c005), got %d", res.ImportedHosts)
	}

	st, err := store.Load(paths.StoreFile)
	if err != nil {
		t.Fatal(err)
	}
	idx := store.FindHostIndexByAlias(st, "c00*")
	if idx < 0 {
		t.Fatalf("expected wildcard host c00* imported, got %+v", st.Hosts)
	}
	p := st.Hosts[idx]
	if p.HostName != "%h" || p.Port != 22 || p.User != "liuyang" || p.IdentityFile != "~/.ssh/amax" {
		t.Fatalf("unexpected wildcard host fields: %+v", p)
	}

	// Verify rendered order: exact host c005 BEFORE wildcard c00* BEFORE global Host *.
	managedBytes, err := os.ReadFile(paths.ManagedConfig)
	if err != nil {
		t.Fatal(err)
	}
	text := string(managedBytes)
	posExact := strings.Index(text, "Host c005")
	posWild := strings.Index(text, "Host c00*")
	posGlobal := strings.Index(text, "Host *")
	if posExact < 0 || posWild < 0 || posGlobal < 0 {
		t.Fatalf("missing expected blocks in managed config:\n%s", text)
	}
	if !(posExact < posWild && posWild < posGlobal) {
		t.Fatalf("expected order c005 < c00* < Host *, got positions %d, %d, %d:\n%s", posExact, posWild, posGlobal, text)
	}
}
