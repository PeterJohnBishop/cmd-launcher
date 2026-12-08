package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"

	tea "charm.land/bubbletea/v2"
	"github.com/peterjohnbishop/cmd-launcher/litedb"
	"github.com/peterjohnbishop/cmd-launcher/tui"
)

func main() {
	db, err := litedb.InitDB()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open database: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := litedb.CreateCommandTable(db); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create commands table: %v\n", err)
		os.Exit(1)
	}

	p := tea.NewProgram(tui.NewModel(db))
	finalModel, err := p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "TUI error: %v\n", err)
		os.Exit(1)
	}

	m, ok := finalModel.(tui.Model)
	if !ok {
		return
	}

	// 4. Run the command after the TUI has restored the terminal
	fmt.Printf("Running [%s]: %s\n\n", m.AllCmds[m.CmdSelected].Name, m.AllCmds[m.CmdSelected].Execute)
	if err := runShellCommand(m.AllCmds[m.CmdSelected].Execute); err != nil {
		fmt.Fprintf(os.Stderr, "Command failed: %v\n", err)
		os.Exit(1)
	}
}

func runShellCommand(commandStr string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", commandStr)
	} else {
		shell := os.Getenv("SHELL")
		if shell == "" {
			shell = "sh"
		}
		cmd = exec.Command(shell, "-c", commandStr)
	}

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}
