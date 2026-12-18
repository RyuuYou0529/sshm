package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"sshm/internal/model"
	"sshm/internal/sshconfig"
	"sshm/internal/store"
)

func (m *Model) updateConfig(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "j", "down":
		if m.backupCursor < len(m.backups)-1 {
			m.backupCursor++
		}
	case "k", "up":
		if m.backupCursor > 0 {
			m.backupCursor--
		}
	case "i":
		m.modal = modalConfirmInit
	case "r":
		if err := sshconfig.WriteManaged(m.paths, m.st); err != nil {
			m.setStatus(err.Error(), true)
		} else {
			m.setStatus("Re-rendered "+m.paths.ManagedConfig, false)
		}
	case "b":
		if len(m.backups) == 0 {
			m.setStatus("No backups found in "+m.paths.BackupDir, true)
			return m, nil
		}
		m.confirmTarget = m.backups[m.backupCursor].Name
		m.modal = modalConfirmRollbackBackup
	case "f":
		m.modal = modalConfirmRollbackFlatten
	}
	return m, nil
}

func (m *Model) updateConfigConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "n", "N", "esc":
		m.modal = modalNone
		return m, nil
	case "y", "Y", "enter":
		switch m.modal {
		case modalConfirmInit:
			res, err := sshconfig.Init(m.paths)
			if err != nil {
				m.setStatus(err.Error(), true)
			} else {
				if st, loadErr := store.Load(m.paths.StoreFile); loadErr == nil {
					m.st = st
				}
				m.refreshAuxiliary()
				m.setStatus(fmt.Sprintf("Initialized! Imported %d host(s); backup saved.", res.ImportedHosts), false)
			}

		case modalConfirmRollbackBackup:
			restored, err := sshconfig.RollbackFromBackup(m.paths, m.confirmTarget)
			if err != nil {
				m.setStatus(err.Error(), true)
			} else {
				m.refreshAuxiliary()
				m.setStatus("Rolled back ~/.ssh/config from "+restored, false)
			}

		case modalConfirmRollbackFlatten:
			if err := sshconfig.RollbackFlatten(m.paths, m.st); err != nil {
				m.setStatus(err.Error(), true)
			} else {
				m.refreshAuxiliary()
				m.setStatus("Flattened all managed hosts into ~/.ssh/config and exited sshm management.", false)
			}
		}
		m.modal = modalNone
	}
	return m, nil
}

func (m *Model) viewConfig(width, height int) string {
	managedState := styleWarn.Render("unmanaged (press 'i' to init)")
	if sshconfig.IsManagedConfig(m.paths.SSHConfigFile) {
		managedState = styleSuccess.Render("managed via Include ~/.ssh/config.d/sshm.conf")
	}

	activeCount := 0
	syncCount := 0
	for _, h := range m.st.Hosts {
		if h.Active {
			activeCount++
		}
		if h.Type == model.HostTypeSync {
			syncCount++
		}
	}

	lines := []string{
		styleTitle.Render("CONFIG, INIT & ROLLBACK"),
		"",
		fmt.Sprintf("%s %s", styleLabel.Render("SSH Config:"), m.paths.SSHConfigFile+"  ("+managedState+")"),
		fmt.Sprintf("%s %s", styleLabel.Render("Managed File:"), m.paths.ManagedConfig),
		fmt.Sprintf("%s %s", styleLabel.Render("Store File:"), m.paths.StoreFile),
		fmt.Sprintf("%s %d total, %d active, %d sync, %d group(s)",
			styleLabel.Render("Inventory:"), len(m.st.Hosts), activeCount, syncCount, len(m.st.Groups)),
		"",
		styleTitle.Render("Actions"),
		fmt.Sprintf("  %s Initialize from ~/.ssh/config (backup + import as local/ungrouped)", styleKeyHint.Render("[i]")),
		fmt.Sprintf("  %s Re-render ~/.ssh/config.d/sshm.conf now", styleKeyHint.Render("[r]")),
		fmt.Sprintf("  %s Rollback Option 1 — Restore selected backup into ~/.ssh/config", styleKeyHint.Render("[b]")),
		fmt.Sprintf("  %s Rollback Option 2 — Flatten managed hosts (by group) into ~/.ssh/config & exit sshm", styleKeyHint.Render("[f]")),
		"",
		styleTitle.Render(fmt.Sprintf("Saved Backups (%s)", m.paths.BackupDir)),
	}

	if len(m.backups) == 0 {
		lines = append(lines, styleMuted.Render("  No backups yet."))
	} else {
		for i, b := range m.backups {
			row := fmt.Sprintf("%-34s  %s  (%d bytes)", b.Name, b.CreatedAt.Format("2006-01-02 15:04:05"), b.SizeBytes)
			if i == m.backupCursor {
				lines = append(lines, styleSelected.Width(width-6).Render("▸ "+row))
			} else {
				lines = append(lines, "  "+row)
			}
		}
	}

	return stylePaneFocused.Width(width - 2).Height(height - 2).Render(strings.Join(lines, "\n"))
}
