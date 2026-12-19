package tui

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"sshm/internal/keys"
	"sshm/internal/model"
	"sshm/internal/sshconfig"
	"sshm/internal/store"
	"sshm/internal/transfer"
)

// Module identifies one of the top-level TUI navigation tabs.
type Module int

const (
	ModuleHosts Module = iota
	ModuleGroups
	ModuleKeys
	ModuleSync
	ModuleConfig
)

type hostsFocus int

const (
	focusGroupsPane hostsFocus = iota
	focusHostsPane
)

type modalKind int

const (
	modalNone modalKind = iota
	modalHostForm
	modalKeyPicker
	modalHostGroupChecklist
	modalJumpPicker
	modalConfirmDeleteHost
	modalPatternSSH
	modalGroupAdd
	modalGroupRename
	modalConfirmDeleteGroup
	modalMemberChecklist
	modalViewPublicKey
	modalExportPath
	modalImportPath
	modalImportSelect
	modalImportConflict
	modalImportAliasFix
	modalConfirmInit
	modalConfirmRollbackBackup
	modalConfirmRollbackFlatten
)

type memberTargetKind int

const (
	memberTargetGroup memberTargetKind = iota
	memberTargetType
)

type sshFinishedMsg struct {
	alias string
	err   error
}

// Model is the root Bubble Tea model for sshm.
type Model struct {
	paths   store.Paths
	st      *model.Store
	scanner *keys.Scanner
	sshKeys []model.SSHKey
	backups []sshconfig.BackupInfo

	width  int
	height int

	activeModule Module
	statusMsg    string
	statusIsErr  bool

	// Hosts module state
	hostsFocus     hostsFocus
	groupFilterIdx int // 0 = All, 1..N = st.Groups[i-1]
	hostCursor     int
	filterActive   bool
	filterInput    textinput.Model
	filterQuery    string

	// Groups & Types module state
	groupCursor int // 0..len(st.Groups)-1 = groups, len(st.Groups) = sync, len(st.Groups)+1 = local

	// Keys module state
	keyCursor       int
	viewedPubKey    string
	viewedPubKeyFor string

	// Sync module state
	syncMenuCursor int // 0 = Export, 1 = Import

	// Config module state
	backupCursor int

	// Active modal / form / wizard state
	modal modalKind

	// Reusable single-line text input (group add/rename, export/import path, keep-both alias)
	promptInput textinput.Model
	promptErr   string

	// Host add/edit form state
	hostForm hostFormState

	// Single-select picker overlay state (key, jump)
	pickerItems  []pickerOption
	pickerCursor int
	pickerTarget string // host alias being edited

	// Multi-select group checklist for a single host
	hostGroupChecks map[string]bool
	hostGroupCursor int
	hostGroupList   []string // custom groups only

	// Batch member checklist for entering a Group or Type in [2] Groups
	memberKind         memberTargetKind
	memberGroupName    string
	memberHostType     model.HostType
	memberSelected     map[string]bool // alias -> checked
	memberCursor       int
	memberFilterActive bool
	memberFilterInput  textinput.Model
	memberFilterQuery  string

	// Pending delete / confirmation target
	confirmTarget string

	// Import wizard state
	importPath         string
	importBundle       *model.ExportBundle
	importSelected     map[int]bool
	importCursor       int
	importNonConflict  []model.ExportHost
	importConflicts    []transfer.IPConflict
	importConflictIdx  int
	importKeepBothMode bool
	importAliasQueue   []model.ExportHost
	importSummary      transfer.ImportSummary
}

type pickerOption struct {
	label string
	value string
	desc  string
}

// Run launches the interactive TUI starting on the Hosts module.
func Run(paths store.Paths) error {
	m, err := newModel(paths)
	if err != nil {
		return err
	}
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err = p.Run()
	return err
}

// RunWithImport launches the interactive TUI directly into the import wizard for filePath.
func RunWithImport(paths store.Paths, filePath string) error {
	m, err := newModel(paths)
	if err != nil {
		return err
	}
	m.activeModule = ModuleSync
	if err := m.startImportWizard(filePath); err != nil {
		return err
	}
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err = p.Run()
	return err
}

func newModel(paths store.Paths) (*Model, error) {
	st, err := store.Load(paths.StoreFile)
	if err != nil {
		return nil, err
	}
	scanner := keys.NewScanner(paths.HomeDir, paths.SSHDir)

	filterInput := textinput.New()
	filterInput.Placeholder = "filter by alias, IP, user, group..."
	filterInput.CharLimit = 80

	memberFilterInput := textinput.New()
	memberFilterInput.Placeholder = "filter hosts by alias, IP, group..."
	memberFilterInput.CharLimit = 80

	promptInput := textinput.New()
	promptInput.CharLimit = 256

	m := &Model{
		paths:             paths,
		st:                st,
		scanner:           scanner,
		activeModule:      ModuleHosts,
		hostsFocus:        focusHostsPane,
		filterInput:       filterInput,
		memberFilterInput: memberFilterInput,
		promptInput:       promptInput,
		width:             100,
		height:            30,
	}
	m.refreshAuxiliary()
	if !store.Exists(paths.StoreFile) && !sshconfig.IsManagedConfig(paths.SSHConfigFile) {
		m.setStatus("Tip: press 5 (Config) and then 'i' to initialize from ~/.ssh/config", false)
	}
	return m, nil
}

