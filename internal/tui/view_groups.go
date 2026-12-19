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
	numGroups := len(m.st.Groups)
	totalRows := numGroups + 2 // groups + "sync" + "local"

	switch msg.String() {
	case "j", "down":
		if m.groupCursor < totalRows-1 {
			m.groupCursor++
		}
	case "k", "up":
		if m.groupCursor > 0 {
			m.groupCursor--
		}
	case "enter":
		if m.groupCursor < numGroups {
			g := m.st.Groups[m.groupCursor]
			if g == model.DefaultGroup {
				m.groupFilterIdx = m.groupCursor + 1
				m.hostCursor = 0
				m.activeModule = ModuleHosts
				m.hostsFocus = focusHostsPane
				m.setStatus(`"ungrouped" automatically contains hosts without custom groups`, false)
				return m, nil
			}
			m.openGroupMemberChecklist(g)
			return m, nil
		}
		if m.groupCursor == numGroups {
			m.openTypeMemberChecklist(model.HostTypeSync)
			return m, nil
		}
		m.openTypeMemberChecklist(model.HostTypeLocal)
		return m, nil

	case "v":
		if m.groupCursor < numGroups {
			m.groupFilterIdx = m.groupCursor + 1
			m.hostCursor = 0
			m.activeModule = ModuleHosts
			m.hostsFocus = focusHostsPane
		} else {
			m.groupFilterIdx = 0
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
		if m.groupCursor >= numGroups {
			m.setStatus("Built-in host types cannot be renamed", true)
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
		if m.groupCursor >= numGroups {
			m.setStatus("Built-in host types cannot be deleted", true)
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

// --- Batch Member Checklist (enter a Group or Type to include/exclude hosts) ---

func (m *Model) openGroupMemberChecklist(group string) {
	if len(m.st.Hosts) == 0 {
		m.setStatus("No hosts available to assign yet", true)
		return
	}
	sel := make(map[string]bool, len(m.st.Hosts))
	for _, h := range m.st.Hosts {
		sel[h.Alias] = store.HostHasGroup(h, group)
	}
	m.memberKind = memberTargetGroup
	m.memberGroupName = group
	m.memberSelected = sel
	m.memberCursor = 0
	m.memberFilterActive = false
	m.memberFilterQuery = ""
	m.memberFilterInput.SetValue("")
	m.memberFilterInput.Blur()
	m.modal = modalMemberChecklist
}

func (m *Model) openTypeMemberChecklist(targetType model.HostType) {
	if len(m.st.Hosts) == 0 {
		m.setStatus("No hosts available to assign yet", true)
		return
	}
	sel := make(map[string]bool, len(m.st.Hosts))
	for _, h := range m.st.Hosts {
		sel[h.Alias] = h.Type == targetType
	}
	m.memberKind = memberTargetType
	m.memberHostType = targetType
	m.memberSelected = sel
	m.memberCursor = 0
	m.memberFilterActive = false
	m.memberFilterQuery = ""
	m.memberFilterInput.SetValue("")
	m.memberFilterInput.Blur()
	m.modal = modalMemberChecklist
}

func (m *Model) filteredMemberHosts() []model.Host {
	q := strings.ToLower(strings.TrimSpace(m.memberFilterQuery))
	if q == "" {
		return m.st.Hosts
	}
	var out []model.Host
	for _, h := range m.st.Hosts {
		hay := strings.ToLower(h.Alias + " " + h.HostName + " " + h.User + " " + store.FormatHostGroups(h) + " " + string(h.Type))
		if strings.Contains(hay, q) {
			out = append(out, h)
		}
	}
	return out
}

func (m *Model) updateMemberChecklist(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.memberFilterActive {
		switch msg.String() {
		case "esc":
			m.memberFilterActive = false
			m.memberFilterQuery = ""
			m.memberFilterInput.SetValue("")
			m.memberFilterInput.Blur()
			m.memberCursor = 0
			return m, nil
		case "enter":
			m.memberFilterActive = false
			m.memberFilterInput.Blur()
			m.memberCursor = 0
			return m, nil
		}
		var cmd tea.Cmd
		m.memberFilterInput, cmd = m.memberFilterInput.Update(msg)
		m.memberFilterQuery = m.memberFilterInput.Value()
		m.memberCursor = 0
		return m, cmd
	}

	visible := m.filteredMemberHosts()
	switch msg.String() {
	case "esc":
		m.modal = modalNone
		return m, nil
	case "/":
		m.memberFilterActive = true
		m.memberFilterInput.SetValue(m.memberFilterQuery)
		m.memberFilterInput.Focus()
		return m, textinput.Blink
	case "j", "down":
		if m.memberCursor < len(visible)-1 {
			m.memberCursor++
		}
	case "k", "up":
		if m.memberCursor > 0 {
			m.memberCursor--
		}
	case " ":
		if len(visible) > 0 && m.memberCursor < len(visible) {
			alias := visible[m.memberCursor].Alias
			m.memberSelected[alias] = !m.memberSelected[alias]
		}
	case "a":
		if len(visible) == 0 {
			return m, nil
		}
		allChecked := true
		for _, h := range visible {
			if !m.memberSelected[h.Alias] {
				allChecked = false
				break
			}
		}
		for _, h := range visible {
			m.memberSelected[h.Alias] = !allChecked
		}
	case "enter", "ctrl+s":
		var (
			added   int
			removed int
			err     error
			label   string
		)
		if m.memberKind == memberTargetGroup {
			added, removed, err = store.SetGroupMembers(m.st, m.memberGroupName, m.memberSelected)
			label = fmt.Sprintf("group %q", m.memberGroupName)
		} else {
			added, removed, err = store.SetTypeMembers(m.st, m.memberHostType, m.memberSelected)
			label = fmt.Sprintf("type %q", m.memberHostType)
		}
		if err != nil {
			m.setStatus(err.Error(), true)
			return m, nil
		}
		if err := m.persistAndRender(); err != nil {
			m.setStatus(err.Error(), true)
			return m, nil
		}
		m.setStatus(fmt.Sprintf("Updated %s: +%d added, -%d removed", label, added, removed), false)
		m.modal = modalNone
	}
	return m, nil
}

func (m *Model) viewMemberChecklist(maxW, maxH int) string {
	selectedCount := 0
	for _, h := range m.st.Hosts {
		if m.memberSelected[h.Alias] {
			selectedCount++
		}
	}

	var title, subtitle string
	if m.memberKind == memberTargetGroup {
		title = fmt.Sprintf("Manage Members — Group %q (%d/%d selected)", m.memberGroupName, selectedCount, len(m.st.Hosts))
		subtitle = "Check hosts to include in this group; uncheck to remove from this group."
	} else {
		other := model.HostTypeLocal
		if m.memberHostType == model.HostTypeLocal {
			other = model.HostTypeSync
		}
		title = fmt.Sprintf("Manage Members — Type %q (%d/%d selected)", m.memberHostType, selectedCount, len(m.st.Hosts))
		subtitle = fmt.Sprintf("Checked hosts become %q; unchecked hosts become %q.", m.memberHostType, other)
	}

	lines := []string{
		styleTitle.Render(title),
		styleMuted.Render(subtitle),
	}
	if m.memberFilterActive {
		lines = append(lines, "Filter: "+m.memberFilterInput.View())
	} else if m.memberFilterQuery != "" {
		lines = append(lines, styleWarn.Render(fmt.Sprintf("Filter: %s (press / to edit)", m.memberFilterQuery)))
	}
	lines = append(lines, "")

	visible := m.filteredMemberHosts()
	if len(visible) == 0 {
		lines = append(lines, styleMuted.Render("  No hosts match current filter."))
	} else {
		rows := maxH - 7
		if rows < 5 {
			rows = 5
		}
		start := 0
		if m.memberCursor >= rows {
			start = m.memberCursor - rows + 1
		}
		end := start + rows
		if end > len(visible) {
			end = len(visible)
		}

		for i := start; i < end; i++ {
			h := visible[i]
			box := "[ ]"
			if m.memberSelected[h.Alias] {
				box = "[x]"
			}
			typeBadge := styleLocalBadge.Render("[local]")
			if h.Type == model.HostTypeSync {
				typeBadge = styleSyncBadge.Render("[sync] ")
			}
			row := fmt.Sprintf("%s %-16s %-16s %s %s",
				box,
				truncate(h.Alias, 16),
				truncate(h.HostName, 16),
				typeBadge,
				styleMuted.Render("groups: "+truncate(store.FormatHostGroups(h), 24)),
			)
			if i == m.memberCursor {
				lines = append(lines, styleSelected.Render("▸ "+row))
			} else {
				lines = append(lines, "  "+row)
			}
		}
	}

	lines = append(lines, "", styleMuted.Render("Space: toggle  a: toggle visible  /: filter  Enter/Ctrl+S: save  Esc: cancel"))
	return strings.Join(lines, "\n")
}

// --- Group Create / Rename / Delete Modals ---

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
			m.setStatus(fmt.Sprintf("Created group %q — press Enter on it to add hosts", val), false)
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
			m.setStatus(fmt.Sprintf("Deleted group %q", m.confirmTarget), false)
		}
		m.modal = modalNone
	case "n", "N", "esc":
		m.modal = modalNone
	}
	return m, nil
}

func (m *Model) viewGroups(width, height int) string {
	counts := store.GroupCounts(m.st)
	syncCount, localCount := store.TypeCounts(m.st)
	numGroups := len(m.st.Groups)

	lines := []string{
		styleTitle.Render("GROUPS & TYPES (BATCH MEMBERSHIP)"),
		styleMuted.Render("Press Enter on any custom Group or Type below to batch-check which hosts belong to it."),
		"",
		styleTitle.Render("GROUPS"),
	}

	for i, g := range m.st.Groups {
		note := styleMuted.Render("  (Enter: manage members, v: view hosts)")
		if g == model.DefaultGroup {
			note = styleMuted.Render("  (auto fallback for hosts without custom groups)")
		}
		row := fmt.Sprintf("%-22s %3d host(s)%s", g, counts[g], note)
		if i == m.groupCursor {
			lines = append(lines, styleSelected.Width(width-6).Render("▸ "+row))
		} else {
			lines = append(lines, "  "+row)
		}
	}

	lines = append(lines, "", styleTitle.Render("TYPES"))

	typeRows := []struct {
		name  string
		count int
		desc  string
	}{
		{"sync", syncCount, "exported on `sshm export` (Enter: batch select)"},
		{"local", localCount, "kept on this machine only (Enter: batch select)"},
	}
	for offset, tr := range typeRows {
		rowIdx := numGroups + offset
		row := fmt.Sprintf("%-22s %3d host(s)  %s", tr.name, tr.count, styleMuted.Render("("+tr.desc+")"))
		if rowIdx == m.groupCursor {
			lines = append(lines, styleSelected.Width(width-6).Render("▸ "+row))
		} else {
			lines = append(lines, "  "+row)
		}
	}

	return stylePaneFocused.Width(width - 2).Height(height - 2).Render(strings.Join(lines, "\n"))
}
