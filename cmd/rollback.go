package cmd

import "fmt"

// runRollback exits sshm management using one of two modes:
//  1. --from-backup [backup-file]: restore ~/.ssh/config from a saved backup.
//  2. --flatten: write all currently managed hosts (grouped by group) directly into
//     ~/.ssh/config, remove the Include directive / sshm.conf, and stop managing.
func runRollback(args []string) error {
	return fmt.Errorf("sshm rollback is not implemented yet")
}
