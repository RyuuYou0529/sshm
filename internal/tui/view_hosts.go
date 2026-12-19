package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"sshm/internal/model"
	"sshm/internal/store"
)

const (
	fieldAlias = iota
	fieldHostName
	fieldUser
	fieldPort
	fieldIdentityFile
	fieldProxyJump
	fieldGroups
	fieldType
	fieldActive
	fieldCount
)

type hostFormState struct {
	isEdit       bool
	origAlias    string
	focus        int
	inputs       [7]textinput.Model
	hostType     model.HostType
	active       bool
	extraOptions map[string]string
	errMsg       string
}

func (m *Model) filteredHosts() []model.Host {
	var selectedGroup string
	if m.groupFilterIdx > 0 && m.groupFilterIdx-1 < len(m.st.Groups) {
		selectedGroup = m.st.Groups[m.groupFilterIdx-1]
	}
	q := strings.ToLower(strings.TrimSpace(m.filterQuery))

	var out []model.Host
	for _, h := range m.st.Hosts {
		if selectedGroup != "" && !store.HostHasGroup(h, selectedGroup) {
			continue
		}
		if q != "" {
			hay := strings.ToLower(h.Alias + " " + h.HostName + " " + h.User + " " + store.FormatHostGroups(h) + " " + h.ProxyJump)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, h)
	}
	return out
}

func (m *Model) selectedHost() (model.Host, bool) {
	hosts := m.filteredHosts()
	if len(hosts) == 0 || m.hostCursor < 0 || m.hostCursor >= len(hosts) {
		return model.Host{}, false
	}
	return hosts[m.hostCursor], true
}

func (m *Model) updateFilterInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.filterActive = false
		m.filterQuery = ""
		m.filterInput.SetValue("")
		m.filterInput.Blur()
		m.hostCursor = 0
		return m, nil
	case "enter":
		m.filterActive = false
		m.filterInput.Blur()
		m.clampCursors()
		return m, nil
	}
	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.filterQuery = m.filterInput.Value()
	m.hostCursor = 0
	return m, cmd
}

