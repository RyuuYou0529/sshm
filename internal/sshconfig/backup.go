package sshconfig

import "time"

// BackupInfo describes a saved backup of ~/.ssh/config under ~/.config/sshm/backups/.
type BackupInfo struct {
	Name      string
	Path      string
	CreatedAt time.Time
	SizeBytes int64
}
