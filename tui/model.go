// Package tui implements the terminal user interface
package tui

import (
	"cmp"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/peterjohnbishop/cmd-launcher/litedb"
)

// store common commands and run them from one place

type TerminalCommand struct {
	ID          int64
	Name        string
	Description string
	Execute     string
	CreatedAt   int64
	LastUsed    int64
}

type commandsLoadedMsg struct {
	cmds []TerminalCommand
	err  error
}

type commandSavedMsg struct {
	err error
}

// Focus targets
const (
	focusList        = 0
	focusName        = 1
	focusDescription = 2
	focusExecute     = 3
	focusSaveBtn     = 4
	focusClearBtn    = 5
	totalFocusStates = 6

	linesPerCommand = 3 // Name line + description line + blank line
)

type Model struct {
	Database    *sql.DB
	CmdSelected int
	AllCmds     []TerminalCommand
	selectedCmd *TerminalCommand

	// Layout & scrolling
	viewport     viewport.Model
	windowWidth  int
	windowHeight int
	ready        bool

	// Focus & form state
	focusIndex int
	inputs     []textinput.Model // 0: Name, 1: Description, 2: Execute
	formErr    string

	loading bool
	err     error
}

var (
	normalNameStyle = lipgloss.NewStyle().
			Bold(true)

	selectedNameStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#FF69B4"))

	descStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#888888")).
			PaddingLeft(2)

	metaStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#666666")).
			Italic(true)

	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF5555")).
			Bold(true)

	scrollHintStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#666666"))

	formBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#444444")).
			Padding(0, 1)

	formBoxActiveStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("#FF69B4")).
				Padding(0, 1)

	focusedLabelStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#FF69B4")).
				Bold(true)

	blurredLabelStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#AAAAAA"))

	buttonStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#CCCCCC")).
			Background(lipgloss.Color("#333333")).
			Padding(0, 2)

	focusedButtonStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#111111")).
				Background(lipgloss.Color("#FF69B4")).
				Bold(true).
				Padding(0, 2)
)

func newFormInput(placeholder string, charLimit, width int) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.CharLimit = charLimit
	ti.Prompt = ""
	ti.SetWidth(width)

	// Configure Bubbles v2 textinput styles
	styles := textinput.DefaultDarkStyles()
	styles.Focused.Text = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF"))
	styles.Focused.Placeholder = lipgloss.NewStyle().Foreground(lipgloss.Color("#555555"))
	styles.Blurred.Text = lipgloss.NewStyle().Foreground(lipgloss.Color("#CCCCCC"))
	styles.Blurred.Placeholder = lipgloss.NewStyle().Foreground(lipgloss.Color("#555555"))
	styles.Cursor.Color = lipgloss.Color("#FF69B4")
	ti.SetStyles(styles)

	return ti
}

func NewModel(db *sql.DB) Model {
	nameInput := newFormInput("e.g., Deploy Staging", 64, 40)
	descInput := newFormInput("e.g., Build and push container to staging", 128, 40)
	execInput := newFormInput("e.g., docker compose up -d --build", 256, 40)

	vp := viewport.New(viewport.WithWidth(80), viewport.WithHeight(10))

	return Model{
		Database:   db,
		viewport:   vp,
		focusIndex: focusList,
		inputs:     []textinput.Model{nameInput, descInput, execInput},
		loading:    true,
	}
}

func sortCommands(cmds []TerminalCommand) {
	slices.SortFunc(cmds, func(a, b TerminalCommand) int {
		if a.LastUsed > 0 && b.LastUsed > 0 {
			if c := cmp.Compare(b.LastUsed, a.LastUsed); c != 0 {
				return c
			}
		}
		if a.LastUsed > 0 {
			return -1
		}
		if b.LastUsed > 0 {
			return 1
		}
		return cmp.Compare(b.CreatedAt, a.CreatedAt)
	})
}

func loadCommandsCmd(db *sql.DB) tea.Cmd {
	return func() tea.Msg {
		if db == nil {
			return commandsLoadedMsg{err: fmt.Errorf("database connection is nil")}
		}
		cmds, err := LoadTerminalCommands(db)
		return commandsLoadedMsg{cmds: cmds, err: err}
	}
}

func saveCommandCmd(db *sql.DB, name, desc, execStr string) tea.Cmd {
	return func() tea.Msg {
		if db == nil {
			return commandSavedMsg{err: fmt.Errorf("database connection is nil")}
		}
		err := litedb.SaveCommand(db, name, desc, execStr)
		return commandSavedMsg{err: err}
	}
}

func LoadTerminalCommands(db *sql.DB) ([]TerminalCommand, error) {
	dbCmds, err := litedb.ListCommands(db)
	if err != nil {
		return nil, err
	}

	var tuiCmds []TerminalCommand
	for _, c := range dbCmds {
		var lastUsed int64
		if c.LastUsed.Valid {
			lastUsed = c.LastUsed.Int64
		}

		tuiCmds = append(tuiCmds, TerminalCommand{
			ID:          int64(c.ID),
			Name:        c.Name,
			Description: c.Description,
			Execute:     c.Execute,
			CreatedAt:   c.CreatedAt,
			LastUsed:    lastUsed,
		})
	}

	sortCommands(tuiCmds)
	return tuiCmds, nil
}

