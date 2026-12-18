package tui

// view_config.go implements ModuleConfig:
// - Inspect store.json, ~/.ssh/config, ~/.ssh/config.d/sshm.conf, and backups
// - Trigger init (backup + import ~/.ssh/config) or rollback (restore backup / flatten)