func (m *Model) updateHosts(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "tab":
		if m.hostsFocus == focusGroupsPane {
			m.hostsFocus = focusHostsPane
		} else {
			m.hostsFocus = focusGroupsPane
		}
		return m, nil
	case "left", "h":
		m.hostsFocus = focusGroupsPane
		return m, nil
	case "right", "l":
		m.hostsFocus = focusHostsPane
		return m, nil
	case "/":
		m.hostsFocus = focusHostsPane
		m.filterActive = true
		m.filterInput.SetValue(m.filterQuery)
		m.filterInput.Focus()
		return m, textinput.Blink
	case "a":
		m.openHostForm(false, model.Host{})
		return m, textinput.Blink
	}

	if m.hostsFocus == focusGroupsPane {
		maxIdx := len(m.st.Groups) // 0 = All, 1..len = Groups
		switch msg.String() {
		case "j", "down":
			if m.groupFilterIdx < maxIdx {
				m.groupFilterIdx++
				m.hostCursor = 0
			}
		case "k", "up":
			if m.groupFilterIdx > 0 {
				m.groupFilterIdx--
				m.hostCursor = 0
			}
		case "enter":
			m.hostsFocus = focusHostsPane
		}
		return m, nil
	}

	// Hosts pane focused
	hosts := m.filteredHosts()
	switch msg.String() {
	case "j", "down":
		if m.hostCursor < len(hosts)-1 {
			m.hostCursor++
		}
	case "k", "up":
		if m.hostCursor > 0 {
			m.hostCursor--
		}
	case "enter":
		h, ok := m.selectedHost()
		if !ok {
			return m, nil
		}
		if !h.Active {
			m.setStatus(fmt.Sprintf("Host %q is inactive — press Space to activate before connecting", h.Alias), true)
			return m, nil
		}
		if store.IsPatternAlias(h.Alias) {
			prefix := patternLiteralPrefix(h.Alias)
			m.confirmTarget = h.Alias
			m.promptInput.SetValue(prefix)
			m.promptInput.Placeholder = "e.g. c005"
			m.promptInput.Focus()
			m.promptErr = ""
			m.modal = modalPatternSSH
			return m, textinput.Blink
		}
		return m, m.launchSSH(h.Alias)

	case " ":
		h, ok := m.selectedHost()
		if !ok {
			return m, nil
		}
		active, err := store.ToggleActive(m.st, h.Alias)
		if err != nil {
			m.setStatus(err.Error(), true)
			return m, nil
		}
		if err := m.persistAndRender(); err != nil {
			m.setStatus(err.Error(), true)
			return m, nil
		}
		state := "inactive"
		if active {
			state = "active"
		}
		m.setStatus(fmt.Sprintf("Host %q is now %s", h.Alias, state), false)

	case "t":
		h, ok := m.selectedHost()
		if !ok {
			return m, nil
		}
		newType, err := store.ToggleType(m.st, h.Alias)
		if err != nil {
			m.setStatus(err.Error(), true)
			return m, nil
		}
		if err := m.persistAndRender(); err != nil {
			m.setStatus(err.Error(), true)
			return m, nil
		}
		m.setStatus(fmt.Sprintf("Host %q type set to %s", h.Alias, newType), false)

	case "i":
		h, ok := m.selectedHost()
		if !ok {
			return m, nil
		}
		m.openKeyPicker(h)

	case "g":
		h, ok := m.selectedHost()
		if !ok {
			return m, nil
		}
		m.openHostGroupChecklist(h)

	case "p":
		h, ok := m.selectedHost()
		if !ok {
			return m, nil
		}
		m.openJumpPicker(h)

	case "e":
		h, ok := m.selectedHost()
		if !ok {
			return m, nil
		}
		m.openHostForm(true, h)
		return m, textinput.Blink

	case "d":
		h, ok := m.selectedHost()
		if !ok {
			return m, nil
		}
		m.confirmTarget = h.Alias
		m.modal = modalConfirmDeleteHost
	}

	return m, nil
}

// --- Multi-select Group Checklist for a Single Host ---

func (m *Model) openHostGroupChecklist(h model.Host) {
	var custom []string
	checks := map[string]bool{}
	for _, g := range m.st.Groups {
		if g == model.DefaultGroup {
			continue
		}
		custom = append(custom, g)
		checks[g] = store.HostHasGroup(h, g)
	}
	if len(custom) == 0 {
		m.setStatus("No custom groups yet — press 2 (Groups) then 'a' to create a group", true)
		return
	}
	m.pickerTarget = h.Alias
	m.hostGroupList = custom
	m.hostGroupChecks = checks
	m.hostGroupCursor = 0
	m.modal = modalHostGroupChecklist
}

func (m *Model) updateHostGroupChecklist(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.modal = modalNone
		return m, nil
	case "j", "down":
		if m.hostGroupCursor < len(m.hostGroupList)-1 {
			m.hostGroupCursor++
		}
	case "k", "up":
		if m.hostGroupCursor > 0 {
			m.hostGroupCursor--
		}
	case " ":
		if m.hostGroupCursor >= 0 && m.hostGroupCursor < len(m.hostGroupList) {
			g := m.hostGroupList[m.hostGroupCursor]
			m.hostGroupChecks[g] = !m.hostGroupChecks[g]
		}
	case "enter":
		var chosen []string
		for _, g := range m.hostGroupList {
			if m.hostGroupChecks[g] {
				chosen = append(chosen, g)
			}
		}
		if err := store.SetHostGroups(m.st, m.pickerTarget, chosen); err != nil {
			m.setStatus(err.Error(), true)
		} else if err := m.persistAndRender(); err != nil {
			m.setStatus(err.Error(), true)
		} else {
			label := model.DefaultGroup
			if len(chosen) > 0 {
				label = strings.Join(chosen, ", ")
			}
			m.setStatus(fmt.Sprintf("Updated groups for %q -> %s", m.pickerTarget, label), false)
		}
		m.modal = modalNone
	}
	return m, nil
}

