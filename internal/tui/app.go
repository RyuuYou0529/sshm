package tui

import "fmt"

// Module identifies one of the top-level TUI navigation tabs.
type Module int

const (
	ModuleHosts Module = iota
	ModuleGroups
	ModuleKeys
	ModuleSync
	ModuleConfig
)

// Run starts the interactive Bubble Tea TUI.
func Run() error {
	return fmt.Errorf("TUI is not implemented yet")
}