func (m *Model) refreshAuxiliary() {
	if scanned, err := m.scanner.Scan(m.st.Hosts); err == nil {
		m.sshKeys = scanned
	}
	if backups, err := sshconfig.ListBackups(m.paths.BackupDir); err == nil {
		m.backups = backups
	}
	m.clampCursors()
}

func (m *Model) persistAndRender() error {
	if err := store.Save(m.paths.StoreFile, m.st); err != nil {
		return err
	}
	if sshconfig.IsManagedConfig(m.paths.SSHConfigFile) {
		if err := sshconfig.WriteManaged(m.paths, m.st); err != nil {
			return err
		}
	}
	m.refreshAuxiliary()
	return nil
}

func (m *Model) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.statusIsErr = isErr
}

func (m *Model) clampCursors() {
	maxGroupFilter := len(m.st.Groups) // 0 = All, 1..len = Groups
	if m.groupFilterIdx > maxGroupFilter {
		m.groupFilterIdx = maxGroupFilter
	}
	if m.groupFilterIdx < 0 {
		m.groupFilterIdx = 0
	}

	hosts := m.filteredHosts()
	if len(hosts) == 0 {
		m.hostCursor = 0
	} else if m.hostCursor >= len(hosts) {
		m.hostCursor = len(hosts) - 1
	}

	// Groups view lists len(st.Groups) groups + 2 types (sync, local)
	totalGroupRows := len(m.st.Groups) + 2
	if totalGroupRows == 0 {
		m.groupCursor = 0
	} else if m.groupCursor >= totalGroupRows {
		m.groupCursor = totalGroupRows - 1
	}

	if len(m.sshKeys) == 0 {
		m.keyCursor = 0
	} else if m.keyCursor >= len(m.sshKeys) {
		m.keyCursor = len(m.sshKeys) - 1
	}

	if len(m.backups) == 0 {
		m.backupCursor = 0
	} else if m.backupCursor >= len(m.backups) {
		m.backupCursor = len(m.backups) - 1
	}
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case sshFinishedMsg:
		if msg.err != nil {
			m.setStatus(fmt.Sprintf("ssh %s exited: %v", msg.alias, msg.err), true)
		} else {
			m.setStatus(fmt.Sprintf("Disconnected from %s", msg.alias), false)
		}
		return m, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}

		// Route modal input first so edit forms/wizards never accidentally trigger navigation.
		if m.modal != modalNone {
			return m.updateModal(msg)
		}

		// Route live search filter input in Hosts view.
		if m.activeModule == ModuleHosts && m.filterActive {
			return m.updateFilterInput(msg)
		}

		// Global browse-mode keys (module tabs + quit).
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "1":
			m.activeModule = ModuleHosts
			return m, nil
		case "2":
			m.activeModule = ModuleGroups
			return m, nil
		case "3":
			m.activeModule = ModuleKeys
			m.refreshAuxiliary()
			return m, nil
		case "4":
			m.activeModule = ModuleSync
			return m, nil
		case "5":
			m.activeModule = ModuleConfig
			m.refreshAuxiliary()
			return m, nil
		}

		switch m.activeModule {
		case ModuleHosts:
			return m.updateHosts(msg)
		case ModuleGroups:
			return m.updateGroups(msg)
		case ModuleKeys:
			return m.updateKeys(msg)
		case ModuleSync:
			return m.updateSync(msg)
		case ModuleConfig:
			return m.updateConfig(msg)
		}
	}

	return m, nil
}

func (m *Model) updateModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.modal {
	case modalHostForm:
		return m.updateHostForm(msg)
	case modalKeyPicker, modalJumpPicker:
		return m.updatePicker(msg)
	case modalHostGroupChecklist:
		return m.updateHostGroupChecklist(msg)
	case modalConfirmDeleteHost:
		return m.updateConfirmDeleteHost(msg)
	case modalPatternSSH:
		return m.updatePatternSSH(msg)
	case modalGroupAdd, modalGroupRename:
		return m.updateGroupPrompt(msg)
	case modalConfirmDeleteGroup:
		return m.updateConfirmDeleteGroup(msg)
	case modalMemberChecklist:
		return m.updateMemberChecklist(msg)
	case modalViewPublicKey:
		if msg.String() == "esc" || msg.String() == "enter" || msg.String() == "q" {
			m.modal = modalNone
		}
		return m, nil
	case modalExportPath:
		return m.updateExportPath(msg)
	case modalImportPath:
		return m.updateImportPath(msg)
	case modalImportSelect:
		return m.updateImportSelect(msg)
	case modalImportConflict:
		return m.updateImportConflict(msg)
	case modalImportAliasFix:
		return m.updateImportAliasFix(msg)
	case modalConfirmInit, modalConfirmRollbackBackup, modalConfirmRollbackFlatten:
		return m.updateConfigConfirm(msg)
	}
	return m, nil
}

