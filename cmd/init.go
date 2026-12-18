package cmd

import (
	"fmt"

	"sshm/internal/sshconfig"
	"sshm/internal/store"
)

func runInit(args []string) error {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Print(`Usage: sshm init

Backs up ~/.ssh/config to ~/.config/sshm/backups/, parses existing named hosts
with defaults (group="ungrouped", type="local", active=true), renders
~/.ssh/config.d/sshm.conf, and rewrites ~/.ssh/config to a minimal Include file.
`)
		return nil
	}

	paths, err := store.DefaultPaths()
	if err != nil {
		return err
	}

	res, err := sshconfig.Init(paths)
	if err != nil {
		return err
	}

	if res.BackupPath != "" {
		fmt.Printf("Backup saved:   %s\n", res.BackupPath)
	}
	if res.AlreadyEmpty {
		fmt.Println("No existing ~/.ssh/config found; initialized empty store.")
	} else {
		fmt.Printf("Imported hosts: %d (group=ungrouped, type=local, active=true)\n", res.ImportedHosts)
	}
	fmt.Printf("Store file:     %s\n", paths.StoreFile)
	fmt.Printf("Managed config: %s\n", paths.ManagedConfig)
	fmt.Printf("SSH config:     %s (Include only)\n", paths.SSHConfigFile)
	return nil
}
