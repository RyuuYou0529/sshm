package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorPrimary   = lipgloss.Color("81")  // Cyan-blue accent
	colorAccent    = lipgloss.Color("212") // Pink-magenta highlight
	colorGreen     = lipgloss.Color("78")  // Active / success
	colorYellow    = lipgloss.Color("221") // Warning / sync badge
	colorRed       = lipgloss.Color("203") // Error / danger
	colorMuted     = lipgloss.Color("244") // Dimmed text
	colorSubtle    = lipgloss.Color("238") // Borders
	colorSurface   = lipgloss.Color("236") // Selected row bg
	colorText      = lipgloss.Color("252") // Normal foreground
	colorBright    = lipgloss.Color("255") // Bright foreground

	styleBrand = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("16")).
			Background(colorPrimary).
			Padding(0, 1)

	styleTabActive = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorBright).
			Background(lipgloss.Color("62")).
			Padding(0, 1)

	styleTabInactive = lipgloss.NewStyle().
				Foreground(colorMuted).
				Padding(0, 1)

	styleHeaderBar = lipgloss.NewStyle().
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderForeground(colorSubtle)

	stylePane = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(colorSubtle).
			Padding(0, 1)

	stylePaneFocused = lipgloss.NewStyle().
				BorderStyle(lipgloss.RoundedBorder()).
				BorderForeground(colorPrimary).
				Padding(0, 1)

	styleModal = lipgloss.NewStyle().
			BorderStyle(lipgloss.DoubleBorder()).
			BorderForeground(colorPrimary).
			Padding(1, 2)

	styleTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary)

	styleMuted = lipgloss.NewStyle().
			Foreground(colorMuted)

	styleSelected = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorBright).
			Background(colorSurface)

	styleActiveDot = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorGreen)

	styleInactiveDot = lipgloss.NewStyle().
				Foreground(colorMuted)

	styleSyncBadge = lipgloss.NewStyle().
			Foreground(colorYellow).
			Bold(true)

	styleLocalBadge = lipgloss.NewStyle().
			Foreground(colorMuted)

	styleWarn = lipgloss.NewStyle().
			Foreground(colorYellow)

	styleError = lipgloss.NewStyle().
			Foreground(colorRed).
			Bold(true)

	styleSuccess = lipgloss.NewStyle().
			Foreground(colorGreen)

	styleHelpBar = lipgloss.NewStyle().
			Foreground(colorMuted).
			Padding(0, 1)

	styleKeyHint = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText)

	styleLabel = lipgloss.NewStyle().
			Foreground(colorMuted).
			Width(14)

	styleValue = lipgloss.NewStyle().
			Foreground(colorText)
)
