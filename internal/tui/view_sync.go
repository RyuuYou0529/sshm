package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"sshm/internal/model"
	"sshm/internal/store"
	"sshm/internal/transfer"
)

func (m *Model) updateSync(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "j", "down":
		if m.syncMenuCursor < 1 {
			m.syncMenuCursor++
		}
	case "k", "up":
		if m.syncMenuCursor > 0 {
			m.syncMenuCursor--
		}
	case "e":
		return m.openExportPrompt()
	case "i":
		return m.openImportPathPrompt()
	case "enter":
		if m.syncMenuCursor == 0 {
			return m.openExportPrompt()
		}
		return m.openImportPathPrompt()
	}
	return m, nil
}

func (m *Model) openExportPrompt() (tea.Model, tea.Cmd) {
	bundle := transfer.BuildExportBundle(m.st)
	if len(bundle.Hosts) == 0 {
		m.setStatus("No hosts marked as \"sync\" to export (press 't' on hosts in [1] Hosts).", true)
		return m, nil
	}
	defaultFile := fmt.Sprintf("sshm-export-%s.json", time.Now().Format("20060102"))
	m.promptInput.SetValue(defaultFile)
	m.promptInput.Placeholder = "output path (.json)"
	m.promptInput.Focus()
	m.promptErr = ""
	m.modal = modalExportPath
	return m, textinput.Blink
}

func (m *Model) openImportPathPrompt() (tea.Model, tea.Cmd) {
	m.promptInput.SetValue("")
	m.promptInput.Placeholder = "e.g. ./sshm-export-20261218.json"
	m.promptInput.Focus()
	m.promptErr = ""
	m.modal = modalImportPath
	return m, textinput.Blink
}

func (m *Model) updateExportPath(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.promptInput.Blur()
		m.modal = modalNone
		return m, nil
	case "enter":
		outPath := strings.TrimSpace(m.promptInput.Value())
		if outPath == "" {
			m.promptErr = "Output path cannot be empty"
			return m, nil
		}
		outPath = m.expandUserPath(outPath)
		bundle, err := transfer.ExportToFile(m.st, outPath)
		if err != nil {
			m.promptErr = err.Error()
			return m, nil
		}
		m.promptInput.Blur()
		m.modal = modalNone
		m.setStatus(fmt.Sprintf("Exported %d sync host(s) to %s", len(bundle.Hosts), outPath), false)
		return m, nil
	}
	var cmd tea.Cmd
	m.promptInput, cmd = m.promptInput.Update(msg)
	return m, cmd
}

func (m *Model) updateImportPath(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.promptInput.Blur()
		m.modal = modalNone
		return m, nil
	case "enter":
		inPath := strings.TrimSpace(m.promptInput.Value())
		if inPath == "" {
			m.promptErr = "File path cannot be empty"
			return m, nil
		}
		inPath = m.expandUserPath(inPath)
		if err := m.startImportWizard(inPath); err != nil {
			m.promptErr = err.Error()
			return m, nil
		}
		m.promptInput.Blur()
		return m, nil
	}
	var cmd tea.Cmd
	m.promptInput, cmd = m.promptInput.Update(msg)
	return m, cmd
}

func (m *Model) expandUserPath(p string) string {
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(m.paths.HomeDir, p[2:])
	}
	return p
}

func (m *Model) startImportWizard(filePath string) error {
	bundle, err := transfer.LoadExportFile(filePath)
	if err != nil {
		return err
	}
	if len(bundle.Hosts) == 0 {
		return fmt.Errorf("export file %s contains 0 hosts", filePath)
	}
	m.importPath = filePath
	m.importBundle = bundle
	m.importSelected = make(map[int]bool, len(bundle.Hosts))
	for i := range bundle.Hosts {
		m.importSelected[i] = true // Default all checked; user can uncheck unwanted hosts
	}
	m.importCursor = 0
	m.importSummary = transfer.ImportSummary{}
	m.importKeepBothMode = false
	m.importAliasQueue = nil
	m.modal = modalImportSelect
	return nil
}

// --- Import Step 1: Multi-select hosts to import ---