func (m *Model) launchSSH(alias string) tea.Cmd {
	c := exec.Command("ssh", alias)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return sshFinishedMsg{alias: alias, err: err}
	})
}

func (m *Model) View() string {
	w := m.width
	if w < 60 {
		w = 60
	}
	h := m.height
	if h < 18 {
		h = 18
	}

	header := m.renderHeader(w)
	status := m.renderStatusBar(w)
	help := m.renderHelpBar(w)

	bodyHeight := h - lipgloss.Height(header) - lipgloss.Height(status) - lipgloss.Height(help)
	if bodyHeight < 8 {
		bodyHeight = 8
	}

	var body string
	if m.modal != modalNone {
		body = m.renderModal(w, bodyHeight)
	} else {
		switch m.activeModule {
		case ModuleHosts:
			body = m.viewHosts(w, bodyHeight)
		case ModuleGroups:
			body = m.viewGroups(w, bodyHeight)
		case ModuleKeys:
			body = m.viewKeys(w, bodyHeight)
		case ModuleSync:
			body = m.viewSync(w, bodyHeight)
		case ModuleConfig:
			body = m.viewConfig(w, bodyHeight)
		}
	}

	bodyBox := lipgloss.NewStyle().Width(w).Height(bodyHeight).Render(body)
	return lipgloss.JoinVertical(lipgloss.Left, header, bodyBox, status, help)
}

func (m *Model) renderHeader(width int) string {
	tabs := []struct {
		mod   Module
		label string
	}{
		{ModuleHosts, "[1] Hosts"},
		{ModuleGroups, "[2] Groups"},
		{ModuleKeys, "[3] Keys"},
		{ModuleSync, "[4] Sync"},
		{ModuleConfig, "[5] Config"},
	}

	parts := []string{styleBrand.Render(" sshm "), " "}
	for _, t := range tabs {
		if t.mod == m.activeModule {
			parts = append(parts, styleTabActive.Render(t.label))
		} else {
			parts = append(parts, styleTabInactive.Render(t.label))
		}
		parts = append(parts, " ")
	}

	row := lipgloss.JoinHorizontal(lipgloss.Center, parts...)
	return styleHeaderBar.Width(width).Render(row)
}

func (m *Model) renderStatusBar(width int) string {
	if m.statusMsg == "" {
		return lipgloss.NewStyle().Width(width).Padding(0, 1).Render(" ")
	}
	st := styleSuccess
	if m.statusIsErr {
		st = styleError
	}
	return lipgloss.NewStyle().Width(width).Padding(0, 1).Render(st.Render(m.statusMsg))
}

func (m *Model) renderHelpBar(width int) string {
	var hints []string
	if m.modal != modalNone {
		switch m.modal {
		case modalHostForm:
			hints = []string{"Tab/↑↓:field", "←→/Space:toggle", "Ctrl+S:save", "Esc:cancel"}
		case modalHostGroupChecklist:
			hints = []string{"j/k:move", "Space:toggle group", "Enter:save", "Esc:cancel"}
		case modalMemberChecklist:
			if m.memberFilterActive {
				hints = []string{"Enter:apply filter", "Esc:clear filter"}
			} else {
				hints = []string{"j/k:move", "Space:include/exclude", "a:all/none", "/:filter", "Enter/Ctrl+S:save", "Esc:cancel"}
			}
		case modalImportSelect:
			hints = []string{"j/k:move", "Space:toggle", "a:all/none", "Enter:next", "Esc:cancel"}
		case modalImportConflict:
			if m.importKeepBothMode {
				hints = []string{"Enter:confirm alias", "Esc:back"}
			} else {
				hints = []string{"o:overwrite", "s:skip", "k:keep both (rename)", "Esc:cancel"}
			}
		default:
			hints = []string{"Enter:confirm", "Esc:cancel"}
		}
	} else {
		switch m.activeModule {
		case ModuleHosts:
			if m.filterActive {
				hints = []string{"Enter:apply filter", "Esc:clear filter"}
			} else {
				hints = []string{"Tab:pane", "j/k:move", "Enter:ssh", "Space:active", "t:type", "i:key", "p:jump", "g:groups", "a:add", "e:edit", "d:del", "/:search", "q:quit"}
			}
		case ModuleGroups:
			hints = []string{"j/k:move", "Enter:manage members", "v:view hosts", "a:new group", "r:rename", "d:delete", "1-5:menu", "q:quit"}
		case ModuleKeys:
			hints = []string{"j/k:move", "Enter:view .pub", "r:rescan", "1-5:menu", "q:quit"}
		case ModuleSync:
			hints = []string{"j/k:move", "Enter:start", "e:export", "i:import", "1-5:menu", "q:quit"}
		case ModuleConfig:
			hints = []string{"j/k:select backup", "i:init", "r:re-render", "b:rollback(backup)", "f:rollback(flatten)", "1-5:menu", "q:quit"}
		}
	}

	formatted := make([]string, 0, len(hints))
	for _, h := range hints {
		if k, desc, ok := strings.Cut(h, ":"); ok {
			formatted = append(formatted, styleKeyHint.Render(k)+styleMuted.Render(":"+desc))
		} else {
			formatted = append(formatted, styleMuted.Render(h))
		}
	}
	return styleHelpBar.Width(width).Render(strings.Join(formatted, "  "))
}