func (m *Model) viewHostGroupChecklist() string {
	counts := store.GroupCounts(m.st)
	lines := []string{
		styleTitle.Render(fmt.Sprintf("Assign Groups for %q", m.pickerTarget)),
		styleMuted.Render("A host can belong to multiple groups. Uncheck all to fall back to \"ungrouped\"."),
		"",
	}
	for i, g := range m.hostGroupList {
		box := "[ ]"
		if m.hostGroupChecks[g] {
			box = "[x]"
		}
		row := fmt.Sprintf("%s %-24s %s", box, g, styleMuted.Render(fmt.Sprintf("(%d host(s))", counts[g])))
		if i == m.hostGroupCursor {
			lines = append(lines, styleSelected.Render("▸ "+row))
		} else {
			lines = append(lines, "  "+row)
		}
	}
	lines = append(lines, "", styleMuted.Render("Space: toggle  Enter: save  Esc: cancel"))
	return strings.Join(lines, "\n")
}

// --- Single-select Pickers (Key, ProxyJump) ---

func (m *Model) openKeyPicker(h model.Host) {
	m.refreshAuxiliary()
	opts := []pickerOption{
		{label: "(none / SSH default)", value: "", desc: "Let OpenSSH use default keys"},
	}
	cursor := 0
	for _, k := range m.sshKeys {
		desc := k.KeyType
		if k.HasPublicKey {
			desc += " (.pub)"
		}
		if k.Comment != "" {
			desc += " " + k.Comment
		}
		opts = append(opts, pickerOption{
			label: k.PrivatePath,
			value: k.PrivatePath,
			desc:  desc,
		})
		if k.PrivatePath == h.IdentityFile {
			cursor = len(opts) - 1
		}
	}
	m.pickerItems = opts
	m.pickerCursor = cursor
	m.pickerTarget = h.Alias
	m.modal = modalKeyPicker
}

func (m *Model) openJumpPicker(h model.Host) {
	opts := []pickerOption{
		{label: "(direct / no jump host)", value: "", desc: "Connect directly"},
	}
	cursor := 0
	for _, other := range m.st.Hosts {
		if other.Alias == h.Alias || store.IsPatternAlias(other.Alias) {
			continue
		}
		state := "active"
		if !other.Active {
			state = "inactive"
		}
		opts = append(opts, pickerOption{
			label: other.Alias,
			value: other.Alias,
			desc:  fmt.Sprintf("%s (%s)", other.HostName, state),
		})
		if other.Alias == h.ProxyJump {
			cursor = len(opts) - 1
		}
	}
	m.pickerItems = opts
	m.pickerCursor = cursor
	m.pickerTarget = h.Alias
	m.modal = modalJumpPicker
}

func (m *Model) updatePicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.modal = modalNone
		return m, nil
	case "j", "down":
		if m.pickerCursor < len(m.pickerItems)-1 {
			m.pickerCursor++
		}
	case "k", "up":
		if m.pickerCursor > 0 {
			m.pickerCursor--
		}
	case "enter":
		if len(m.pickerItems) == 0 {
			m.modal = modalNone
			return m, nil
		}
		picked := m.pickerItems[m.pickerCursor]
		var err error
		switch m.modal {
		case modalKeyPicker:
			err = store.SetHostKey(m.st, m.pickerTarget, picked.value)
		case modalJumpPicker:
			idx := store.FindHostIndexByAlias(m.st, m.pickerTarget)
			if idx >= 0 {
				updated := m.st.Hosts[idx]
				updated.ProxyJump = picked.value
				err = store.UpdateHost(m.st, m.pickerTarget, updated)
			}
		}
		if err != nil {
			m.setStatus(err.Error(), true)
		} else if err := m.persistAndRender(); err != nil {
			m.setStatus(err.Error(), true)
		} else {
			m.setStatus(fmt.Sprintf("Updated %s -> %s", m.pickerTarget, picked.label), false)
		}
		m.modal = modalNone
	}
	return m, nil
}

