package store

import (
	"os"
	"path/filepath"

	"sshm/internal/model"
)

// Paths holds filesystem locations used by sshm.
type Paths struct {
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
	configBase := os.Getenv("XDG_CONFIG_HOME")
	if configBase == "" {
		configBase = filepath.Join(home, ".config")
	}
	configDir := filepath.Join(configBase, "sshm")
	sshDir := filepath.Join(home, ".ssh")

	return Paths{
		ConfigDir:     configDir,
		StoreFile:     filepath.Join(configDir, "store.json"),
		BackupDir:     filepath.Join(configDir, "backups"),
		SSHDir:        sshDir,
		SSHConfigFile: filepath.Join(sshDir, "config"),
		ManagedConfig: filepath.Join(sshDir, "config.d", "sshm.conf"),
	}, nil
}

// NewEmpty returns an initialized Store containing the default "ungrouped" group.
func NewEmpty() *model.Store {
	return &model.Store{
		Version: model.StoreVersion,
		Groups:  []string{model.DefaultGroup},
		Hosts:   []model.Host{},
	}
}