func (m *Model) setFocus(idx int) tea.Cmd {
	m.focusIndex = idx
	var cmds []tea.Cmd

	for i := range m.inputs {
		if i+1 == m.focusIndex {
			cmds = append(cmds, m.inputs[i].Focus())
		} else {
			m.inputs[i].Blur()
		}
	}

	m.syncViewport()
	return tea.Batch(cmds...)
}

func (m *Model) clearForm() {
	for i := range m.inputs {
		m.inputs[i].SetValue("")
	}
	m.formErr = ""
}

func (m *Model) recalculateLayout() {
	if m.windowHeight == 0 {
		return
	}

	formHeight := lipgloss.Height(m.renderForm())
	chromeHeight := 6
	if m.err != nil {
		chromeHeight += 2
	}

	vpHeight := max(3, m.windowHeight-formHeight-chromeHeight)
	vpWidth := max(20, m.windowWidth)

	m.viewport.SetWidth(vpWidth)
	m.viewport.SetHeight(vpHeight)
	m.syncViewport()
}

func (m *Model) syncViewport() {
	m.viewport.SetContent(m.renderCommandList())
	m.ensureSelectedVisible()
}

func (m *Model) ensureSelectedVisible() {
	if len(m.AllCmds) == 0 || m.viewport.Height() <= 0 {
		return
	}

	itemTop := m.CmdSelected * linesPerCommand
	itemBottom := itemTop + linesPerCommand - 1

	if itemTop < m.viewport.YOffset() {
		m.viewport.SetYOffset(itemTop)
	} else if itemBottom >= m.viewport.YOffset()+m.viewport.Height() {
		m.viewport.SetYOffset(itemBottom - m.viewport.Height() + 1)
	}
}

