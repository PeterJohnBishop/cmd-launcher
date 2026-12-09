// Package litedb provides fast local storage for the tui
package litedb

import (
	"database/sql"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

type Command struct {
	ID          int
	Name        string
	Description string
	Execute     string
	CreatedAt   int64
	LastUsed    sql.NullInt64
}

func InitDB() (*sql.DB, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}

	appDir := filepath.Join(configDir, "cmd-launcher")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		return nil, err
	}

	dbPath := filepath.Join(appDir, "app.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		return nil, err
	}

	return db, nil
}

// CreateCommandTable creates the 'commands' table
func CreateCommandTable(db *sql.DB) error {
	query := `
		CREATE TABLE IF NOT EXISTS commands (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			description TEXT,
			execute TEXT NOT NULL,
			created_at INTEGER NOT NULL DEFAULT (unixepoch()),
			last_used INTEGER
		)
	`
	if _, err := db.Exec(query); err != nil {
		return err
	}

	return nil
}

// SaveCommand writes a new command to the commands table
func SaveCommand(db *sql.DB, name, description, execute string) error {
	query := `
		INSERT INTO commands (name, description, execute) VALUES (?, ?, ?)
	`
	_, err := db.Exec(query, name, description, execute)
	if err != nil {
		return err
	}
	return nil
}

// ListCommands fetches a list of all commands in the commands table
func ListCommands(db *sql.DB) ([]Command, error) {
	var cmds []Command
	query := `
		SELECT id, name, description, execute, created_at, last_used FROM commands
	`
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var cmd Command
		if err := rows.Scan(&cmd.ID, &cmd.Name, &cmd.Description, &cmd.Execute, &cmd.CreatedAt, &cmd.LastUsed); err != nil {
			return nil, err
		}
		cmds = append(cmds, cmd)
	}

	return cmds, rows.Err()
}

// UpdateCommand updates a command in the commands table
func UpdateCommand(db *sql.DB, id int64, name, description, execute string) error {
	query := `
		UPDATE commands SET name = ?, description = ?, execute = ? WHERE id = ?
	`
	res, err := db.Exec(query, name, description, execute, id)
	if err != nil {
		return err
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// UpdateLastUsed sets the last_used timestamp of a command to the current Unix time
func UpdateLastUsed(db *sql.DB, id int64) error {
	query := `
		UPDATE commands SET last_used = unixepoch() WHERE id = ?
	`
	res, err := db.Exec(query, id)
	if err != nil {
		return err
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// DeleteCommand deletes a command from the commands table
func DeleteCommand(db *sql.DB, id int64) error {
	query := `
		DELETE FROM commands WHERE id = ?
	`
	_, err := db.Exec(query, id)
	return err
}
