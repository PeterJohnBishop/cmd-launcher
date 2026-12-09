// Package tui implements the terminal user interface
package tui

import (
	"cmp"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"runtime"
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

type commandDeletedMsg struct {
	err error
}

type commandSpawnedMsg struct {
	name string
	err  error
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

	linesPerCommand  = 3
	searchInputWidth = 36
)

type Model struct {
	Database     *sql.DB
	CmdSelected  int
	AllCmds      []TerminalCommand
	FilteredCmds []TerminalCommand
	selectedCmd  *TerminalCommand

	// Search state
	searchInput textinput.Model
	searching   bool

	// Layout & scrolling
	viewport     viewport.Model
	windowWidth  int
	windowHeight int
	ready        bool

	// Focus, edit & form state
	focusIndex int
	inputs     []textinput.Model // 0: Name, 1: Description, 2: Execute
	editingID  *int64
	formErr    string
	statusMsg  string

	// Delete confirmation state
	deletingCmd      *TerminalCommand
	deleteConfirmYes bool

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

	statusStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#50FA7B")).
			Bold(true)

	scrollHintStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#666666"))

	searchBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#444444")).
			Padding(0, 1)

	searchBoxActiveStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("#FF69B4")).
				Padding(0, 1)

	formBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#444444")).
			Padding(0, 1)

	formBoxActiveStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("#FF69B4")).
				Padding(0, 1)

	deleteBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#FF5555")).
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

	dangerButtonStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#FFFFFF")).
				Background(lipgloss.Color("#FF5555")).
				Bold(true).
				Padding(0, 2)
)

func newStyledInput(placeholder string, charLimit, width int) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.CharLimit = charLimit
	ti.Prompt = ""
	ti.SetWidth(width)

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
	searchInput := newStyledInput("Press / to search commands...", 64, searchInputWidth)
	nameInput := newStyledInput("e.g., Deploy Staging", 64, 48)
	descInput := newStyledInput("e.g., Build and push container to staging", 128, 48)
	execInput := newStyledInput("e.g., docker compose up -d --build", 256, 48)

	vp := viewport.New(viewport.WithWidth(68), viewport.WithHeight(10))

	m := Model{
		Database:    db,
		searchInput: searchInput,
		viewport:    vp,
		focusIndex:  focusList,
		inputs:      []textinput.Model{nameInput, descInput, execInput},
		loading:     true,
	}
	m.syncInputWidths()
	return m
}

// SelectedCommand returns the command chosen for in-place execution (Shift+Enter),
// or nil if the user quit or launched commands in new terminals.
func (m Model) SelectedCommand() *TerminalCommand {
	return m.selectedCmd
}

func (m Model) appWidth() int {
	lockedWidth := 9 + 1 + searchInputWidth + 18 + 4
	if m.windowWidth > 0 && m.windowWidth < lockedWidth {
		return max(36, m.windowWidth)
	}
	return lockedWidth
}

