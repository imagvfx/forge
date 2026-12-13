package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/imagvfx/forge"
)

// sessionLifetime matches the default lifetime of a securecookie value.
// Older rows are removed when a new session is added.
const sessionLifetime = 30 * 24 * time.Hour

func createSessionsTable(tx *sql.Tx) error {
	_, err := tx.Exec(`
		CREATE TABLE IF NOT EXISTS sessions (
			id TEXT PRIMARY KEY,
			user TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL
		)
	`)
	return err
}

// AddSession adds a login session of the user and returns its id.
func AddSession(db *sql.DB, ctx context.Context, user string) (string, error) {
	if user == "" {
		return "", fmt.Errorf("user not specified")
	}
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	id := hex.EncodeToString(b)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE created_at < ?`, now.Add(-sessionLifetime))
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO sessions (id, user, created_at) VALUES (?, ?, ?)`, id, user, now)
	if err != nil {
		return "", err
	}
	err = tx.Commit()
	if err != nil {
		return "", err
	}
	return id, nil
}

// CheckSession returns nil if the session is alive and belongs to the user.
// It returns forge.NotFoundError otherwise.
func CheckSession(db *sql.DB, ctx context.Context, id, user string) error {
	var owner string
	err := db.QueryRowContext(ctx, `SELECT user FROM sessions WHERE id = ?`, id).Scan(&owner)
	if err == sql.ErrNoRows {
		return forge.NotFound("session not found")
	}
	if err != nil {
		return err
	}
	if owner != user {
		return forge.NotFound("session not found")
	}
	return nil
}

// DeleteSession deletes the session, so it cannot be used anymore.
func DeleteSession(db *sql.DB, ctx context.Context, id string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	return err
}
