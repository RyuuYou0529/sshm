package model

import (
	"encoding/json"
	"strings"
	"time"
)

const (
	// StoreVersion is the schema version of store.json.
	StoreVersion = 1

	// ExportVersion is the schema version of exported sync bundles.
	ExportVersion = 1

	// DefaultGroup is the built-in fallback group for hosts without custom groups.
	DefaultGroup = "ungrouped"

	// DefaultPort is the default SSH TCP port.
	DefaultPort = 22
)

// HostType controls whether a host is local-only or included during export.
type HostType string

const (
	HostTypeLocal HostType = "local"
	HostTypeSync  HostType = "sync"
)

// Store is the single source of truth persisted at ~/.config/sshm/store.json.
type Store struct {
	Version       int               `json:"version"`
	Groups        []string          `json:"groups"`
	Hosts         []Host            `json:"hosts"`
	GlobalOptions map[string]string `json:"global_options,omitempty"`
}

// Host represents a single managed SSH host entry.
// A host may belong to multiple custom groups; when it belongs to none, Groups is ["ungrouped"].
type Host struct {
	Alias        string            `json:"alias"`
	HostName     string            `json:"hostname"`
	User         string            `json:"user,omitempty"`
	Port         int               `json:"port,omitempty"`
	IdentityFile string            `json:"identity_file,omitempty"`
	ProxyJump    string            `json:"proxy_jump,omitempty"`
	Groups       []string          `json:"groups"`
	Type         HostType          `json:"type"`
	Active       bool              `json:"active"`
	ExtraOptions map[string]string `json:"extra_options,omitempty"`
}

// UnmarshalJSON supports both the current "groups": []string format and
// legacy single-group "group": string files without data loss.
func (h *Host) UnmarshalJSON(data []byte) error {
	type hostAlias Host
	var aux struct {
		hostAlias
		LegacyGroup string `json:"group"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*h = Host(aux.hostAlias)
	if len(h.Groups) == 0 && strings.TrimSpace(aux.LegacyGroup) != "" {
		h.Groups = []string{strings.TrimSpace(aux.LegacyGroup)}
	}
	return nil
}

// ExportBundle is the portable file produced by `sshm export` and consumed by `sshm import`.
// It never contains private key material.
type ExportBundle struct {
	Version    int          `json:"version"`
	ExportedAt time.Time    `json:"exported_at"`
	Groups     []string     `json:"groups"`
	Hosts      []ExportHost `json:"hosts"`
}

// ExportHost is the portable representation of a sync host inside an ExportBundle.
type ExportHost struct {
	Alias        string            `json:"alias"`
	HostName     string            `json:"hostname"`
	User         string            `json:"user,omitempty"`
	Port         int               `json:"port,omitempty"`
	IdentityFile string            `json:"identity_file,omitempty"`
	ProxyJump    string            `json:"proxy_jump,omitempty"`
	Groups       []string          `json:"groups"`
	ExtraOptions map[string]string `json:"extra_options,omitempty"`
}

// UnmarshalJSON supports both "groups": []string and legacy "group": string in export files.
func (eh *ExportHost) UnmarshalJSON(data []byte) error {
	type exportHostAlias ExportHost
	var aux struct {
		exportHostAlias
		LegacyGroup string `json:"group"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*eh = ExportHost(aux.exportHostAlias)
	if len(eh.Groups) == 0 && strings.TrimSpace(aux.LegacyGroup) != "" {
		eh.Groups = []string{strings.TrimSpace(aux.LegacyGroup)}
	}
	return nil
}

// ConflictResolution describes how a duplicate-IP conflict is resolved during import.
type ConflictResolution string

const (
	ConflictOverwrite ConflictResolution = "overwrite"
	ConflictSkip      ConflictResolution = "skip"
	ConflictKeepBoth  ConflictResolution = "keep_both"
)

// SSHKey describes a local SSH keypair discovered under ~/.ssh/.
type SSHKey struct {
	Name          string   `json:"name"`
	PrivatePath   string   `json:"private_path"`
	PublicPath    string   `json:"public_path,omitempty"`
	HasPublicKey  bool     `json:"has_public_key"`
	KeyType       string   `json:"key_type,omitempty"`
	Comment       string   `json:"comment,omitempty"`
	UsedByAliases []string `json:"used_by_aliases,omitempty"`
}