func (m *Model) syncInputWidths() {
	w := m.appWidth()

	sWidth := max(14, w-32)
	m.searchInput.SetWidth(sWidth)

	fWidth := max(16, w-19)
	for i := range m.inputs {
		m.inputs[i].SetWidth(fWidth)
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

func saveOrUpdateCommandCmd(db *sql.DB, editID *int64, name, desc, execStr string) tea.Cmd {
	return func() tea.Msg {
		if db == nil {
			return commandSavedMsg{err: fmt.Errorf("database connection is nil")}
		}
		var err error
		if editID != nil {
			err = litedb.UpdateCommand(db, *editID, name, desc, execStr)
		} else {
			err = litedb.SaveCommand(db, name, desc, execStr)
		}
		return commandSavedMsg{err: err}
	}
}

func deleteCommandCmd(db *sql.DB, id int64) tea.Cmd {
	return func() tea.Msg {
		if db == nil {
			return commandDeletedMsg{err: fmt.Errorf("database connection is nil")}
		}
		err := litedb.DeleteCommand(db, id)
		return commandDeletedMsg{err: err}
	}
}

// spawnNewTerminalCmd updates last_used and launches the command in a detached terminal window.
func spawnNewTerminalCmd(db *sql.DB, target TerminalCommand) tea.Cmd {
	return func() tea.Msg {
		if db != nil {
			_ = litedb.UpdateLastUsed(db, target.ID)
		}
		err := launchInNewTerminal(target.Execute)
		return commandSpawnedMsg{name: target.Name, err: err}
	}
}

func launchInNewTerminal(commandStr string) error {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "sh"
	}

	switch runtime.GOOS {
	case "windows":
		// Prefer Windows Terminal if available, fallback to cmd start
		if _, err := exec.LookPath("wt"); err == nil {
			return exec.Command("wt", "new-tab", "cmd", "/K", commandStr).Start()
		}
		return exec.Command("cmd", "/C", "start", "cmd", "/K", commandStr).Start()

	case "darwin":
		escaped := strings.ReplaceAll(commandStr, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `"`, `\"`)
		script := fmt.Sprintf(`tell application "Terminal" to do script "%s"`, escaped)
		return exec.Command("osascript", "-e", script).Start()

	default:
		// Linux / BSD: check $TERMINAL first, then common terminal emulators
		candidates := []string{}
		if envTerm := os.Getenv("TERMINAL"); envTerm != "" {
			candidates = append(candidates, envTerm)
		}
		candidates = append(candidates,
			"ghostty",
			"kitty",
			"alacritty",
			"foot",
			"wezterm",
			"x-terminal-emulator",
			"gnome-terminal",
			"konsole",
			"xterm",
		)

		for _, bin := range candidates {
			path, err := exec.LookPath(bin)
			if err != nil {
				continue
			}

			var cmd *exec.Cmd
			switch bin {
			case "wezterm":
				cmd = exec.Command(path, "start", "--", shell, "-ic", commandStr)
			case "gnome-terminal":
				cmd = exec.Command(path, "--", shell, "-ic", commandStr)
			default:
				// ghostty, kitty, alacritty, foot, konsole, xterm all accept -e
				cmd = exec.Command(path, "-e", shell, "-ic", commandStr)
			}

			if err := cmd.Start(); err == nil {
				go func() { _ = cmd.Wait() }()
				return nil
			}
		}
		return fmt.Errorf("no supported terminal emulator found (set $TERMINAL)")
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

func (m *Model) applyFilter() {
	query := strings.ToLower(strings.TrimSpace(m.searchInput.Value()))
	if query == "" {
		m.FilteredCmds = m.AllCmds
	} else {
		var matches []TerminalCommand
		for _, c := range m.AllCmds {
			if strings.Contains(strings.ToLower(c.Name), query) ||
				strings.Contains(strings.ToLower(c.Description), query) ||
				strings.Contains(strings.ToLower(c.Execute), query) {
				matches = append(matches, c)
			}
		}
		m.FilteredCmds = matches
	}

	if m.CmdSelected >= len(m.FilteredCmds) {
		m.CmdSelected = max(0, len(m.FilteredCmds)-1)
	}
}

func (m *Model) startSearch() tea.Cmd {
	m.searching = true
	m.focusIndex = focusList
	for i := range m.inputs {
		m.inputs[i].Blur()
	}
	cmd := m.searchInput.Focus()
	m.syncViewport()
	return cmd
}

func (m *Model) stopSearch(clearQuery bool) {
	m.searching = false
	m.searchInput.Blur()
	if clearQuery {
		m.searchInput.SetValue("")
		m.applyFilter()
	}
	m.syncViewport()
}

func (m *Model) setFocus(idx int) tea.Cmd {
	m.focusIndex = idx
	if m.searching {
		m.searching = false
		m.searchInput.Blur()
	}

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
	m.editingID = nil
	m.formErr = ""
}

func (m *Model) startEdit(cmd TerminalCommand) tea.Cmd {
	id := cmd.ID
	m.editingID = &id
	m.formErr = ""
	m.inputs[0].SetValue(cmd.Name)
	m.inputs[1].SetValue(cmd.Description)
	m.inputs[2].SetValue(cmd.Execute)
	return m.setFocus(focusName)
}

func (m *Model) recalculateLayout() {
	if m.windowHeight == 0 {
		return
	}

	m.syncInputWidths()
	w := m.appWidth()

	searchHeight := lipgloss.Height(m.renderSearchBar())
	bottomHeight := lipgloss.Height(m.renderBottomSection())
	chromeHeight := searchHeight + bottomHeight + 6
	if m.err != nil || m.statusMsg != "" {
		chromeHeight += 2
	}

	vpHeight := max(3, m.windowHeight-chromeHeight)

	m.viewport.SetWidth(w)
	m.viewport.SetHeight(vpHeight)
	m.syncViewport()
}

func (m *Model) syncViewport() {
	m.viewport.SetContent(m.renderCommandList())
	m.ensureSelectedVisible()
}

func (m *Model) ensureSelectedVisible() {
	if len(m.FilteredCmds) == 0 || m.viewport.Height() <= 0 {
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

		m.recalculateLayout()
		return m, nil

	case commandsLoadedMsg:
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.AllCmds = msg.cmds
			m.applyFilter()
		}

		if len(m.AllCmds) == 0 && m.focusIndex == focusList && !m.searching {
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
		m.statusMsg = "Command saved."
		m.loading = true
		cmd := m.setFocus(focusList)
		return m, tea.Batch(cmd, loadCommandsCmd(m.Database))

	case commandDeletedMsg:
		m.deletingCmd = nil
		if msg.err != nil {
			m.err = fmt.Errorf("delete failed: %w", msg.err)
			m.recalculateLayout()
			return m, nil
		}
		m.statusMsg = "Command deleted."
		m.loading = true
		return m, loadCommandsCmd(m.Database)

	case commandSpawnedMsg:
		if msg.err != nil {
			m.err = fmt.Errorf("launch failed: %w", msg.err)
			m.statusMsg = ""
			m.recalculateLayout()
			return m, nil
		}
		m.err = nil
		m.statusMsg = fmt.Sprintf("Launched %q in new terminal", msg.name)
		// Reload list silently so last_used timestamps & sort order stay fresh
		return m, loadCommandsCmd(m.Database)

	case tea.KeyPressMsg:
		key := msg.String()

		if key == "ctrl+c" {
			m.selectedCmd = nil
			return m, tea.Quit
		}

		// --- Branch 0: Delete Confirmation Modal is Active ---
		if m.deletingCmd != nil {
			switch key {
			case "y", "Y":
				targetID := m.deletingCmd.ID
				m.deletingCmd = nil
				m.loading = true
				return m, deleteCommandCmd(m.Database, targetID)

			case "n", "N", "esc":
				m.deletingCmd = nil
				m.recalculateLayout()
				return m, nil

			case "left", "h":
				m.deleteConfirmYes = true
				return m, nil

			case "right", "l":
				m.deleteConfirmYes = false
				return m, nil

			case "tab", "shift+tab":
				m.deleteConfirmYes = !m.deleteConfirmYes
				return m, nil

			case "enter":
				if m.deleteConfirmYes {
					targetID := m.deletingCmd.ID
					m.deletingCmd = nil
					m.loading = true
					return m, deleteCommandCmd(m.Database, targetID)
				}
				m.deletingCmd = nil
				m.recalculateLayout()
				return m, nil
			}
			return m, nil
		}

		// --- Branch 1: Search Input is Active ---
		if m.searching {
			switch key {
			case "esc":
				m.stopSearch(true)
				return m, nil

			case "enter", "down":
				m.stopSearch(false)
				return m, nil

			case "tab":
				m.stopSearch(false)
				return m, m.setFocus(focusName)
			}

			var cmd tea.Cmd
			m.searchInput, cmd = m.searchInput.Update(msg)
			m.CmdSelected = 0
			m.applyFilter()
			m.syncViewport()
			return m, cmd
		}

		// Tab / Shift+Tab cycles focus across list -> inputs -> Save/Edit -> Clear
		switch key {
		case "tab":
			next := (m.focusIndex + 1) % totalFocusStates
			if next == focusList && len(m.FilteredCmds) == 0 {
				next = focusName
			}
			return m, m.setFocus(next)

		case "shift+tab":
			prev := (m.focusIndex - 1 + totalFocusStates) % totalFocusStates
			if prev == focusList && len(m.FilteredCmds) == 0 {
				prev = focusClearBtn
			}
			return m, m.setFocus(prev)
		}

		// --- Branch 2: Command List is Focused ---
		if m.focusIndex == focusList {
			switch key {
			case "/":
				return m, m.startSearch()

			case "esc":
				if m.searchInput.Value() != "" {
					m.searchInput.SetValue("")
					m.applyFilter()
					m.syncViewport()
				}
				return m, nil

			case "q":
				m.selectedCmd = nil
				return m, tea.Quit

			case "r":
				m.loading = true
				m.err = nil
				m.statusMsg = ""
				return m, loadCommandsCmd(m.Database)

			case "e":
				if len(m.FilteredCmds) > 0 {
					cmd := m.startEdit(m.FilteredCmds[m.CmdSelected])
					m.recalculateLayout()
					return m, cmd
				}
				return m, nil

			case "d":
				if len(m.FilteredCmds) > 0 {
					target := m.FilteredCmds[m.CmdSelected]
					if m.editingID != nil && *m.editingID == target.ID {
						m.clearForm()
					}
					m.deletingCmd = &target
					m.deleteConfirmYes = false
					m.recalculateLayout()
				}
				return m, nil

			case "up", "k":
				if m.CmdSelected > 0 {
					m.CmdSelected--
					m.syncViewport()
				} else {
					return m, m.startSearch()
				}
				return m, nil

			case "down", "j":
				if m.CmdSelected < len(m.FilteredCmds)-1 {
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
				m.CmdSelected = min(len(m.FilteredCmds)-1, m.CmdSelected+max(1, m.viewport.Height()/linesPerCommand))
				m.syncViewport()
				return m, nil

			case "enter":
				// Run in a new terminal window and keep the launcher open
				if len(m.FilteredCmds) > 0 {
					selected := m.FilteredCmds[m.CmdSelected]
					return m, spawnNewTerminalCmd(m.Database, selected)
				}
				return m, nil

			case "shift+enter", "alt+enter":
				// Exit the launcher and run in the current terminal
				if len(m.FilteredCmds) > 0 {
					selected := m.FilteredCmds[m.CmdSelected]
					m.selectedCmd = &selected
					if m.Database != nil {
						_ = litedb.UpdateLastUsed(m.Database, selected.ID)
					}
					return m, tea.Quit
				}
				return m, nil
			}
		}

		// --- Branch 3: Form is Focused ---
		switch key {
		case "esc":
			if m.editingID != nil {
				m.clearForm()
			}
			if len(m.FilteredCmds) > 0 {
				cmd := m.setFocus(focusList)
				m.recalculateLayout()
				return m, cmd
			}

		case "up":
			prev := m.focusIndex - 1
			if prev == focusList && len(m.FilteredCmds) == 0 {
				return m, m.startSearch()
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
				return m, saveOrUpdateCommandCmd(m.Database, m.editingID, name, desc, execStr)
			}
		}
	}

	// Forward remaining keystrokes to the active v2 textinput
	if m.focusIndex >= focusName && m.focusIndex <= focusExecute {
		inputIdx := m.focusIndex - 1
		var cmd tea.Cmd
		m.inputs[inputIdx], cmd = m.inputs[inputIdx].Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m Model) renderSearchBar() string {
	w := m.appWidth()

	label := blurredLabelStyle.Render("/ Search:")
	if m.searching {
		label = focusedLabelStyle.Render("/ Search:")
	}

	var status string
	if len(m.AllCmds) > 0 {
		if m.searchInput.Value() != "" {
			status = scrollHintStyle.Render(fmt.Sprintf(" (%d/%d)", len(m.FilteredCmds), len(m.AllCmds)))
		} else if m.viewport.TotalLineCount() > m.viewport.Height() {
			status = scrollHintStyle.Render(fmt.Sprintf(" (%d/%d)", m.CmdSelected+1, len(m.FilteredCmds)))
		}
	}

	content := label + " " + m.searchInput.View() + status
	if m.searching {
		return searchBoxActiveStyle.Width(w).Render(content)
	}
	return searchBoxStyle.Width(w).Render(content)
}

func (m Model) renderCommandList() string {
	if len(m.AllCmds) == 0 {
		return descStyle.Render("No commands saved yet. Add one below!")
	}
	if len(m.FilteredCmds) == 0 {
		return descStyle.Render(fmt.Sprintf("No commands matching %q.", m.searchInput.Value()))
	}

	var b strings.Builder
	for i, cmd := range m.FilteredCmds {
		status := "never used"
		if cmd.LastUsed > 0 {
			status = "last used " + time.Unix(cmd.LastUsed, 0).Format("Jan 02 15:04")
		}
		meta := metaStyle.Render(" (" + status + ")")

		if m.focusIndex == focusList && !m.searching && m.deletingCmd == nil && i == m.CmdSelected {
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

		if i < len(m.FilteredCmds)-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (m Model) renderDeleteConfirm() string {
	w := m.appWidth()

	var b strings.Builder
	prompt := fmt.Sprintf("Delete this command? (%s)", m.deletingCmd.Name)
	b.WriteString(errorStyle.Render(prompt) + "\n\n")

	yesBtn := buttonStyle.Render("Yes (y)")
	noBtn := buttonStyle.Render("No (n)")

	if m.deleteConfirmYes {
		yesBtn = dangerButtonStyle.Render("[ Yes (y) ]")
	} else {
		noBtn = focusedButtonStyle.Render("[ No (n) ]")
	}

	b.WriteString("  " + yesBtn + "   " + noBtn + "\n")
	return deleteBoxStyle.Width(w).Render(b.String())
}

func (m Model) renderForm() string {
	w := m.appWidth()

	var form strings.Builder
	if m.editingID != nil {
		form.WriteString(focusedLabelStyle.Render("Edit Command") + "\n\n")
	} else {
		form.WriteString("Add New Command\n\n")
	}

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

	primaryLabel := "Save"
	if m.editingID != nil {
		primaryLabel = "Edit"
	}

	saveBtn := buttonStyle.Render(primaryLabel)
	if m.focusIndex == focusSaveBtn {
		saveBtn = focusedButtonStyle.Render("[ " + primaryLabel + " ]")
	}

	clearLabel := "Clear"
	if m.editingID != nil {
		clearLabel = "Cancel / Clear"
	}

	clearBtn := buttonStyle.Render(clearLabel)
	if m.focusIndex == focusClearBtn {
		clearBtn = focusedButtonStyle.Render("[ " + clearLabel + " ]")
	}

	form.WriteString("  " + saveBtn + "   " + clearBtn + "\n")

	if m.formErr != "" {
		form.WriteString("\n" + errorStyle.Render("  "+m.formErr) + "\n")
	}

	if m.focusIndex > focusList {
		return formBoxActiveStyle.Width(w).Render(form.String())
	}
	return formBoxStyle.Width(w).Render(form.String())
}

func (m Model) renderBottomSection() string {
	if m.deletingCmd != nil {
		return m.renderDeleteConfirm()
	}
	return m.renderForm()
}

func (m Model) View() tea.View {
	if m.loading {
		return tea.NewView("Loading commands...\n")
	}

	var b strings.Builder

	if m.err != nil {
		b.WriteString(errorStyle.Render(fmt.Sprintf("Error: %v", m.err)) + "\n\n")
	} else if m.statusMsg != "" {
		b.WriteString(statusStyle.Render("✓ "+m.statusMsg) + "\n\n")
	}

	b.WriteString(m.renderSearchBar() + "\n\n")
	b.WriteString(m.viewport.View() + "\n\n")
	b.WriteString(m.renderBottomSection() + "\n\n")

	// Two-line context-sensitive footer
	if m.deletingCmd != nil {
		b.WriteString("←/→: select • enter: confirm\n")
		b.WriteString("y: delete • n/esc: cancel")
	} else if m.searching {
		b.WriteString("↑/↓/enter: browse matches • /: search\n")
		b.WriteString("esc: clear search • tab: add form • ctrl+c: quit")
	} else if m.focusIndex == focusList {
		line1 := "↑/↓: navigate • enter: new term • shift+enter: here • /: search"
		if m.searchInput.Value() != "" {
			line1 += " • esc: clear"
		}
		b.WriteString(line1 + "\n")
		b.WriteString("e: edit • d: delete • tab: add form • r: refresh • q: quit")
	} else if m.editingID != nil {
		b.WriteString("tab/shift+tab: next/prev field • enter: save changes\n")
		b.WriteString("esc: cancel edit • ctrl+c: quit")
	} else {
		b.WriteString("tab/shift+tab: next/prev field • enter: submit/activate\n")
		b.WriteString("esc: back to list • ctrl+c: quit")
	}

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}
