package keys

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sshm/internal/model"
)

// Scanner discovers standardized SSH private/public keys under ~/.ssh/.
type Scanner struct {
	HomeDir string
	SSHDir  string
}

// NewScanner returns a Scanner rooted at homeDir and sshDir.
func NewScanner(homeDir, sshDir string) *Scanner {
	return &Scanner{HomeDir: homeDir, SSHDir: sshDir}
}

// Scan discovers local SSH private keys under SSHDir and cross-references host usage.
func (s *Scanner) Scan(hosts []model.Host) ([]model.SSHKey, error) {
	entries, err := os.ReadDir(s.SSHDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	// Build map from normalized absolute key path -> host aliases referencing it.
	usage := map[string][]string{}
	for _, h := range hosts {
		if strings.TrimSpace(h.IdentityFile) == "" {
			continue
		}
		abs := s.ExpandPath(h.IdentityFile)
		usage[abs] = append(usage[abs], h.Alias)
	}

	var result []model.SSHKey
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if shouldSkipFile(name) {
			continue
		}
		fullPath := filepath.Join(s.SSHDir, name)
		pubPath := fullPath + ".pub"
		_, pubErr := os.Stat(pubPath)
		hasPub := pubErr == nil

		if !hasPub && !looksLikePrivateKey(fullPath) {
			continue
		}

		key := model.SSHKey{
			Name:          name,
			PrivatePath:   s.DisplayPath(fullPath),
			HasPublicKey:  hasPub,
			UsedByAliases: usage[filepath.Clean(fullPath)],
		}
		if hasPub {
			key.PublicPath = s.DisplayPath(pubPath)
			key.KeyType, key.Comment = parsePublicKeyMeta(pubPath)
		} else {
			key.KeyType = detectPrivateKeyType(fullPath)
		}
		result = append(result, key)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result, nil
}

// HostKeyExists reports whether a host's IdentityFile exists on the local machine.
// An empty IdentityFile returns true (OpenSSH uses its default key search).
func (s *Scanner) HostKeyExists(identityFile string) bool {
	identityFile = strings.TrimSpace(identityFile)
	if identityFile == "" {
		return true
	}
	abs := s.ExpandPath(identityFile)
	info, err := os.Stat(abs)
	return err == nil && !info.IsDir()
}

// ReadPublicKey returns the trimmed contents of a key's .pub file.
func (s *Scanner) ReadPublicKey(key model.SSHKey) (string, error) {
	if !key.HasPublicKey || key.PublicPath == "" {
		return "", os.ErrNotExist
	}
	data, err := os.ReadFile(s.ExpandPath(key.PublicPath))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// ExpandPath resolves "~/" and relative paths (relative to SSHDir) into clean absolute paths.
func (s *Scanner) ExpandPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Clean(filepath.Join(s.HomeDir, p[2:]))
	}
	if p == "~" {
		return filepath.Clean(s.HomeDir)
	}
	if !filepath.IsAbs(p) {
		return filepath.Clean(filepath.Join(s.SSHDir, p))
	}
	return filepath.Clean(p)
}

// DisplayPath formats an absolute path inside HomeDir with a leading "~/".
func (s *Scanner) DisplayPath(absPath string) string {
	absPath = filepath.Clean(absPath)
	if s.HomeDir != "" {
		if rel, err := filepath.Rel(s.HomeDir, absPath); err == nil && !strings.HasPrefix(rel, "..") {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return absPath
}

func shouldSkipFile(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	if strings.HasSuffix(name, ".pub") || strings.HasSuffix(name, ".bak") || strings.HasSuffix(name, ".old") {
		return true
	}
	switch name {
	case "config", "known_hosts", "known_hosts.old", "authorized_keys", "authorized_keys2", "environment", "rc":
		return true
	}
	if strings.HasPrefix(name, "known_hosts.") || strings.HasPrefix(name, "config.") {
		return true
	}
	return false
}

func looksLikePrivateKey(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	buf := make([]byte, 256)
	n, _ := f.Read(buf)
	header := buf[:n]
	return bytes.Contains(header, []byte("-----BEGIN ")) && bytes.Contains(header, []byte("PRIVATE KEY-----"))
}

func detectPrivateKeyType(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return "unknown"
	}
	defer f.Close()
	buf := make([]byte, 128)
	n, _ := f.Read(buf)
	line := string(buf[:n])
	switch {
	case strings.Contains(line, "OPENSSH PRIVATE KEY"):
		return "openssh"
	case strings.Contains(line, "RSA PRIVATE KEY"):
		return "rsa"
	case strings.Contains(line, "EC PRIVATE KEY"):
		return "ecdsa"
	case strings.Contains(line, "DSA PRIVATE KEY"):
		return "dsa"
	default:
		return "private"
	}
}

func parsePublicKeyMeta(pubPath string) (keyType, comment string) {
	data, err := os.ReadFile(pubPath)
	if err != nil {
		return "", ""
	}
	fields := strings.Fields(strings.TrimSpace(string(data)))
	if len(fields) == 0 {
		return "", ""
	}
	switch fields[0] {
	case "ssh-ed25519":
		keyType = "ed25519"
	case "ssh-rsa":
		keyType = "rsa"
	case "ssh-dss":
		keyType = "dsa"
	case "sk-ssh-ed25519@openssh.com":
		keyType = "ed25519-sk"
	case "sk-ecdsa-sha2-nistp256@openssh.com":
		keyType = "ecdsa-sk"
	default:
		if strings.HasPrefix(fields[0], "ecdsa-sha2-") {
			keyType = "ecdsa"
		} else {
			keyType = fields[0]
		}
	}
	if len(fields) >= 3 {
		comment = strings.Join(fields[2:], " ")
	}
	return keyType, comment
}
