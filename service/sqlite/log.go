package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/imagvfx/forge"
)

func createLogsTable(tx *sql.Tx) error {
	_, err := tx.Exec(`
		CREATE TABLE IF NOT EXISTS logs (
			id INTEGER PRIMARY KEY,
			ctx_id TEXT NOT NULL,
			entry_id INTEGER,
			user TEXT NOT NULL,
			action TEXT NOT NULL,
			ctg TEXT NOT NULL,
			name TEXT NOT NULL,
			typ TEXT NOT NULL,
			val TEXT NOT NULL,
			time TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (entry_id) REFERENCES entries (id)
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`ALTER TABLE logs ADD COLUMN ctx_id TEXT NOT NULL DEFAULT ''`)
	if err != nil {
		if !strings.Contains(err.Error(), "duplicate column name") {
			return err
		}
	}
	_, err = tx.Exec(`CREATE INDEX IF NOT EXISTS index_logs_entry_id ON logs (entry_id)`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`CREATE INDEX IF NOT EXISTS index_logs_user ON logs (user)`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`CREATE INDEX IF NOT EXISTS index_logs_ctx_id ON logs (ctx_id)`)
	return err
}

func FindLogs(db *sql.DB, ctx context.Context, find forge.LogFinder) ([]*forge.Log, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	props, err := findLogs(tx, ctx, find)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return props, nil
}

// EntryLogs returns the logs of an entry.
func EntryLogs(db *sql.DB, ctx context.Context, path string) ([]*forge.Log, error) {
	if path == "" {
		return nil, fmt.Errorf("log path not specified")
	}
	return FindLogs(db, ctx, forge.LogFinder{EntryPath: &path})
}

// findLogs finds the logs that match find.
// It ignores nil fields of find.
func findLogs(tx *sql.Tx, ctx context.Context, find forge.LogFinder) ([]*forge.Log, error) {
	keys := make([]string, 0)
	vals := make([]any, 0)
	if find.ContextID != nil {
		keys = append(keys, "logs.ctx_id=?")
		vals = append(vals, *find.ContextID)
	}
	if find.EntryPath != nil {
		keys = append(keys, "entries.path=?")
		vals = append(vals, *find.EntryPath)
	}
	if find.Category != nil {
		keys = append(keys, "logs.ctg=?")
		vals = append(vals, *find.Category)
	}
	if find.Name != nil {
		keys = append(keys, "logs.name=?")
		vals = append(vals, *find.Name)
	}
	where := ""
	if len(keys) != 0 {
		where = "WHERE " + strings.Join(keys, " AND ")
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT
			logs.id,
			logs.ctx_id,
			entries.path,
			logs.user,
			logs.action,
			logs.ctg,
			logs.name,
			logs.typ,
			logs.val,
			logs.time
		FROM logs
		LEFT JOIN entries ON logs.entry_id = entries.id
		`+where,
		vals...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	logs := make([]*forge.Log, 0)
	for rows.Next() {
		l := &forge.Log{}
		err := rows.Scan(
			&l.ID,
			&l.ContextID,
			&l.EntryPath,
			&l.User,
			&l.Action,
			&l.Category,
			&l.Name,
			&l.Type,
			&l.Value,
			&l.When,
		)
		if err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	return logs, nil
}

// ContextLogs returns the logs of a context, of the entries the user can read.
func ContextLogs(db *sql.DB, ctx context.Context, ctxID string) ([]*forge.Log, error) {
	if ctxID == "" {
		// Old logs have no context, so it would return all of them.
		return nil, fmt.Errorf("context id not specified")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	logs, err := findLogs(tx, ctx, forge.LogFinder{ContextID: &ctxID})
	if err != nil {
		return nil, err
	}
	access := newAccessCache(ctx)
	readable := make([]*forge.Log, 0, len(logs))
	for _, l := range logs {
		mode, err := access.mode(tx, ctx, l.EntryPath)
		if err != nil {
			return nil, err
		}
		if mode == nil {
			continue
		}
		readable = append(readable, l)
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return readable, nil
}

func GetLogs(db *sql.DB, ctx context.Context, path, ctg, name string) ([]*forge.Log, error) {
	if path == "" {
		return nil, fmt.Errorf("log path not specified")
	}
	if ctg == "" {
		return nil, fmt.Errorf("log ctg not specified")
	}
	if name == "" {
		return nil, fmt.Errorf("log name not specified")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	log, err := getLogs(tx, ctx, path, ctg, name)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return log, nil
}

func getLogs(tx *sql.Tx, ctx context.Context, path, ctg, name string) ([]*forge.Log, error) {
	logs, err := findLogs(tx, ctx, forge.LogFinder{
		EntryPath: &path,
		Category:  &ctg,
		Name:      &name,
	})
	if err != nil {
		return nil, err
	}
	if len(logs) == 0 {
		return nil, forge.NotFound("log not found")
	}
	return logs, nil
}

func addLog(tx *sql.Tx, ctx context.Context, l *forge.Log) error {
	entryID, err := getEntryID(tx, ctx, l.EntryPath)
	if err != nil {
		return err
	}
	ctxID := forge.ContextIDFromContext(ctx)
	result, err := tx.ExecContext(ctx, `
		INSERT INTO logs (
			ctx_id,
			entry_id,
			user,
			action,
			ctg,
			name,
			typ,
			val
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`,
		ctxID,
		entryID,
		l.User,
		l.Action,
		l.Category,
		l.Name,
		l.Type,
		l.Value,
	)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	l.ID = int(id)
	return nil
}
