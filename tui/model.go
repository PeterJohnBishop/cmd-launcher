// Package tui implements the terminal user interface
package tui

import (
	tea "charm.land/bubbletea/v2"
)

// store common commands and run them from one place

type Model struct{}

func NewModel() Model {
	return Model{}
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return nil, nil
}

func (m Model) View() tea.View {
	return tea.NewView("tui")
}
