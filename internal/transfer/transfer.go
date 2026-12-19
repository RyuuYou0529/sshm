package transfer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"sshm/internal/model"
	"sshm/internal/store"
)

// IPConflict pairs an incoming export host with an existing local host sharing the same IP.
type IPConflict struct {
	Existing model.Host
	Incoming model.ExportHost
}

// ImportDecision captures the user's resolution for a single duplicate-IP conflict.
type ImportDecision struct {
	Conflict   IPConflict
	Resolution model.ConflictResolution
	NewAlias   string // Required when Resolution == ConflictKeepBoth
}

// ImportSummary reports the result of applying an import batch.
type ImportSummary struct {
	Added       int
	Overwritten int
	Skipped     int
	KeptBoth    int
}

// BuildExportBundle constructs a portable bundle containing all type=sync hosts
// and all groups they belong to. Private key material is never included.
func BuildExportBundle(st *model.Store) *model.ExportBundle {
	bundle := &model.ExportBundle{
		Version:    model.ExportVersion,
		ExportedAt: time.Now().UTC(),
		Groups:     []string{},
		Hosts:      []model.ExportHost{},
	}

	usedGroups := map[string]bool{}
	for _, h := range st.Hosts {
		if h.Type != model.HostTypeSync {
			continue
		}
		groups := store.NormalizeHostGroups(h.Groups)
		for _, g := range groups {
			usedGroups[g] = true
		}

		var extra map[string]string
		if len(h.ExtraOptions) > 0 {
			extra = make(map[string]string, len(h.ExtraOptions))
			for k, v := range h.ExtraOptions {
				extra[k] = v
			}
		}

		bundle.Hosts = append(bundle.Hosts, model.ExportHost{
			Alias:        h.Alias,
			HostName:     h.HostName,
			User:         h.User,
			Port:         h.Port,
			IdentityFile: h.IdentityFile,
			ProxyJump:    h.ProxyJump,
			Groups:       groups,
			ExtraOptions: extra,
		})
	}

	for _, g := range st.Groups {
		if usedGroups[g] {
			bundle.Groups = append(bundle.Groups, g)
		}
	}
	for g := range usedGroups {
		if !slices.Contains(bundle.Groups, g) {
			bundle.Groups = append(bundle.Groups, g)
		}
	}

	return bundle
}

// ExportToFile writes all type=sync hosts to outPath as formatted JSON.
func ExportToFile(st *model.Store, outPath string) (*model.ExportBundle, error) {
	bundle := BuildExportBundle(st)
	if len(bundle.Hosts) == 0 {
		return bundle, errors.New("no hosts marked as \"sync\" to export")
	}
	data, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal export bundle: %w", err)
	}
	data = append(data, '\n')
	if err := store.AtomicWriteFile(outPath, data, 0o600); err != nil {
		return nil, fmt.Errorf("write export file %s: %w", outPath, err)
	}
	return bundle, nil
}

// LoadExportFile reads and validates a portable JSON export bundle.
func LoadExportFile(inPath string) (*model.ExportBundle, error) {
	data, err := os.ReadFile(inPath)
	if err != nil {
		return nil, fmt.Errorf("read export file %s: %w", inPath, err)
	}
	var bundle model.ExportBundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return nil, fmt.Errorf("parse export file %s: %w", inPath, err)
	}
	if bundle.Version <= 0 {
		return nil, fmt.Errorf("invalid export file %s: missing version", inPath)
	}
	for i := range bundle.Hosts {
		bundle.Hosts[i].Groups = store.NormalizeHostGroups(bundle.Hosts[i].Groups)
	}
	return &bundle, nil
}