func (m *Model) viewPicker() string {
	var title string
	switch m.modal {
	case modalKeyPicker:
		title = fmt.Sprintf("Select Local SSH Key for %q", m.pickerTarget)
	case modalJumpPicker:
		title = fmt.Sprintf("Select ProxyJump Host for %q", m.pickerTarget)
	}

	lines := []string{styleTitle.Render(title), ""}
	for i, opt := range m.pickerItems {
		prefix := "  "
		row := fmt.Sprintf("%-28s %s", opt.label, styleMuted.Render(opt.desc))
		if i == m.pickerCursor {
			prefix = "▸ "
			row = styleSelected.Render(prefix + opt.label + "  " + opt.desc)
		} else {
			row = prefix + row
		}
		lines = append(lines, row)
	}
	return strings.Join(lines, "\n")
}

// --- Host Add / Edit Form ---

func (m *Model) openHostForm(isEdit bool, existing model.Host) {
	placeholders := [7]string{
		"e.g. gpu-01",
		"e.g. 10.8.0.12",
		"e.g. ryuuyou",
		"22",
		"~/.ssh/id_ed25519 (optional)",
		"jump-host alias (optional)",
		"comma-separated, e.g. gpu, lab (blank = ungrouped)",
	}
	var inputs [7]textinput.Model
	for i := range inputs {
		ti := textinput.New()
		ti.Placeholder = placeholders[i]
		ti.Width = 44
		ti.CharLimit = 160
		inputs[i] = ti
	}

	form := hostFormState{
		isEdit:   isEdit,
		inputs:   inputs,
		hostType: model.HostTypeLocal,
		active:   true,
	}

	if isEdit {
		form.origAlias = existing.Alias
		form.inputs[fieldAlias].SetValue(existing.Alias)
		form.inputs[fieldHostName].SetValue(existing.HostName)
		form.inputs[fieldUser].SetValue(existing.User)
		if existing.Port > 0 {
			form.inputs[fieldPort].SetValue(strconv.Itoa(existing.Port))
		}
		form.inputs[fieldIdentityFile].SetValue(existing.IdentityFile)
		form.inputs[fieldProxyJump].SetValue(existing.ProxyJump)
		if !(len(existing.Groups) == 1 && existing.Groups[0] == model.DefaultGroup) {
			form.inputs[fieldGroups].SetValue(strings.Join(existing.Groups, ", "))
		}
		form.hostType = existing.Type
		form.active = existing.Active
		form.extraOptions = existing.ExtraOptions
	} else if m.groupFilterIdx > 0 && m.groupFilterIdx-1 < len(m.st.Groups) {
		g := m.st.Groups[m.groupFilterIdx-1]
		if g != model.DefaultGroup {
			form.inputs[fieldGroups].SetValue(g)
		}
	}

	form.inputs[fieldAlias].Focus()
	m.hostForm = form
	m.modal = modalHostForm
}

func (m *Model) updateHostForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := &m.hostForm
	switch msg.String() {
	case "esc":
		m.modal = modalNone
		return m, nil
	case "ctrl+s":
		return m.submitHostForm()
	case "tab", "down":
		m.moveHostFormFocus(1)
		return m, nil
	case "shift+tab", "up":
		m.moveHostFormFocus(-1)
		return m, nil
	case "enter":
		if f.focus == fieldCount-1 {
			return m.submitHostForm()
		}
		m.moveHostFormFocus(1)
		return m, nil
	}

	// Non-text toggle fields
	switch f.focus {
	case fieldType:
		switch msg.String() {
		case "left", "right", "h", "l", " ":
			if f.hostType == model.HostTypeSync {
				f.hostType = model.HostTypeLocal
			} else {
				f.hostType = model.HostTypeSync
			}
		}
		return m, nil
	case fieldActive:
		switch msg.String() {
		case "left", "right", "h", "l", " ":
			f.active = !f.active
		}
		return m, nil
	}

	// Text input fields (0..6)
	if f.focus >= 0 && f.focus < len(f.inputs) {
		var cmd tea.Cmd
		f.inputs[f.focus], cmd = f.inputs[f.focus].Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) moveHostFormFocus(delta int) {
	f := &m.hostForm
	if f.focus >= 0 && f.focus < len(f.inputs) {
		f.inputs[f.focus].Blur()
	}
	f.focus = (f.focus + delta + fieldCount) % fieldCount
	if f.focus >= 0 && f.focus < len(f.inputs) {
		f.inputs[f.focus].Focus()
	}
}

