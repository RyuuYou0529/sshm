package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updateKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "j", "down":
		if m.keyCursor < len(m.sshKeys)-1 {
			m.keyCursor++
		}
	case "k", "up":
		if m.keyCursor > 0 {
			m.keyCursor--
		}
	case "r":
		m.refreshAuxiliary()
		m.setStatus(fmt.Sprintf("Rescanned %s: found %d key(s)", m.paths.SSHDir, len(m.sshKeys)), false)
	case "enter":
		if len(m.sshKeys) == 0 || m.keyCursor >= len(m.sshKeys) {
			return m, nil
		}
		k := m.sshKeys[m.keyCursor]
		m.viewedPubKeyFor = k.Name
		if !k.HasPublicKey {
			m.viewedPubKey = "(No matching .pub file found for this private key)"
		} else {
			pub, err := m.scanner.ReadPublicKey(k)
			if err != nil {
				m.viewedPubKey = fmt.Sprintf("Failed to read %s: %v", k.PublicPath, err)
			} else {
				m.viewedPubKey = pub
			}
		}
		m.modal = modalViewPublicKey
	}
	return m, nil
}

func (m *Model) viewKeys(width, height int) string {
	lines := []string{
		styleTitle.Render(fmt.Sprintf("LOCAL SSH KEYS (%s)", m.paths.SSHDir)),
		styleMuted.Render("Read-only view of standardized keys in ~/.ssh/. Use 'i' in [1] Hosts to assign a key to a host."),
		"",
	}

	if len(m.sshKeys) == 0 {
		lines = append(lines, styleMuted.Render("  No private keys detected in ~/.ssh/."))
	} else {
		header := styleMuted.Render(fmt.Sprintf("  %-22s %-10s %-6s %-24s %s", "KEY", "TYPE", ".PUB", "COMMENT", "USED BY"))
		lines = append(lines, header)
		for i, k := range m.sshKeys {
			pubFlag := "no"
			if k.HasPublicKey {
				pubFlag = "yes"
			}
			used := "-"
			if len(k.UsedByAliases) > 0 {
				used = strings.Join(k.UsedByAliases, ", ")
			}
			row := fmt.Sprintf("%-22s %-10s %-6s %-24s %s",
				truncate(k.Name, 22),
				truncate(emptyDash(k.KeyType), 10),
				pubFlag,
				truncate(emptyDash(k.Comment), 24),
				truncate(used, 28),
			)
			if i == m.keyCursor {
				lines = append(lines, styleSelected.Width(width-6).Render("▸ "+row))
			} else {
				lines = append(lines, "  "+row)
			}
		}
	}

	return stylePaneFocused.Width(width - 2).Height(height - 2).Render(strings.Join(lines, "\n"))
}

func (m *Model) viewPublicKeyModal(maxWidth int) string {
	if maxWidth < 40 {
		maxWidth = 40
	}
	wrapped := wrapString(m.viewedPubKey, maxWidth-4)
	lines := []string{
		styleTitle.Render("Public Key: " + m.viewedPubKeyFor + ".pub"),
		"",
		wrapped,
		"",
		styleMuted.Render("Press Enter or Esc to close."),
	}
	return strings.Join(lines, "\n")
}

func wrapString(s string, width int) string {
	if width <= 0 || len(s) <= width {
		return s
	}
	var out []string
	for len(s) > width {
		out = append(out, s[:width])
		s = s[width:]
	}
	if len(s) > 0 {
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}