// SplitByIPConflict separates selected incoming hosts into non-conflicting entries
// and conflicts against the local store.
// For concrete HostNames (IPs/domains), conflict detection strictly matches HostName.
// For wildcard rules with non-concrete HostNames (such as "%h" or empty), it falls back to matching Alias.
func SplitByIPConflict(st *model.Store, selected []model.ExportHost) (nonConflicts []model.ExportHost, conflicts []IPConflict) {
	for _, incoming := range selected {
		var idx int
		if store.IsConcreteHostName(incoming.HostName) {
			idx = store.FindHostIndexByIP(st, incoming.HostName)
		} else {
			idx = store.FindHostIndexByAlias(st, incoming.Alias)
		}
		if idx >= 0 {
			conflicts = append(conflicts, IPConflict{
				Existing: st.Hosts[idx],
				Incoming: incoming,
			})
		} else {
			nonConflicts = append(nonConflicts, incoming)
		}
	}
	return nonConflicts, conflicts
}

// ApplyNonConflict imports a single host that has no IP conflict.
// Imported hosts are always stored with type="local" and active=true.
func ApplyNonConflict(st *model.Store, incoming model.ExportHost, aliasOverride string) error {
	h := exportHostToLocalHost(incoming)
	if strings.TrimSpace(aliasOverride) != "" {
		h.Alias = strings.TrimSpace(aliasOverride)
	}
	return store.AddHost(st, h)
}

// ApplyConflictDecision applies a single duplicate-IP resolution to st.
// - Overwrite: replaces the existing local host completely with imported fields (type=local, active=true).
// - Skip: leaves local host unchanged.
// - KeepBoth: inserts imported host under decision.NewAlias (type=local, active=true).
func ApplyConflictDecision(st *model.Store, decision ImportDecision) (model.ConflictResolution, error) {
	switch decision.Resolution {
	case model.ConflictSkip:
		return model.ConflictSkip, nil

	case model.ConflictOverwrite:
		idx := store.FindHostIndexByIP(st, decision.Conflict.Existing.HostName)
		if idx < 0 {
			idx = store.FindHostIndexByAlias(st, decision.Conflict.Existing.Alias)
		}
		if idx < 0 {
			return "", fmt.Errorf("existing host %q not found", decision.Conflict.Existing.Alias)
		}
		replacement := exportHostToLocalHost(decision.Conflict.Incoming)
		if err := store.ValidateHost(replacement); err != nil {
			return "", err
		}
		otherIdx := store.FindHostIndexByAlias(st, replacement.Alias)
		if otherIdx >= 0 && otherIdx != idx {
			return "", fmt.Errorf("alias %q is already used by another host (%s)", replacement.Alias, st.Hosts[otherIdx].HostName)
		}
		for _, g := range replacement.Groups {
			store.EnsureGroup(st, g)
		}
		st.Hosts[idx] = replacement
		store.Normalize(st)
		return model.ConflictOverwrite, nil

	case model.ConflictKeepBoth:
		newAlias := strings.TrimSpace(decision.NewAlias)
		if newAlias == "" {
			return "", errors.New("new alias is required when keeping both hosts")
		}
		h := exportHostToLocalHost(decision.Conflict.Incoming)
		h.Alias = newAlias
		if err := store.AddHost(st, h); err != nil {
			return "", err
		}
		return model.ConflictKeepBoth, nil

	default:
		return "", fmt.Errorf("unknown conflict resolution: %q", decision.Resolution)
	}
}

func exportHostToLocalHost(in model.ExportHost) model.Host {
	var extra map[string]string
	if len(in.ExtraOptions) > 0 {
		extra = make(map[string]string, len(in.ExtraOptions))
		for k, v := range in.ExtraOptions {
			extra[k] = v
		}
	}
	return model.Host{
		Alias:        strings.TrimSpace(in.Alias),
		HostName:     strings.TrimSpace(in.HostName),
		User:         strings.TrimSpace(in.User),
		Port:         in.Port,
		IdentityFile: strings.TrimSpace(in.IdentityFile),
		ProxyJump:    strings.TrimSpace(in.ProxyJump),
		Groups:       store.NormalizeHostGroups(in.Groups),
		Type:         model.HostTypeLocal,
		Active:       true,
		ExtraOptions: extra,
	}
}