func (m *Model) submitHostForm() (tea.Model, tea.Cmd) {
	f := &m.hostForm
	port := 0
	portStr := strings.TrimSpace(f.inputs[fieldPort].Value())
	if portStr != "" {
		p, err := strconv.Atoi(portStr)
		if err != nil || p < 1 || p > 65535 {
			f.errMsg = "Port must be an integer between 1 and 65535"
			return m, nil
		}
		port = p
	}

	rawGroups := strings.Split(f.inputs[fieldGroups].Value(), ",")
	groups := store.NormalizeHostGroups(rawGroups)

	host := model.Host{
		Alias:        strings.TrimSpace(f.inputs[fieldAlias].Value()),
		HostName:     strings.TrimSpace(f.inputs[fieldHostName].Value()),
		User:         strings.TrimSpace(f.inputs[fieldUser].Value()),
		Port:         port,
		IdentityFile: strings.TrimSpace(f.inputs[fieldIdentityFile].Value()),
		ProxyJump:    strings.TrimSpace(f.inputs[fieldProxyJump].Value()),
		Groups:       groups,
		Type:         f.hostType,
		Active:       f.active,
		ExtraOptions: f.extraOptions,
	}

	var err error
	if f.isEdit {
		err = store.UpdateHost(m.st, f.origAlias, host)
	} else {
		err = store.AddHost(m.st, host)
	}
	if err != nil {
		f.errMsg = err.Error()
		return m, nil
	}

	if err := m.persistAndRender(); err != nil {
		f.errMsg = err.Error()
		return m, nil
	}

	action := "Added"
	if f.isEdit {
		action = "Updated"
	}
	m.setStatus(fmt.Sprintf("%s host %q", action, host.Alias), false)
	m.modal = modalNone
	return m, nil
}

func (m *Model) viewHostForm() string {
	f := &m.hostForm
	title := "Add New Host"
	if f.isEdit {
		title = fmt.Sprintf("Edit Host %q", f.origAlias)
	}

	labels := [fieldCount]string{
		"Alias",
		"HostName/IP",
		"User",
		"Port",
		"IdentityFile",
		"ProxyJump",
		"Groups",
		"Type",
		"Active",
	}

	lines := []string{styleTitle.Render(title), ""}
	for i := 0; i < fieldCount; i++ {
		lbl := styleLabel.Render(labels[i] + ":")
		var val string
		switch i {
		case fieldType:
			val = fmt.Sprintf("◀ %s ▶", f.hostType)
		case fieldActive:
			state := "false (inactive)"
			if f.active {
				state = "true (active)"
			}
			val = fmt.Sprintf("◀ %s ▶", state)
		default:
			val = f.inputs[i].View()
		}

		prefix := "  "
		if i == f.focus {
			prefix = "▸ "
			if i >= fieldType {
				val = styleSelected.Render(" " + val + " ")
			}
		}
		lines = append(lines, prefix+lbl+" "+val)
	}

	if f.errMsg != "" {
		lines = append(lines, "", styleError.Render(f.errMsg))
	}
	lines = append(lines, "", styleMuted.Render("Tip: Ctrl+S saves from any field; use 'g'/'i'/'p' in Hosts list for pickers."))
	return strings.Join(lines, "\n")
}

func (m *Model) updateConfirmDeleteHost(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y", "enter":
		if err := store.DeleteHost(m.st, m.confirmTarget); err != nil {
			m.setStatus(err.Error(), true)
		} else if err := m.persistAndRender(); err != nil {
			m.setStatus(err.Error(), true)
		} else {
			m.setStatus(fmt.Sprintf("Deleted host %q", m.confirmTarget), false)
		}
		m.modal = modalNone
	case "n", "N", "esc":
		m.modal = modalNone
	}
	return m, nil
}

