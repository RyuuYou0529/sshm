package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"sshm/internal/sshconfig"
	"sshm/internal/store"
)

func runRollback(args []string) error {
	paths, err := store.DefaultPaths()
	if err != nil {
		return err
	}

	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help":
			printRollbackUsage()
			return nil
		case "--list-backups":
			return printBackups(paths)
		case "--from-backup":
			backupTarget := ""
			if len(args) > 1 {
				backupTarget = args[1]
			}
			return executeRollbackFromBackup(paths, backupTarget)
		case "--flatten":
			return executeRollbackFlatten(paths)
		default:
			printRollbackUsage()
			return fmt.Errorf("unknown rollback option: %s", args[0])
		}
	}

	// Interactive mode when called with no flags.
	reader := bufio.NewReader(os.Stdin)
	fmt.Println("sshm rollback — stop managing ~/.ssh/config:")
	fmt.Println("  [1] Restore ~/.ssh/config from a saved backup")
	fmt.Println("  [2] Write all currently managed hosts (ordered by group) into ~/.ssh/config and exit sshm")
	fmt.Print("Choose an option [1/2] (or q to cancel): ")

	choice, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	switch strings.TrimSpace(strings.ToLower(choice)) {
	case "1":
		backups, err := sshconfig.ListBackups(paths.BackupDir)
		if err != nil {
			return err
		}
		if len(backups) == 0 {
			return fmt.Errorf("no backups found in %s", paths.BackupDir)
		}
		fmt.Println("\nAvailable backups:")
		for i, b := range backups {
			fmt.Printf("  [%d] %s (%s, %d bytes)\n", i+1, b.Name, b.CreatedAt.Format("2006-01-02 15:04:05"), b.SizeBytes)
		}
		fmt.Print("Select backup number [default: 1]: ")
		pickStr, err := reader.ReadString('\n')
		if err != nil {
			return err
		}
		pickStr = strings.TrimSpace(pickStr)
		pickIdx := 0
		if pickStr != "" {
			n, err := strconv.Atoi(pickStr)
			if err != nil || n < 1 || n > len(backups) {
				return errors.New("invalid backup selection")
			}
			pickIdx = n - 1
		}
		return executeRollbackFromBackup(paths, backups[pickIdx].Path)

	case "2":
		return executeRollbackFlatten(paths)

	case "q", "":
		fmt.Println("Cancelled.")
		return nil

	default:
		return fmt.Errorf("invalid choice: %s", strings.TrimSpace(choice))
	}
}

func executeRollbackFromBackup(paths store.Paths, target string) error {
	restoredPath, err := sshconfig.RollbackFromBackup(paths, target)
	if err != nil {
		return err
	}
	fmt.Printf("Restored ~/.ssh/config from backup: %s\n", restoredPath)
	fmt.Printf("Removed managed config: %s\n", paths.ManagedConfig)
	fmt.Println("sshm is no longer managing ~/.ssh/config.")
	return nil
}

func executeRollbackFlatten(paths store.Paths) error {
	st, err := store.Load(paths.StoreFile)
	if err != nil {
		return err
	}
	if err := sshconfig.RollbackFlatten(paths, st); err != nil {
		return err
	}
	fmt.Printf("Wrote %d host(s) grouped by %d group(s) into %s\n",
		len(st.Hosts), len(st.Groups), paths.SSHConfigFile)
	fmt.Printf("Removed managed config: %s\n", paths.ManagedConfig)
	fmt.Println("sshm is no longer managing ~/.ssh/config.")
	return nil
}

func printBackups(paths store.Paths) error {
	backups, err := sshconfig.ListBackups(paths.BackupDir)
	if err != nil {
		return err
	}
	if len(backups) == 0 {
		fmt.Printf("No backups found in %s\n", paths.BackupDir)
		return nil
	}
	for _, b := range backups {
		fmt.Printf("%s\t%s\t%d bytes\n", b.Name, b.CreatedAt.Format("2006-01-02 15:04:05"), b.SizeBytes)
	}
	return nil
}

func printRollbackUsage() {
	fmt.Print(`Usage:
  sshm rollback                         Interactive choice between backup restore and flatten
  sshm rollback --from-backup [file]    Restore ~/.ssh/config from a backup (defaults to latest)
  sshm rollback --flatten               Write all managed hosts (ordered by group) directly into ~/.ssh/config
  sshm rollback --list-backups          List available backups in ~/.config/sshm/backups/
`)
}