func (m *Model) renderModal(width, height int) string {
	var content string
	switch m.modal {
	case modalHostForm:
		content = m.viewHostForm()
	case modalKeyPicker, modalJumpPicker:
		content = m.viewPicker()
	case modalHostGroupChecklist:
		content = m.viewHostGroupChecklist()
	case modalConfirmDeleteHost:
		content = fmt.Sprintf("%s\n\nDelete host %q?\n\n%s",
			styleTitle.Render("Confirm Delete Host"),
			m.confirmTarget,
			styleMuted.Render("Press y / Enter to confirm, or n / Esc to cancel."))
	case modalPatternSSH:
		content = m.viewSimplePrompt(
			fmt.Sprintf("Connect via Pattern %q", m.confirmTarget),
			"Enter concrete target hostname to SSH into:")
	case modalGroupAdd:
		content = m.viewSimplePrompt("New Group", "Enter a new group name:")
	case modalGroupRename:
		content = m.viewSimplePrompt("Rename Group", fmt.Sprintf("Rename group %q to:", m.confirmTarget))
	case modalConfirmDeleteGroup:
		content = fmt.Sprintf("%s\n\nDelete group %q?\nHosts with no remaining custom groups will fall back to %q.\n\n%s",
			styleTitle.Render("Confirm Delete Group"),
			m.confirmTarget,
			model.DefaultGroup,
			styleMuted.Render("Press y / Enter to confirm, or n / Esc to cancel."))
	case modalMemberChecklist:
		content = m.viewMemberChecklist(width-12, height-6)
	case modalViewPublicKey:
		content = m.viewPublicKeyModal(width - 12)
	case modalExportPath:
		content = m.viewSimplePrompt("Export Sync Hosts", "Output JSON file path:")
	case modalImportPath:
		content = m.viewSimplePrompt("Import Sync Bundle", "Path to exported JSON file:")
	case modalImportSelect:
		content = m.viewImportSelect(width-12, height-6)
	case modalImportConflict:
		content = m.viewImportConflict(width - 12)
	case modalImportAliasFix:
		content = m.viewImportAliasFix()
	case modalConfirmInit:
		content = fmt.Sprintf("%s\n\nBack up ~/.ssh/config and import existing hosts?\n~/.ssh/config will be replaced with Include ~/.ssh/config.d/sshm.conf.\n\n%s",
			styleTitle.Render("Initialize sshm"),
			styleMuted.Render("Press y / Enter to confirm, or n / Esc to cancel."))
	case modalConfirmRollbackBackup:
		content = fmt.Sprintf("%s\n\nRestore ~/.ssh/config from backup:\n  %s\n\n~/.ssh/config.d/sshm.conf will be removed.\n\n%s",
			styleTitle.Render("Rollback from Backup"),
			m.confirmTarget,
			styleMuted.Render("Press y / Enter to confirm, or n / Esc to cancel."))
	case modalConfirmRollbackFlatten:
		content = fmt.Sprintf("%s\n\nWrite all managed hosts (ordered by group) directly into ~/.ssh/config\nand remove ~/.ssh/config.d/sshm.conf?\n\n%s",
			styleTitle.Render("Rollback & Flatten Config"),
			styleMuted.Render("Press y / Enter to confirm, or n / Esc to cancel."))
	}

	box := styleModal.Render(content)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

func (m *Model) viewSimplePrompt(title, subtitle string) string {
	lines := []string{
		styleTitle.Render(title),
		"",
		subtitle,
		"",
		m.promptInput.View(),
	}
	if m.promptErr != "" {
		lines = append(lines, "", styleError.Render(m.promptErr))
	}
	return strings.Join(lines, "\n")
}