func (m *Model) updatePatternSSH(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.promptInput.Blur()
		m.modal = modalNone
		return m, nil
	case "enter":
		target := strings.TrimSpace(m.promptInput.Value())
		if target == "" || strings.ContainsAny(target, " \t*?") {
			m.promptErr = "Enter a concrete target hostname (no whitespace or wildcards)"
			return m, nil
		}
		m.promptInput.Blur()
		m.modal = modalNone
		return m, m.launchSSH(target)
	}
	var cmd tea.Cmd
	m.promptInput, cmd = m.promptInput.Update(msg)
	return m, cmd
}

func patternLiteralPrefix(alias string) string {
	first := strings.Fields(alias)
	if len(first) == 0 {
		return ""
	}
	token := first[0]
	if idx := strings.IndexAny(token, "*?!"); idx >= 0 {
		return token[:idx]
	}
	return token
}

// --- Hosts Browse View ---

func (m *Model) viewHosts(width, height int) string {
	leftW := 24
	if width < 80 {
		leftW = 20
	}
	rightW := width - leftW
	if rightW < 36 {
		rightW = 36
	}

	detailH := 9
	if height < 20 {
		detailH = 7
	}
	listH := height - detailH
	if listH < 6 {
		listH = 6
	}

	leftPane := m.renderGroupsSidebar(leftW-2, height-2)
	hostListPane := m.renderHostListPane(rightW-2, listH-2)
	detailPane := m.renderHostDetailPane(rightW-2, detailH-2)

	rightCol := lipgloss.JoinVertical(lipgloss.Left, hostListPane, detailPane)
	return lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightCol)
}

func (m *Model) renderGroupsSidebar(innerW, innerH int) string {
	counts := store.GroupCounts(m.st)
	lines := []string{styleTitle.Render("GROUPS"), ""}

	allRow := fmt.Sprintf("All (%d)", len(m.st.Hosts))
	if m.groupFilterIdx == 0 {
		lines = append(lines, styleSelected.Width(innerW-2).Render("▸ "+allRow))
	} else {
		lines = append(lines, "  "+allRow)
	}

	for i, g := range m.st.Groups {
		row := fmt.Sprintf("%s (%d)", g, counts[g])
		if m.groupFilterIdx == i+1 {
			lines = append(lines, styleSelected.Width(innerW-2).Render("▸ "+row))
		} else {
			lines = append(lines, "  "+row)
		}
	}

	pane := stylePane
	if m.hostsFocus == focusGroupsPane {
		pane = stylePaneFocused
	}
	return pane.Width(innerW).Height(innerH).Render(strings.Join(lines, "\n"))
}

