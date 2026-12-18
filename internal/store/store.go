package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"sshm/internal/model"
)

// Paths holds filesystem locations used by sshm.
type Paths struct {
	HomeDir       string // ~
	ConfigDir     string // ~/.config/sshm
	StoreFile     string // ~/.config/sshm/store.json
	BackupDir     string // ~/.config/sshm/backups
	SSHDir        string // ~/.ssh
	SSHConfigFile string // ~/.ssh/config
	ManagedConfig string // ~/.ssh/config.d/sshm.conf
}

// DefaultPaths resolves standard XDG/SSH paths under the current user's home directory.
func DefaultPaths() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}
	return PathsForHome(home, os.Getenv("XDG_CONFIG_HOME")), nil
}

// PathsForHome builds Paths rooted at a specific home directory (useful for tests).
func PathsForHome(home, xdgConfigHome string) Paths {
	configBase := xdgConfigHome
	if configBase == "" {
		configBase = filepath.Join(home, ".config")
	}
	configDir := filepath.Join(configBase, "sshm")
	sshDir := filepath.Join(home, ".ssh")

	return Paths{
		HomeDir:       home,
		ConfigDir:     configDir,
		StoreFile:     filepath.Join(configDir, "store.json"),
		BackupDir:     filepath.Join(configDir, "backups"),
		SSHDir:        sshDir,
		SSHConfigFile: filepath.Join(sshDir, "config"),
		ManagedConfig: filepath.Join(sshDir, "config.d", "sshm.conf"),
	}
}

// NewEmpty returns an initialized Store containing the default "ungrouped" group.
func NewEmpty() *model.Store {
	return &model.Store{
		Version: model.StoreVersion,
		Groups:  []string{model.DefaultGroup},
		Hosts:   []model.Host{},
	}
}

// Exists reports whether store.json exists on disk.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Load reads store.json from disk. If the file does not exist, it returns an empty store.
func Load(path string) (*model.Store, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return NewEmpty(), nil
		}
		return nil, fmt.Errorf("read store %s: %w", path, err)
	}

	var st model.Store
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("parse store %s: %w", path, err)
	}
	Normalize(&st)
	return &st, nil
}

// Save atomically persists store.json with 0600 permissions.
func Save(path string, st *model.Store) error {
	Normalize(st)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create store dir: %w", err)
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal store: %w", err)
	}
	data = append(data, '\n')
	return AtomicWriteFile(path, data, 0o600)
}

// AtomicWriteFile writes data to a temporary file in the same directory and renames it.
func AtomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".sshm-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// Normalize enforces invariants on a Store: default group present, deduplicated groups,
// valid host types and groups.
func Normalize(st *model.Store) {
	if st.Version <= 0 {
		st.Version = model.StoreVersion
	}

	seen := map[string]bool{model.DefaultGroup: true}
	groups := []string{model.DefaultGroup}
	for _, g := range st.Groups {
		g = strings.TrimSpace(g)
		if g == "" || seen[g] {
			continue
		}
		seen[g] = true
		groups = append(groups, g)
	}

	for i := range st.Hosts {
		h := &st.Hosts[i]
		h.Alias = strings.TrimSpace(h.Alias)
		h.HostName = strings.TrimSpace(h.HostName)
		h.User = strings.TrimSpace(h.User)
		h.IdentityFile = strings.TrimSpace(h.IdentityFile)
		h.ProxyJump = strings.TrimSpace(h.ProxyJump)

		h.Group = strings.TrimSpace(h.Group)
		if h.Group == "" {
			h.Group = model.DefaultGroup
		}
		if !seen[h.Group] {
			seen[h.Group] = true
			groups = append(groups, h.Group)
		}

		if h.Type != model.HostTypeLocal && h.Type != model.HostTypeSync {
			h.Type = model.HostTypeLocal
		}
		if h.Port < 0 {
			h.Port = 0
		}
	}

	st.Groups = groups
	if st.Hosts == nil {
		st.Hosts = []model.Host{}
	}
}

// EnsureGroup adds a group if it does not already exist.
func EnsureGroup(st *model.Store, name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	if !slices.Contains(st.Groups, name) {
		st.Groups = append(st.Groups, name)
	}
}

