// Package tui implements the terminal user interface
package tui

import (
	"cmp"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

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

type Model struct {
	Database    *sql.DB
	CmdSelected int
	AllCmds     []TerminalCommand
	loading     bool
	err         error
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
)

func NewModel(db *sql.DB) Model {
	return Model{
		Database: db,
		loading:  true,
	}
}

func sortCommands(cmds []TerminalCommand) {
	slices.SortFunc(cmds, func(a, b TerminalCommand) int {
		// Both have been used: sort by LastUsed descending
		if a.LastUsed > 0 && b.LastUsed > 0 {
			if c := cmp.Compare(b.LastUsed, a.LastUsed); c != 0 {
				return c
			}
		}
		// Only one has been used: used command comes first
		if a.LastUsed > 0 {
			return -1
		}
		if b.LastUsed > 0 {
			return 1
		}
		// Neither has been used: sort by CreatedAt descending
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

func (m Model) Init() tea.Cmd {
	return loadCommandsCmd(m.Database)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case commandsLoadedMsg:
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.AllCmds = msg.cmds
			if m.CmdSelected >= len(m.AllCmds) {
				m.CmdSelected = max(0, len(m.AllCmds)-1)
			}
		}
		return m, nil

	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit

		case "r":
			m.loading = true
			m.err = nil
			return m, loadCommandsCmd(m.Database)

		case "up", "k":
			if m.CmdSelected > 0 {
				m.CmdSelected--
			}

		case "down", "j":
			if m.CmdSelected < len(m.AllCmds)-1 {
				m.CmdSelected++
			}

		case "enter":
			if len(m.AllCmds) > 0 {
				selected := m.AllCmds[m.CmdSelected]
				if m.Database != nil {
					_ = litedb.UpdateLastUsed(m.Database, selected.ID)
				}
				return m, tea.Quit
			}
		}
	}

	return m, nil
}

func (m Model) View() tea.View {
	if m.loading {
		return tea.NewView("Loading commands...\n")
	}

	if m.err != nil {
		return tea.NewView(errorStyle.Render(fmt.Sprintf("Error loading commands: %v\n", m.err)) + "\nPress r to retry or q to quit.\n")
	}

	if len(m.AllCmds) == 0 {
		return tea.NewView("No commands found. Press r to refresh or q to quit.\n")
	}

	var b strings.Builder
	b.WriteString("Select a command:\n\n")

	for i, cmd := range m.AllCmds {
		status := "never used"
		if cmd.LastUsed > 0 {
			status = "last used " + time.Unix(cmd.LastUsed, 0).Format("Jan 02 15:04")
		}
		meta := metaStyle.Render(" (" + status + ")")

		if i == m.CmdSelected {
			name := selectedNameStyle.Render("> " + cmd.Name)
			b.WriteString(name + meta + "\n")
		} else {
			name := normalNameStyle.Render("  " + cmd.Name)
			b.WriteString(name + meta + "\n")
		}

		desc := descStyle.Render(cmd.Description)
		b.WriteString(desc + "\n\n")
	}

	b.WriteString("↑/↓: navigate • enter: run • r: refresh • q: quit\n")

	return tea.NewView(b.String())
}
