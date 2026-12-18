package keys

import (
	"os"
	"path/filepath"
	"testing"

	"sshm/internal/model"
)

func TestScanSSHKeys(t *testing.T) {
	home := t.TempDir()
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Create valid keypair, private-only key, and ignored files.
	_ = os.WriteFile(filepath.Join(sshDir, "id_ed25519"), []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----\n"), 0o600)
	_ = os.WriteFile(filepath.Join(sshDir, "id_ed25519.pub"), []byte("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITest user@mac\n"), 0o644)
	_ = os.WriteFile(filepath.Join(sshDir, "work_rsa"), []byte("-----BEGIN RSA PRIVATE KEY-----\nabc\n-----END RSA PRIVATE KEY-----\n"), 0o600)
	_ = os.WriteFile(filepath.Join(sshDir, "config"), []byte("Include ~/.ssh/config.d/sshm.conf\n"), 0o600)
	_ = os.WriteFile(filepath.Join(sshDir, "known_hosts"), []byte("10.0.0.1 ssh-ed25519 AAAA\n"), 0o644)
	_ = os.WriteFile(filepath.Join(sshDir, "authorized_keys"), []byte("ssh-ed25519 AAAA\n"), 0o600)

	hosts := []model.Host{
		{Alias: "dev-1", HostName: "10.0.0.1", IdentityFile: "~/.ssh/id_ed25519"},
		{Alias: "dev-2", HostName: "10.0.0.2", IdentityFile: "~/.ssh/missing_key"},
	}

	scanner := NewScanner(home, sshDir)
	found, err := scanner.Scan(hosts)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(found) != 2 {
		t.Fatalf("expected 2 keys, got %d: %+v", len(found), found)
	}
	if found[0].Name != "id_ed25519" || found[0].KeyType != "ed25519" || found[0].Comment != "user@mac" {
		t.Fatalf("unexpected first key: %+v", found[0])
	}
	if len(found[0].UsedByAliases) != 1 || found[0].UsedByAliases[0] != "dev-1" {
		t.Fatalf("expected dev-1 usage, got %+v", found[0].UsedByAliases)
	}
	if found[1].Name != "work_rsa" || found[1].HasPublicKey || found[1].KeyType != "rsa" {
		t.Fatalf("unexpected second key: %+v", found[1])
	}

	if !scanner.HostKeyExists("~/.ssh/id_ed25519") {
		t.Fatalf("expected id_ed25519 to exist")
	}
	if scanner.HostKeyExists("~/.ssh/missing_key") {
		t.Fatalf("expected missing_key not to exist")
	}
}
