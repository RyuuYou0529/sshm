package sshconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"sshm/internal/store"
)

// BackupInfo describes a saved backup of ~/.ssh/config under ~/.config/sshm/backups/.
type BackupInfo struct {
	Name      string
	Path      string
	CreatedAt time.Time
	SizeBytes int64
}

// CreateBackup copies configPath into backupDir with a timestamped filename.
func CreateBackup(configPath, backupDir string) (*BackupInfo, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("read %s for backup: %w", configPath, err)
	}
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return nil, fmt.Errorf("create backup dir: %w", err)
	}

	now := time.Now()
	base := fmt.Sprintf("ssh_config.%s", now.Format("20060102_150405"))
	name := base + ".bak"
	dest := filepath.Join(backupDir, name)
	for seq := 1; ; seq++ {
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			break
		}
		name = fmt.Sprintf("%s_%d.bak", base, seq)
		dest = filepath.Join(backupDir, name)
	}

	if err := store.AtomicWriteFile(dest, data, 0o600); err != nil {
		return nil, fmt.Errorf("write backup %s: %w", dest, err)
	}
	return &BackupInfo{
		Name:      name,
		Path:      dest,
		CreatedAt: now,
		SizeBytes: int64(len(data)),
	}, nil
}

// ListBackups returns all .bak files in backupDir sorted newest-first.
func ListBackups(backupDir string) ([]BackupInfo, error) {
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read backup dir: %w", err)
	}

	var backups []BackupInfo
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".bak") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		backups = append(backups, BackupInfo{
			Name:      entry.Name(),
			Path:      filepath.Join(backupDir, entry.Name()),
			CreatedAt: info.ModTime(),
			SizeBytes: info.Size(),
		})
	}

	sort.Slice(backups, func(i, j int) bool {
		if !backups[i].CreatedAt.Equal(backups[j].CreatedAt) {
			return backups[i].CreatedAt.After(backups[j].CreatedAt)
		}
		return backups[i].Name > backups[j].Name
	})

	return backups, nil
}
