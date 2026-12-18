package cmd

import (
	"fmt"
	"os"

	"sshm/internal/tui"
)

// Version is injected at build time via -ldflags.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// Execute routes CLI arguments to subcommands or launches the interactive TUI by default.
func Execute(args []string) error {
	if len(args) == 0 {
		return tui.Run()
	}

	switch args[0] {
	case "init":
		return runInit(args[1:])
	case "export":
		return runExport(args[1:])
	case "import":
		return runImport(args[1:])
	case "rollback":
		return runRollback(args[1:])
	case "version", "-v", "--version":
		fmt.Printf("sshm %s (commit %s, built %s)\n", Version, Commit, Date)
		return nil
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", args[0])
		printUsage()
		return fmt.Errorf("unknown command: %s", args[0])
	}
}

func printUsage() {
	fmt.Print(`sshm - Lightweight SSH host manager with TUI

Usage:
  sshm                        Launch interactive TUI
  sshm init                   Backup ~/.ssh/config and import existing hosts
  sshm export [file]          Export hosts marked as "sync" to a portable JSON file
  sshm import <file>          Import hosts from an exported JSON file
  sshm rollback [options]     Stop managing ~/.ssh/config and restore or flatten config
  sshm version                Print version information
  sshm help                   Show this help message
`)
}
