package cmd

import "fmt"

// runInit backs up ~/.ssh/config, imports existing hosts as (local, ungrouped, active),
// and rewrites ~/.ssh/config to include ~/.ssh/config.d/sshm.conf.
func runInit(args []string) error {
	return fmt.Errorf("sshm init is not implemented yet")
}
