package cmd

import (
	"errors"
	"fmt"
	"time"

	"sshm/internal/store"
	"sshm/internal/transfer"
	"sshm/internal/tui"
)

func runExport(args []string) error {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Print(`Usage: sshm export [output-file]

Exports all hosts with type="sync" and their groups to a single portable JSON file.
Defaults to ./sshm-export-YYYYMMDD.json when output-file is omitted.
`)
		return nil
	}

	paths, err := store.DefaultPaths()
	if err != nil {
		return err
	}
	st, err := store.Load(paths.StoreFile)
	if err != nil {
		return err
	}

	outPath := fmt.Sprintf("sshm-export-%s.json", time.Now().Format("20060102"))
	if len(args) > 0 {
		outPath = args[0]
	}

	bundle, err := transfer.ExportToFile(st, outPath)
	if err != nil {
		return err
	}

	fmt.Printf("Exported %d sync host(s) across %d group(s) to %s\n",
		len(bundle.Hosts), len(bundle.Groups), outPath)
	return nil
}

func runImport(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(`Usage: sshm import <export-file.json>

Opens the interactive TUI import wizard:
  1. Select which hosts to import from the bundle
  2. Review any duplicate-IP conflicts one by one (overwrite / skip / keep both)
All imported hosts default to type="local" and active=true.
`)
		if len(args) == 0 {
			return errors.New("missing export file path")
		}
		return nil
	}

	paths, err := store.DefaultPaths()
	if err != nil {
		return err
	}
	return tui.RunWithImport(paths, args[0])
}