func (m *Model) updateImportSelect(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	n := len(m.importBundle.Hosts)
	switch msg.String() {
	case "esc":
		m.modal = modalNone
		return m, nil
	case "j", "down":
		if m.importCursor < n-1 {
			m.importCursor++
		}
	case "k", "up":
		if m.importCursor > 0 {
			m.importCursor--
		}
	case " ":
		m.importSelected[m.importCursor] = !m.importSelected[m.importCursor]
	case "a":
		allSelected := true
		for i := 0; i < n; i++ {
			if !m.importSelected[i] {
				allSelected = false
				break
			}
		}
		for i := 0; i < n; i++ {
			m.importSelected[i] = !allSelected
		}
	case "enter":
		var selected []model.ExportHost
		for i, h := range m.importBundle.Hosts {
			if m.importSelected[i] {
				selected = append(selected, h)
			}
		}
		if len(selected) == 0 {
			m.setStatus("Select at least one host to import (Space to toggle)", true)
			return m, nil
		}

		nonConf, conf := transfer.SplitByIPConflict(m.st, selected)
		m.importNonConflict = nonConf
		m.importConflicts = conf
		m.importConflictIdx = 0
		m.importSummary = transfer.ImportSummary{}
		m.importAliasQueue = nil

		// Import non-conflicting hosts right away (queueing any rare alias-only collisions).
		for _, h := range m.importNonConflict {
			if store.FindHostIndexByAlias(m.st, h.Alias) >= 0 {
				m.importAliasQueue = append(m.importAliasQueue, h)
				continue
			}
			if err := transfer.ApplyNonConflict(m.st, h, ""); err == nil {
				m.importSummary.Added++
			}
		}

		return m.advanceImportWizard()
	}
	return m, nil
}

func (m *Model) advanceImportWizard() (tea.Model, tea.Cmd) {
	if m.importConflictIdx < len(m.importConflicts) {
		m.importKeepBothMode = false
		m.promptErr = ""
		m.modal = modalImportConflict
		return m, nil
	}
	if len(m.importAliasQueue) > 0 {
		h := m.importAliasQueue[0]
		m.promptInput.SetValue(h.Alias + "-2")
		m.promptInput.Placeholder = "new unique alias"
		m.promptInput.Focus()
		m.promptErr = ""
		m.modal = modalImportAliasFix
		return m, textinput.Blink
	}

	// Done! Persist and re-render.
	if err := m.persistAndRender(); err != nil {
		m.setStatus("Import failed while saving: "+err.Error(), true)
	} else {
		m.setStatus(fmt.Sprintf("Import complete — added: %d, overwritten: %d, kept both: %d, skipped: %d",
			m.importSummary.Added, m.importSummary.Overwritten, m.importSummary.KeptBoth, m.importSummary.Skipped), false)
	}
	m.modal = modalNone
	m.activeModule = ModuleHosts
	return m, nil
}

// --- Import Step 2: Per-item Duplicate-IP Conflict Review ---

func (m *Model) updateImportConflict(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	conflict := m.importConflicts[m.importConflictIdx]

	if m.importKeepBothMode {
		switch msg.String() {
		case "esc":
			m.importKeepBothMode = false
			m.promptInput.Blur()
			m.promptErr = ""
			return m, nil
		case "enter":
			newAlias := strings.TrimSpace(m.promptInput.Value())
			_, err := transfer.ApplyConflictDecision(m.st, transfer.ImportDecision{
				Conflict:   conflict,
				Resolution: model.ConflictKeepBoth,
				NewAlias:   newAlias,
			})
			if err != nil {
				m.promptErr = err.Error()
				return m, nil
			}
			m.promptInput.Blur()
			m.importKeepBothMode = false
			m.importSummary.KeptBoth++
			m.importConflictIdx++
			return m.advanceImportWizard()
		}
		var cmd tea.Cmd
		m.promptInput, cmd = m.promptInput.Update(msg)
		return m, cmd
	}

	switch msg.String() {
	case "esc":
		// Persist already-processed items and exit wizard.
		_ = m.persistAndRender()
		m.modal = modalNone
		m.setStatus("Import cancelled during conflict review", true)
		return m, nil

	case "o", "O":
		_, err := transfer.ApplyConflictDecision(m.st, transfer.ImportDecision{
			Conflict:   conflict,
			Resolution: model.ConflictOverwrite,
		})
		if err != nil {
			m.promptErr = err.Error()
			return m, nil
		}
		m.importSummary.Overwritten++
		m.importConflictIdx++
		return m.advanceImportWizard()

	case "s", "S":
		m.importSummary.Skipped++
		m.importConflictIdx++
		return m.advanceImportWizard()

	case "k", "K":
		m.importKeepBothMode = true
		m.promptInput.SetValue(conflict.Incoming.Alias + "-2")
		m.promptInput.Placeholder = "new alias for imported host"
		m.promptInput.Focus()
		m.promptErr = ""
		return m, textinput.Blink
	}

	return m, nil
}