// AddGroup creates a new custom group.
func AddGroup(st *model.Store, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("group name cannot be empty")
	}
	if slices.Contains(st.Groups, name) {
		return fmt.Errorf("group %q already exists", name)
	}
	st.Groups = append(st.Groups, name)
	return nil
}

// RenameGroup renames a custom group and updates all hosts belonging to it.
func RenameGroup(st *model.Store, oldName, newName string) error {
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == model.DefaultGroup {
		return fmt.Errorf("group %q cannot be renamed", model.DefaultGroup)
	}
	if newName == "" {
		return errors.New("new group name cannot be empty")
	}
	if oldName == newName {
		return nil
	}
	idx := slices.Index(st.Groups, oldName)
	if idx < 0 {
		return fmt.Errorf("group %q not found", oldName)
	}
	if slices.Contains(st.Groups, newName) {
		return fmt.Errorf("group %q already exists", newName)
	}
	st.Groups[idx] = newName
	for i := range st.Hosts {
		if st.Hosts[i].Group == oldName {
			st.Hosts[i].Group = newName
		}
	}
	return nil
}

// DeleteGroup removes a custom group and moves all its hosts into "ungrouped".
func DeleteGroup(st *model.Store, name string) error {
	name = strings.TrimSpace(name)
	if name == model.DefaultGroup {
		return fmt.Errorf("group %q cannot be deleted", model.DefaultGroup)
	}
	idx := slices.Index(st.Groups, name)
	if idx < 0 {
		return fmt.Errorf("group %q not found", name)
	}
	st.Groups = slices.Delete(st.Groups, idx, idx+1)
	for i := range st.Hosts {
		if st.Hosts[i].Group == name {
			st.Hosts[i].Group = model.DefaultGroup
		}
	}
	return nil
}

// ValidateHost checks basic constraints on a host entry.
func ValidateHost(h model.Host) error {
	alias := strings.TrimSpace(h.Alias)
	if alias == "" {
		return errors.New("alias cannot be empty")
	}
	if strings.ContainsAny(alias, " \t\r\n*?") {
		return fmt.Errorf("alias %q cannot contain whitespace or wildcards", alias)
	}
	if strings.TrimSpace(h.HostName) == "" {
		return errors.New("hostname/IP cannot be empty")
	}
	if h.Port < 0 || h.Port > 65535 {
		return fmt.Errorf("invalid port %d", h.Port)
	}
	return nil
}

// FindHostIndexByAlias finds the index of a host by exact alias, or -1 if not found.
func FindHostIndexByAlias(st *model.Store, alias string) int {
	for i, h := range st.Hosts {
		if h.Alias == alias {
			return i
		}
	}
	return -1
}

// FindHostIndexByIP finds the first host index matching HostName (case-insensitive, trimmed).
func FindHostIndexByIP(st *model.Store, hostname string) int {
	target := strings.ToLower(strings.TrimSpace(hostname))
	if target == "" {
		return -1
	}
	for i, h := range st.Hosts {
		if strings.ToLower(strings.TrimSpace(h.HostName)) == target {
			return i
		}
	}
	return -1
}

// AddHost validates and appends a new host to the store.
func AddHost(st *model.Store, h model.Host) error {
	if err := ValidateHost(h); err != nil {
		return err
	}
	if FindHostIndexByAlias(st, strings.TrimSpace(h.Alias)) >= 0 {
		return fmt.Errorf("host alias %q already exists", h.Alias)
	}
	if strings.TrimSpace(h.Group) == "" {
		h.Group = model.DefaultGroup
	}
	EnsureGroup(st, h.Group)
	if h.Type != model.HostTypeLocal && h.Type != model.HostTypeSync {
		h.Type = model.HostTypeLocal
	}
	st.Hosts = append(st.Hosts, h)
	Normalize(st)
	return nil
}

