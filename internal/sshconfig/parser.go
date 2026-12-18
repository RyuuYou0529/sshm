package sshconfig

import "sshm/internal/model"

// ParseResult contains named hosts and global wildcard options extracted from ~/.ssh/config.
type ParseResult struct {
	Hosts         []model.Host
	GlobalOptions map[string]string
}
