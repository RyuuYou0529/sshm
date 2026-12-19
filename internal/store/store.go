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

// NormalizeHostGroups deduplicates group names, strips "ungrouped" if any custom group is present,
// and falls back to ["ungrouped"] when no custom groups exist.
func NormalizeHostGroups(groups []string) []string {
	seen := map[string]bool{}
	var custom []string
	for _, g := range groups {
		g = strings.TrimSpace(g)
		if g == "" || g == model.DefaultGroup || seen[g] {
			continue
		}
		seen[g] = true
		custom = append(custom, g)
	}
	if len(custom) == 0 {
		return []string{model.DefaultGroup}
	}
	return custom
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

		h.Groups = NormalizeHostGroups(h.Groups)
		for _, g := range h.Groups {
			if !seen[g] {
				seen[g] = true
				groups = append(groups, g)
			}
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

// HostHasGroup reports whether host h belongs to group.
func HostHasGroup(h model.Host, group string) bool {
	return slices.Contains(h.Groups, group)
}

// FormatHostGroups joins a host's groups for display.
func FormatHostGroups(h model.Host) string {
	if len(h.Groups) == 0 {
		return model.DefaultGroup
	}
	return strings.Join(h.Groups, ", ")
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
		for j, g := range st.Hosts[i].Groups {
			if g == oldName {
				st.Hosts[i].Groups[j] = newName
			}
		}
		st.Hosts[i].Groups = NormalizeHostGroups(st.Hosts[i].Groups)
	}
	return nil
}

// DeleteGroup removes a custom group from all hosts; hosts with no remaining custom groups
// automatically fall back to "ungrouped".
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
		var kept []string
		for _, g := range st.Hosts[i].Groups {
			if g != name {
				kept = append(kept, g)
			}
		}
		st.Hosts[i].Groups = NormalizeHostGroups(kept)
	}
	return nil
}

// IsPatternAlias reports whether alias is a wildcard or multi-pattern OpenSSH Host pattern
// (such as "c00*", "*.lab", or "c00* !c001").
func IsPatternAlias(alias string) bool {
	return strings.ContainsAny(strings.TrimSpace(alias), "*?! ")
}

// IsConcreteHostName reports whether a HostName value represents a concrete IP or hostname
// rather than an OpenSSH token (like "%h") or wildcard pattern.
func IsConcreteHostName(hostname string) bool {
	hn := strings.TrimSpace(hostname)
	return hn != "" && !strings.ContainsAny(hn, "%*?")
}

// ValidateHost checks basic constraints on a host entry.
func ValidateHost(h model.Host) error {
	alias := strings.TrimSpace(h.Alias)
	if alias == "" {
		return errors.New("alias cannot be empty")
	}
	if alias == "*" {
		return errors.New(`bare "*" is reserved for global defaults`)
	}
	if strings.ContainsAny(alias, "\t\r\n") {
		return fmt.Errorf("alias %q cannot contain tabs or newlines", alias)
	}
	if !IsPatternAlias(alias) && strings.TrimSpace(h.HostName) == "" {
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

// FindHostIndexByIP finds the first host index matching a concrete HostName (case-insensitive).
// Non-concrete tokens such as "%h" or empty HostNames never match as IP duplicates.
func FindHostIndexByIP(st *model.Store, hostname string) int {
	if !IsConcreteHostName(hostname) {
		return -1
	}
	target := strings.ToLower(strings.TrimSpace(hostname))
	for i, h := range st.Hosts {
		if !IsConcreteHostName(h.HostName) {
			continue
		}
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
	h.Groups = NormalizeHostGroups(h.Groups)
	for _, g := range h.Groups {
		EnsureGroup(st, g)
	}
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
	updated.Groups = NormalizeHostGroups(updated.Groups)
	for _, g := range updated.Groups {
		EnsureGroup(st, g)
	}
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

// SetHostGroups replaces the complete set of groups assigned to a host.
func SetHostGroups(st *model.Store, alias string, groups []string) error {
	idx := FindHostIndexByAlias(st, alias)
	if idx < 0 {
		return fmt.Errorf("host %q not found", alias)
	}
	normalized := NormalizeHostGroups(groups)
	for _, g := range normalized {
		EnsureGroup(st, g)
	}
	st.Hosts[idx].Groups = normalized
	return nil
}

// SetGroupMembers updates membership of a custom group across all hosts.
// Checked aliases are added to group; unchecked aliases are removed from group
// (and fall back to "ungrouped" if no custom groups remain).
// Returns (addedCount, removedCount, error).
func SetGroupMembers(st *model.Store, group string, members map[string]bool) (int, int, error) {
	group = strings.TrimSpace(group)
	if group == model.DefaultGroup {
		return 0, 0, fmt.Errorf("%q is managed automatically for hosts without custom groups", model.DefaultGroup)
	}
	if !slices.Contains(st.Groups, group) {
		return 0, 0, fmt.Errorf("group %q not found", group)
	}

	added, removed := 0, 0
	for i := range st.Hosts {
		h := &st.Hosts[i]
		has := HostHasGroup(*h, group)
		want := members[h.Alias]
		if want && !has {
			h.Groups = NormalizeHostGroups(append(h.Groups, group))
			added++
		} else if !want && has {
			var kept []string
			for _, g := range h.Groups {
				if g != group {
					kept = append(kept, g)
				}
			}
			h.Groups = NormalizeHostGroups(kept)
			removed++
		}
	}
	return added, removed, nil
}

// SetTypeMembers batch-updates host types for targetType ("sync" or "local").
// Checked aliases are set to targetType; unchecked aliases are set to the opposite type.
// Returns (addedToTarget, removedFromTarget, error).
func SetTypeMembers(st *model.Store, targetType model.HostType, members map[string]bool) (int, int, error) {
	var otherType model.HostType
	switch targetType {
	case model.HostTypeSync:
		otherType = model.HostTypeLocal
	case model.HostTypeLocal:
		otherType = model.HostTypeSync
	default:
		return 0, 0, fmt.Errorf("invalid host type %q", targetType)
	}

	added, removed := 0, 0
	for i := range st.Hosts {
		h := &st.Hosts[i]
		want := members[h.Alias]
		if want && h.Type != targetType {
			h.Type = targetType
			added++
		} else if !want && h.Type == targetType {
			h.Type = otherType
			removed++
		}
	}
	return added, removed, nil
}

// GroupCounts returns a map of group name -> host count.
// A host in multiple groups is counted in each of its groups.
func GroupCounts(st *model.Store) map[string]int {
	counts := make(map[string]int, len(st.Groups))
	for _, g := range st.Groups {
		counts[g] = 0
	}
	for _, h := range st.Hosts {
		for _, g := range h.Groups {
			counts[g]++
		}
	}
	return counts
}

// TypeCounts returns counts of sync and local hosts.
func TypeCounts(st *model.Store) (syncCount, localCount int) {
	for _, h := range st.Hosts {
		if h.Type == model.HostTypeSync {
			syncCount++
		} else {
			localCount++
		}
	}
	return syncCount, localCount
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