func (m *Model) renderHostListPane(innerW, innerH int) string {
	groupLabel := "All"
	if m.groupFilterIdx > 0 && m.groupFilterIdx-1 < len(m.st.Groups) {
		groupLabel = m.st.Groups[m.groupFilterIdx-1]
	}

	header := styleTitle.Render(fmt.Sprintf("HOSTS (%s)", groupLabel))
	if m.filterActive {
		header += "  " + m.filterInput.View()
	} else if m.filterQuery != "" {
		header += "  " + styleWarn.Render(fmt.Sprintf("[filter: %s]", m.filterQuery))
	}

	hosts := m.filteredHosts()
	lines := []string{header, ""}
	if len(hosts) == 0 {
		lines = append(lines, styleMuted.Render("  No hosts match. Press 'a' to add a host or switch to [5] Config to init."))
	} else {
		visibleRows := innerH - 3
		if visibleRows < 1 {
			visibleRows = 1
		}
		start := 0
		if m.hostCursor >= visibleRows {
			start = m.hostCursor - visibleRows + 1
		}
		end := start + visibleRows
		if end > len(hosts) {
			end = len(hosts)
		}

		for i := start; i < end; i++ {
			h := hosts[i]
			dot := styleActiveDot.Render("●")
			if !h.Active {
				dot = styleInactiveDot.Render("○")
			}
			typeBadge := styleLocalBadge.Render("[local]")
			if h.Type == model.HostTypeSync {
				typeBadge = styleSyncBadge.Render("[sync] ")
			}

			var notes []string
			if store.IsPatternAlias(h.Alias) {
				notes = append(notes, styleWarn.Render("[pattern]"))
			}
			if h.ProxyJump != "" {
				if warn := store.JumpWarning(m.st, h); warn != "" {
					notes = append(notes, styleWarn.Render("⚠ "+warn))
				} else {
					notes = append(notes, styleMuted.Render("via "+h.ProxyJump))
				}
			}
			if h.IdentityFile != "" && !m.scanner.HostKeyExists(h.IdentityFile) {
				notes = append(notes, styleWarn.Render("⚠ key missing"))
			}

			rowText := fmt.Sprintf("%s %-16s %-16s %s %s",
				dot,
				truncate(h.Alias, 16),
				truncate(h.HostName, 16),
				typeBadge,
				strings.Join(notes, " "),
			)
			if i == m.hostCursor {
				lines = append(lines, styleSelected.Width(innerW-2).Render("▸ "+rowText))
			} else {
				lines = append(lines, "  "+rowText)
			}
		}
	}

	pane := stylePane
	if m.hostsFocus == focusHostsPane {
		pane = stylePaneFocused
	}
	return pane.Width(innerW).Height(innerH).Render(strings.Join(lines, "\n"))
}

func (m *Model) renderHostDetailPane(innerW, innerH int) string {
	h, ok := m.selectedHost()
	if !ok {
		return stylePane.Width(innerW).Height(innerH).Render(styleMuted.Render("No host selected."))
	}

	port := h.Port
	if port == 0 {
		port = model.DefaultPort
	}
	keyText := "(SSH default)"
	if h.IdentityFile != "" {
		if m.scanner.HostKeyExists(h.IdentityFile) {
			keyText = h.IdentityFile + " " + styleSuccess.Render("(exists)")
		} else {
			keyText = h.IdentityFile + " " + styleWarn.Render("(missing locally — press 'i' to pick)")
		}
	}

	jumpText := "(direct)"
	if h.ProxyJump != "" {
		if warn := store.JumpWarning(m.st, h); warn != "" {
			jumpText = h.ProxyJump + " " + styleWarn.Render("⚠ "+warn)
		} else {
			jumpText = h.ProxyJump
		}
	}

	status := styleSuccess.Render("active")
	if !h.Active {
		status = styleMuted.Render("inactive (excluded from sshm.conf)")
	}

	lines := []string{
		styleTitle.Render("DETAIL: " + h.Alias),
		fmt.Sprintf("%s %s:%d    %s %s",
			styleLabel.Render("Address:"), h.HostName, port,
			styleMuted.Render("User:"), emptyDash(h.User)),
		fmt.Sprintf("%s %s", styleLabel.Render("IdentityFile:"), keyText),
		fmt.Sprintf("%s %s    %s %s    %s %s",
			styleLabel.Render("ProxyJump:"), jumpText,
			styleMuted.Render("Groups:"), store.FormatHostGroups(h),
			styleMuted.Render("Type:"), h.Type),
		fmt.Sprintf("%s %s", styleLabel.Render("Status:"), status),
	}

	if len(h.ExtraOptions) > 0 {
		keys := make([]string, 0, len(h.ExtraOptions))
		for k := range h.ExtraOptions {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s=%s", k, h.ExtraOptions[k]))
		}
		lines = append(lines, fmt.Sprintf("%s %s", styleLabel.Render("Extra:"), styleMuted.Render(strings.Join(parts, ", "))))
	}

	return stylePane.Width(innerW).Height(innerH).Render(strings.Join(lines, "\n"))
}

func truncate(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return string(r[:maxLen])
	}
	return string(r[:maxLen-1]) + "…"
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
