package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"sshm/internal/model"
	"sshm/internal/store"
)

func (m *Model) updateGroups(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "j", "down":
		if m.groupCursor < len(m.st.Groups)-1 {
			m.groupCursor++
		}
	case "k", "up":
		if m.groupCursor > 0 {
			m.groupCursor--
		}
	case "enter":
		if m.groupCursor >= 0 && m.groupCursor < len(m.st.Groups) {
			m.groupFilterIdx = m.groupCursor + 1
			m.hostCursor = 0
			m.activeModule = ModuleHosts
			m.hostsFocus = focusHostsPane
		}
	case "a":
		m.promptInput.SetValue("")
		m.promptInput.Placeholder = "e.g. gpu, dev, macos"
		m.promptInput.Focus()
		m.promptErr = ""
		m.modal = modalGroupAdd
		return m, textinput.Blink
	case "r":
		if m.groupCursor < 0 || m.groupCursor >= len(m.st.Groups) {
			return m, nil
		}
		g := m.st.Groups[m.groupCursor]
		if g == model.DefaultGroup {
			m.setStatus(fmt.Sprintf("Default group %q cannot be renamed", model.DefaultGroup), true)
			return m, nil
		}
		m.confirmTarget = g
		m.promptInput.SetValue(g)
		m.promptInput.Placeholder = "new group name"
		m.promptInput.Focus()
		m.promptErr = ""
		m.modal = modalGroupRename
		return m, textinput.Blink
	case "d":
		if m.groupCursor < 0 || m.groupCursor >= len(m.st.Groups) {
			return m, nil
		}
		g := m.st.Groups[m.groupCursor]
		if g == model.DefaultGroup {
			m.setStatus(fmt.Sprintf("Default group %q cannot be deleted", model.DefaultGroup), true)
			return m, nil
		}
		m.confirmTarget = g
		m.modal = modalConfirmDeleteGroup
	}
	return m, nil
}

func (m *Model) updateGroupPrompt(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.promptInput.Blur()
		m.modal = modalNone
		return m, nil
	case "enter":
		val := strings.TrimSpace(m.promptInput.Value())
		var err error
		if m.modal == modalGroupAdd {
			err = store.AddGroup(m.st, val)
		} else {
			err = store.RenameGroup(m.st, m.confirmTarget, val)
		}
		if err != nil {
			m.promptErr = err.Error()
			return m, nil
		}
		if err := m.persistAndRender(); err != nil {
			m.promptErr = err.Error()
			return m, nil
		}
		if m.modal == modalGroupAdd {
			m.setStatus(fmt.Sprintf("Created group %q", val), false)
		} else {
			m.setStatus(fmt.Sprintf("Renamed group %q -> %q", m.confirmTarget, val), false)
		}
		m.promptInput.Blur()
		m.modal = modalNone
		return m, nil
	}

	var cmd tea.Cmd
	m.promptInput, cmd = m.promptInput.Update(msg)
	return m, cmd
}

func (m *Model) updateConfirmDeleteGroup(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y", "enter":
		if err := store.DeleteGroup(m.st, m.confirmTarget); err != nil {
			m.setStatus(err.Error(), true)
		} else if err := m.persistAndRender(); err != nil {
			m.setStatus(err.Error(), true)
		} else {
			m.setStatus(fmt.Sprintf("Deleted group %q (hosts moved to %q)", m.confirmTarget, model.DefaultGroup), false)
		}
		m.modal = modalNone
	case "n", "N", "esc":
		m.modal = modalNone
	}
	return m, nil
}

func (m *Model) viewGroups(width, height int) string {
	counts := store.GroupCounts(m.st)
	lines := []string{
		styleTitle.Render("GROUPS MANAGEMENT"),
		styleMuted.Render("Browse groups below. Press 'a' to create, 'r' to rename, 'd' to delete, Enter to view hosts."),
		"",
	}

	for i, g := range m.st.Groups {
		note := ""
		if g == model.DefaultGroup {
			note = styleMuted.Render("  (default, locked)")
		}
		row := fmt.Sprintf("%-24s %3d host(s)%s", g, counts[g], note)
		if i == m.groupCursor {
			lines = append(lines, styleSelected.Width(width-6).Render("▸ "+row))
		} else {
			lines = append(lines, "  "+row)
		}
	}

	return stylePaneFocused.Width(width - 2).Height(height - 2).Render(strings.Join(lines, "\n"))
}
