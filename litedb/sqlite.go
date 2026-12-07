// Package litedb provides fast local storage for the tui
package litedb

import (
	"database/sql"

	_ "modernc.org/sqlite"
)

type Command struct {
	ID          int
	Name        string
	Description string
	Command     string
	Timestamp   int64
	CreatedAt   int64
}

func InitDB() (*sql.DB, error) {
	db, err := sql.Open("sqlite", "./app.db")
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		return nil, err
	}

	return db, nil
}

// CreateCommandTable creates the 'commands' table
func CreateCommandTable(db *sql.DB) error {
	query := `
		CREATE TABLE IF NOT EXISTS commands (
			id INTEGER PRIMARY KEY AUTOINCREMENT
			name TEXT NOT NULL UNIQUE,
			description TEXT,
			ceated_at INTEGER NOT NULL DEFAULT (unixepoch())
		)
	`
	if _, err := db.Exec(query); err != nil {
		return err
	}

	return nil
}

// SaveCommand writes a new command to the commands table
func SaveCommand(db *sql.DB, name, description, command string) error {
	query := `
		INSERT INTO commands (name, description, command) VALUES (?, ?, ?)
	`
	_, err := db.Exec(query, name, description, command)
	if err != nil {
		return err
	}
	return nil
}

// ListCommands fetches a list of all commands in the commands table
func ListCommands(db *sql.DB) ([]Command, error) {
	var cmds []Command
	query := `
		SELECT id, name, description, command, ceated_at FROM commands
	`
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var cmd Command
		if err := rows.Scan(&cmd.ID, &cmd.Name, &cmd.Description, &cmd.Command, &cmd.CreatedAt); err != nil {
			return nil, err
		}
		cmds = append(cmds, cmd)
	}

	return cmds, rows.Err()
}

// UpdateCommand updates a command in the commands table
func UpdateCommand(db *sql.DB, id int64, name, description, command string) error {
	query := `
		UPDATE commands SET name = ?, description = ?, command = ? WHERE id = ?
	`
	res, err := db.Exec(query, name, description, command, id)
	if err != nil {
		return err
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return sql.ErrNoRows // Or a custom "command not found" error
	}

	return err
}

// DelectCommand deletes a command from the commands table
func DelectCommand(db *sql.DB, id int64) error {
	query := `
		DELETE FROM commands WHERE id = ?
	`
	_, err := db.Exec(query, id)
	return err
}