func (m Model) Init() tea.Cmd {
	return loadCommandsCmd(m.Database)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.windowWidth = msg.Width
		m.windowHeight = msg.Height
		m.ready = true

		inputWidth := max(20, min(50, msg.Width-22))
		for i := range m.inputs {
			m.inputs[i].SetWidth(inputWidth)
		}

		m.recalculateLayout()
		return m, nil

	case commandsLoadedMsg:
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.AllCmds = msg.cmds
			if m.CmdSelected >= len(m.AllCmds) {
				m.CmdSelected = max(0, len(m.AllCmds)-1)
			}
		}

		if len(m.AllCmds) == 0 && m.focusIndex == focusList {
			cmd := m.setFocus(focusName)
			m.recalculateLayout()
			return m, cmd
		}

		m.recalculateLayout()
		return m, nil

	case commandSavedMsg:
		if msg.err != nil {
			m.formErr = fmt.Sprintf("Save failed: %v", msg.err)
			m.recalculateLayout()
			return m, nil
		}
		m.clearForm()
		m.loading = true
		cmd := m.setFocus(focusList)
		return m, tea.Batch(cmd, loadCommandsCmd(m.Database))

	case tea.KeyPressMsg:
		key := msg.String()

		if key == "ctrl+c" {
			return m, tea.Quit
		}

		switch key {
		case "tab":
			next := (m.focusIndex + 1) % totalFocusStates
			if next == focusList && len(m.AllCmds) == 0 {
				next = focusName
			}
			return m, m.setFocus(next)

		case "shift+tab":
			prev := (m.focusIndex - 1 + totalFocusStates) % totalFocusStates
			if prev == focusList && len(m.AllCmds) == 0 {
				prev = focusClearBtn
			}
			return m, m.setFocus(prev)
		}

		// Command list focused
		if m.focusIndex == focusList {
			switch key {
			case "q":
				return m, tea.Quit

			case "r":
				m.loading = true
				m.err = nil
				return m, loadCommandsCmd(m.Database)

			case "up", "k":
				if m.CmdSelected > 0 {
					m.CmdSelected--
					m.syncViewport()
				}
				return m, nil

			case "down", "j":
				if m.CmdSelected < len(m.AllCmds)-1 {
					m.CmdSelected++
					m.syncViewport()
				} else {
					return m, m.setFocus(focusName)
				}
				return m, nil

			case "pgup":
				m.CmdSelected = max(0, m.CmdSelected-max(1, m.viewport.Height()/linesPerCommand))
				m.syncViewport()
				return m, nil

			case "pgdown":
				m.CmdSelected = min(len(m.AllCmds)-1, m.CmdSelected+max(1, m.viewport.Height()/linesPerCommand))
				m.syncViewport()
				return m, nil

			case "enter":
				if len(m.AllCmds) > 0 {
					selected := m.AllCmds[m.CmdSelected]
					m.selectedCmd = &selected
					if m.Database != nil {
						_ = litedb.UpdateLastUsed(m.Database, selected.ID)
					}
					return m, tea.Quit
				}
				return m, nil
			}
		}

		// Form is Focused
		switch key {
		case "esc":
			if len(m.AllCmds) > 0 {
				return m, m.setFocus(focusList)
			}

		case "up":
			prev := m.focusIndex - 1
			if prev == focusList && len(m.AllCmds) == 0 {
				return m, nil
			}
			return m, m.setFocus(prev)

		case "down":
			if m.focusIndex < focusClearBtn {
				return m, m.setFocus(m.focusIndex + 1)
			}
			return m, nil

		case "left":
			if m.focusIndex == focusClearBtn {
				return m, m.setFocus(focusSaveBtn)
			}

		case "right":
			if m.focusIndex == focusSaveBtn {
				return m, m.setFocus(focusClearBtn)
			}

		case "enter":
			switch m.focusIndex {
			case focusClearBtn:
				m.clearForm()
				m.recalculateLayout()
				return m, m.setFocus(focusName)

			case focusName, focusDescription, focusExecute, focusSaveBtn:
				name := strings.TrimSpace(m.inputs[0].Value())
				desc := strings.TrimSpace(m.inputs[1].Value())
				execStr := strings.TrimSpace(m.inputs[2].Value())

				if name == "" || execStr == "" {
					m.formErr = "Name and Command are required."
					m.recalculateLayout()
					return m, nil
				}

				m.formErr = ""
				return m, saveCommandCmd(m.Database, name, desc, execStr)
			}
		}
	}

	if m.focusIndex >= focusName && m.focusIndex <= focusExecute {
		inputIdx := m.focusIndex - 1
		var cmd tea.Cmd
		m.inputs[inputIdx], cmd = m.inputs[inputIdx].Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m Model) renderCommandList() string {
	if len(m.AllCmds) == 0 {
		return descStyle.Render("No commands saved yet. Add one below!")
	}

	var b strings.Builder
	for i, cmd := range m.AllCmds {
		status := "never used"
		if cmd.LastUsed > 0 {
			status = "last used " + time.Unix(cmd.LastUsed, 0).Format("Jan 02 15:04")
		}
		meta := metaStyle.Render(" (" + status + ")")

		if m.focusIndex == focusList && i == m.CmdSelected {
			name := selectedNameStyle.Render("> " + cmd.Name)
			b.WriteString(name + meta + "\n")
		} else if i == m.CmdSelected {
			name := normalNameStyle.Render("• " + cmd.Name)
			b.WriteString(name + meta + "\n")
		} else {
			name := normalNameStyle.Render("  " + cmd.Name)
			b.WriteString(name + meta + "\n")
		}

		desc := descStyle.Render(cmd.Description)
		b.WriteString(desc + "\n")

		if i < len(m.AllCmds)-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (m Model) renderForm() string {
	var form strings.Builder
	form.WriteString("Add New Command\n\n")

	labels := []string{"Name:       ", "Description:", "Command:    "}
	for i, label := range labels {
		isFocused := m.focusIndex == i+1
		if isFocused {
			form.WriteString(focusedLabelStyle.Render("> "+label) + " " + m.inputs[i].View() + "\n")
		} else {
			form.WriteString(blurredLabelStyle.Render("  "+label) + " " + m.inputs[i].View() + "\n")
		}
	}

	form.WriteString("\n")

	saveBtn := buttonStyle.Render("Save")
	if m.focusIndex == focusSaveBtn {
		saveBtn = focusedButtonStyle.Render("[ Save ]")
	}

	clearBtn := buttonStyle.Render("Clear")
	if m.focusIndex == focusClearBtn {
		clearBtn = focusedButtonStyle.Render("[ Clear ]")
	}

	form.WriteString("  " + saveBtn + "   " + clearBtn + "\n")

	if m.formErr != "" {
		form.WriteString("\n" + errorStyle.Render("  "+m.formErr) + "\n")
	}

	if m.focusIndex > focusList {
		return formBoxActiveStyle.Render(form.String())
	}
	return formBoxStyle.Render(form.String())
}

func (m Model) View() tea.View {
	if m.loading {
		return tea.NewView("Loading commands...\n")
	}

	var b strings.Builder

	if m.err != nil {
		b.WriteString(errorStyle.Render(fmt.Sprintf("Error loading commands: %v", m.err)) + "\n\n")
	}

	header := "Select a command:"
	if len(m.AllCmds) > 0 && m.viewport.TotalLineCount() > m.viewport.Height() {
		scrollInfo := fmt.Sprintf(" (%d/%d • %.0f%%)", m.CmdSelected+1, len(m.AllCmds), m.viewport.ScrollPercent()*100)
		header += scrollHintStyle.Render(scrollInfo)
	}
	b.WriteString(header + "\n\n")

	b.WriteString(m.viewport.View() + "\n\n")
	b.WriteString(m.renderForm() + "\n\n")

	if m.focusIndex == focusList {
		b.WriteString("↑/↓: navigate • tab: add form • enter: run • r: refresh • q: quit")
	} else {
		b.WriteString("tab/shift+tab: next/prev field • enter: submit/activate • esc: back to list • ctrl+c: quit")
	}

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}
