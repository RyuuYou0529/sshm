package cmd

import "fmt"

// runExport writes all hosts with type=sync (and their groups) into a single JSON file.
func runExport(args []string) error {
	return fmt.Errorf("sshm export is not implemented yet")
}

// runImport imports hosts from an exported JSON bundle with interactive selection
// and per-item duplicate-IP conflict resolution.
func runImport(args []string) error {
	return fmt.Errorf("sshm import is not implemented yet")
}