// UpdateHost replaces an existing host identified by origAlias.
// If the alias changes, references in other hosts' ProxyJump fields are updated automatically.
func UpdateHost(st *model.Store, origAlias string, updated model.Host) error {
	idx := FindHostIndexByAlias(st, origAlias)
	if idx < 0 {
		return fmt.Errorf("host %q not found", origAlias)
	}
	if err := ValidateHost(updated); err != nil {
		return err
	}
	newAlias := strings.TrimSpace(updated.Alias)
	if newAlias != origAlias && FindHostIndexByAlias(st, newAlias) >= 0 {
		return fmt.Errorf("host alias %q already exists", newAlias)
	}
	if strings.TrimSpace(updated.Group) == "" {
		updated.Group = model.DefaultGroup
	}
	EnsureGroup(st, updated.Group)
	if updated.Type != model.HostTypeLocal && updated.Type != model.HostTypeSync {
		updated.Type = model.HostTypeLocal
	}

	st.Hosts[idx] = updated

	if newAlias != origAlias {
		for i := range st.Hosts {
			if st.Hosts[i].ProxyJump == "" {
				continue
			}
			hops := strings.Split(st.Hosts[i].ProxyJump, ",")
			changed := false
			for j, hop := range hops {
				if strings.TrimSpace(hop) == origAlias {
					hops[j] = newAlias
					changed = true
				}
			}
			if changed {
				st.Hosts[i].ProxyJump = strings.Join(hops, ",")
			}
		}
	}

	Normalize(st)
	return nil
}

// DeleteHost removes a host by alias.
func DeleteHost(st *model.Store, alias string) error {
	idx := FindHostIndexByAlias(st, alias)
	if idx < 0 {
		return fmt.Errorf("host %q not found", alias)
	}
	st.Hosts = slices.Delete(st.Hosts, idx, idx+1)
	return nil
}

// ToggleActive flips a host's active state and returns the new state.
func ToggleActive(st *model.Store, alias string) (bool, error) {
	idx := FindHostIndexByAlias(st, alias)
	if idx < 0 {
		return false, fmt.Errorf("host %q not found", alias)
	}
	st.Hosts[idx].Active = !st.Hosts[idx].Active
	return st.Hosts[idx].Active, nil
}

// ToggleType switches a host between local and sync and returns the new type.
func ToggleType(st *model.Store, alias string) (model.HostType, error) {
	idx := FindHostIndexByAlias(st, alias)
	if idx < 0 {
		return "", fmt.Errorf("host %q not found", alias)
	}
	if st.Hosts[idx].Type == model.HostTypeSync {
		st.Hosts[idx].Type = model.HostTypeLocal
	} else {
		st.Hosts[idx].Type = model.HostTypeSync
	}
	return st.Hosts[idx].Type, nil
}

// SetHostKey sets IdentityFile for a host.
func SetHostKey(st *model.Store, alias, keyPath string) error {
	idx := FindHostIndexByAlias(st, alias)
	if idx < 0 {
		return fmt.Errorf("host %q not found", alias)
	}
	st.Hosts[idx].IdentityFile = strings.TrimSpace(keyPath)
	return nil
}

// SetHostGroup moves a host to a different group.
func SetHostGroup(st *model.Store, alias, group string) error {
	idx := FindHostIndexByAlias(st, alias)
	if idx < 0 {
		return fmt.Errorf("host %q not found", alias)
	}
	group = strings.TrimSpace(group)
	if group == "" {
		group = model.DefaultGroup
	}
	EnsureGroup(st, group)
	st.Hosts[idx].Group = group
	return nil
}

// GroupCounts returns a map of group name -> host count.
func GroupCounts(st *model.Store) map[string]int {
	counts := make(map[string]int, len(st.Groups))
	for _, g := range st.Groups {
		counts[g] = 0
	}
	for _, h := range st.Hosts {
		counts[h.Group]++
	}
	return counts
}

// JumpWarning returns a human-readable warning if any ProxyJump hop is missing or inactive.
func JumpWarning(st *model.Store, h model.Host) string {
	if strings.TrimSpace(h.ProxyJump) == "" {
		return ""
	}
	for _, hop := range strings.Split(h.ProxyJump, ",") {
		hop = strings.TrimSpace(hop)
		if hop == "" {
			continue
		}
		// Ignore raw user@host:port targets that are not managed aliases.
		if strings.ContainsAny(hop, "@:") {
			continue
		}
		idx := FindHostIndexByAlias(st, hop)
		if idx < 0 {
			return fmt.Sprintf("jump host %q not found", hop)
		}
		if !st.Hosts[idx].Active {
			return fmt.Sprintf("jump host %q inactive", hop)
		}
	}
	return ""
}