func (m *Model) updateImportAliasFix(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	h := m.importAliasQueue[0]
	switch msg.String() {
	case "esc":
		// Skip this host and continue
		m.importAliasQueue = m.importAliasQueue[1:]
		m.importSummary.Skipped++
		m.promptInput.Blur()
		return m.advanceImportWizard()
	case "enter":
		newAlias := strings.TrimSpace(m.promptInput.Value())
		if err := transfer.ApplyNonConflict(m.st, h, newAlias); err != nil {
			m.promptErr = err.Error()
			return m, nil
		}
		m.importAliasQueue = m.importAliasQueue[1:]
		m.importSummary.Added++
		m.promptInput.Blur()
		return m.advanceImportWizard()
	}
	var cmd tea.Cmd
	m.promptInput, cmd = m.promptInput.Update(msg)
	return m, cmd
}

func (m *Model) viewImportSelect(maxW, maxH int) string {
	selectedCount := 0
	for i := range m.importBundle.Hosts {
		if m.importSelected[i] {
			selectedCount++
		}
	}

	lines := []string{
		styleTitle.Render(fmt.Sprintf("Import Step 1/2 — Select Hosts (%d/%d selected)", selectedCount, len(m.importBundle.Hosts))),
		styleMuted.Render("Source: " + m.importPath),
		"",
	}

	visible := maxH - 6
	if visible < 5 {
		visible = 5
	}
	start := 0
	if m.importCursor >= visible {
		start = m.importCursor - visible + 1
	}
	end := start + visible
	if end > len(m.importBundle.Hosts) {
		end = len(m.importBundle.Hosts)
	}

	for i := start; i < end; i++ {
		h := m.importBundle.Hosts[i]
		box := "[ ]"
		if m.importSelected[i] {
			box = "[x]"
		}
		conflictTag := ""
		if store.FindHostIndexByIP(m.st, h.HostName) >= 0 {
			conflictTag = " " + styleWarn.Render("(IP exists locally)")
		}
		row := fmt.Sprintf("%s %-16s %-16s groups:%-14s user:%s%s",
			box,
			truncate(h.Alias, 16),
			truncate(h.HostName, 16),
			truncate(strings.Join(h.Groups, ","), 14),
			emptyDash(h.User),
			conflictTag,
		)
		if i == m.importCursor {
			lines = append(lines, styleSelected.Render("▸ "+row))
		} else {
			lines = append(lines, "  "+row)
		}
	}

	lines = append(lines, "", styleMuted.Render("Space: toggle  a: toggle all  Enter: continue  Esc: cancel"))
	return strings.Join(lines, "\n")
}

