package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"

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

	if err := litedb.CreateCommandTable(db); err != nil {
		_ = db.Close()
		fmt.Fprintf(os.Stderr, "Failed to create commands table: %v\n", err)
		os.Exit(1)
	}

	p := tea.NewProgram(tui.NewModel(db))
	finalModel, err := p.Run()
	_ = db.Close()
	if err != nil {
		fmt.Fprintf(os.Stderr, "TUI error: %v\n", err)
		os.Exit(1)
	}

	m, ok := finalModel.(tui.Model)
	if !ok {
		return
	}

	cmdToRun := m.SelectedCommand()
	if cmdToRun == nil {
		return
	}

	fmt.Printf("Running [%s]: %s\n\n", cmdToRun.Name, cmdToRun.Execute)
	if err := replaceWithShellCommand(cmdToRun.Execute); err != nil {
		fmt.Fprintf(os.Stderr, "Command failed: %v\n", err)
		os.Exit(1)
	}
}

func replaceWithShellCommand(commandStr string) error {
	if runtime.GOOS == "windows" {
		cmd := exec.Command("cmd", "/C", commandStr)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}

	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "sh"
	}

	shellPath, err := exec.LookPath(shell)
	if err != nil {
		return err
	}

	// Replaces the launcher process in-place with the target command
	return syscall.Exec(shellPath, []string{shell, "-c", commandStr}, os.Environ())
}