func (m *Model) viewImportConflict(maxW int) string {
	c := m.importConflicts[m.importConflictIdx]
	colW := (maxW - 10) / 2
	if colW < 28 {
		colW = 28
	}

	localBox := stylePane.Width(colW).Render(strings.Join([]string{
		styleTitle.Render("Local Existing"),
		fmt.Sprintf("Alias:    %s", c.Existing.Alias),
		fmt.Sprintf("IP:       %s", c.Existing.HostName),
		fmt.Sprintf("User:     %s", emptyDash(c.Existing.User)),
		fmt.Sprintf("Port:     %d", effectivePort(c.Existing.Port)),
		fmt.Sprintf("Key:      %s", emptyDash(c.Existing.IdentityFile)),
		fmt.Sprintf("Jump:     %s", emptyDash(c.Existing.ProxyJump)),
		fmt.Sprintf("Groups:   %s", store.FormatHostGroups(c.Existing)),
	}, "\n"))

	incomingBox := stylePaneFocused.Width(colW).Render(strings.Join([]string{
		styleTitle.Render("Incoming Import"),
		fmt.Sprintf("Alias:    %s", c.Incoming.Alias),
		fmt.Sprintf("IP:       %s", c.Incoming.HostName),
		fmt.Sprintf("User:     %s", emptyDash(c.Incoming.User)),
		fmt.Sprintf("Port:     %d", effectivePort(c.Incoming.Port)),
		fmt.Sprintf("Key:      %s", emptyDash(c.Incoming.IdentityFile)),
		fmt.Sprintf("Jump:     %s", emptyDash(c.Incoming.ProxyJump)),
		fmt.Sprintf("Groups:   %s", strings.Join(c.Incoming.Groups, ", ")),
	}, "\n"))

	lines := []string{
		styleTitle.Render(fmt.Sprintf("Import Step 2/2 — Duplicate IP Conflict (%d/%d)", m.importConflictIdx+1, len(m.importConflicts))),
		styleWarn.Render("Matching IP detected: " + c.Incoming.HostName),
		"",
		lipgloss.JoinHorizontal(lipgloss.Top, localBox, "  ", incomingBox),
		"",
	}

	if m.importKeepBothMode {
		lines = append(lines,
			"Enter a new unique alias for the imported host:",
			m.promptInput.View(),
		)
	} else {
		lines = append(lines,
			fmt.Sprintf("  %s Overwrite local entry completely (saved as local + active)", styleKeyHint.Render("[o]")),
			fmt.Sprintf("  %s Skip incoming host (keep local unchanged)", styleKeyHint.Render("[s]")),
			fmt.Sprintf("  %s Keep both (assign a new alias to incoming host)", styleKeyHint.Render("[k]")),
		)
	}

	if m.promptErr != "" {
		lines = append(lines, "", styleError.Render(m.promptErr))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) viewImportAliasFix() string {
	h := m.importAliasQueue[0]
	lines := []string{
		styleTitle.Render("Alias Already Exists (Different IP)"),
		fmt.Sprintf("Incoming host %q (%s) shares an alias with an existing local host.", h.Alias, h.HostName),
		"Enter a unique alias to keep both, or press Esc to skip:",
		"",
		m.promptInput.View(),
	}
	if m.promptErr != "" {
		lines = append(lines, "", styleError.Render(m.promptErr))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) viewSync(width, height int) string {
	bundle := transfer.BuildExportBundle(m.st)

	menuItems := []struct {
		title string
		desc  string
	}{
		{
			title: fmt.Sprintf("Export sync hosts to JSON (%d host(s) marked sync)", len(bundle.Hosts)),
			desc:  "Creates a single portable JSON file (no private keys) to copy to other machines.",
		},
		{
			title: "Import hosts from JSON file",
			desc:  "Step 1: multi-select hosts  ->  Step 2: review duplicate-IP conflicts one by one.",
		},
	}

	lines := []string{
		styleTitle.Render("SYNC (EXPORT / IMPORT)"),
		"",
	}
	for i, item := range menuItems {
		if i == m.syncMenuCursor {
			lines = append(lines, styleSelected.Width(width-6).Render("▸ "+item.title))
		} else {
			lines = append(lines, "  "+item.title)
		}
		lines = append(lines, "    "+styleMuted.Render(item.desc), "")
	}

	lines = append(lines, styleTitle.Render("Current Hosts Marked as [sync]"))
	if len(bundle.Hosts) == 0 {
		lines = append(lines, styleMuted.Render("  None yet. Switch to [1] Hosts and press 't' on any host to mark it as sync."))
	} else {
		for _, h := range bundle.Hosts {
			lines = append(lines, fmt.Sprintf("  %-18s %-16s groups:%-16s user:%s",
				truncate(h.Alias, 18), truncate(h.HostName, 16), truncate(strings.Join(h.Groups, ","), 16), emptyDash(h.User)))
		}
	}

	return stylePaneFocused.Width(width - 2).Height(height - 2).Render(strings.Join(lines, "\n"))
}

func effectivePort(p int) int {
	if p <= 0 {
		return model.DefaultPort
	}
	return p
}
