package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/imagvfx/forge"
)

func createGlobalsTable(tx *sql.Tx) error {
	_, err := tx.Exec(`
		CREATE TABLE IF NOT EXISTS globals (
			id INTEGER PRIMARY KEY,
			entry_type_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			type TEXT NOT NULL,
			value TEXT NOT NULL,
			FOREIGN KEY (entry_type_id) REFERENCES entry_types (id),
			UNIQUE (entry_type_id, name)
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`CREATE INDEX IF NOT EXISTS index_globals_entry_type_id ON globals (entry_type_id)`)
	return err
}

func FindGlobals(db *sql.DB, ctx context.Context, find forge.GlobalFinder) ([]*forge.Global, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	gls, err := findGlobals(tx, ctx, find)
	if err != nil {
		return nil, err
	}
	return gls, nil
}

// Globals returns the globals of an entry type.
func Globals(db *sql.DB, ctx context.Context, entryType string) ([]*forge.Global, error) {
	if entryType == "" {
		return nil, fmt.Errorf("entry type name not specified")
	}
	return FindGlobals(db, ctx, forge.GlobalFinder{EntryType: &entryType})
}

func findGlobals(tx *sql.Tx, ctx context.Context, find forge.GlobalFinder) ([]*forge.Global, error) {
	keys := make([]string, 0)
	vals := make([]any, 0)
	if find.EntryType != nil {
		keys = append(keys, "entry_types.name=?")
		vals = append(vals, *find.EntryType)
	}
	if find.Name != nil {
		keys = append(keys, "globals.name=?")
		vals = append(vals, *find.Name)
	}
	where := ""
	if len(keys) != 0 {
		where = "WHERE " + strings.Join(keys, " AND ")
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT
			entry_types.name,
			globals.name,
			globals.type,
			globals.value
		FROM globals
		LEFT JOIN entry_types ON globals.entry_type_id = entry_types.id
		`+where,
		vals...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	globals := make([]*forge.Global, 0)
	for rows.Next() {
		g := &forge.Global{}
		err := rows.Scan(
			&g.EntryType,
			&g.Name,
			&g.Type,
			&g.Value,
		)
		if err != nil {
			return nil, err
		}
		globals = append(globals, g)
	}
	return globals, nil
}

func GetGlobal(db *sql.DB, ctx context.Context, entryType, name string) (*forge.Global, error) {
	if entryType == "" {
		return nil, fmt.Errorf("entry type name not specified")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	g, err := getGlobal(tx, ctx, entryType, name)
	if err != nil {
		return nil, err
	}
	return g, nil
}

func getGlobal(tx *sql.Tx, ctx context.Context, entryType, name string) (*forge.Global, error) {
	find := forge.GlobalFinder{
		EntryType: &entryType,
		Name:      &name,
	}
	globals, err := findGlobals(tx, ctx, find)
	if len(globals) == 0 {
		return nil, forge.NotFound("global not found on %v: %v", entryType, name)
	}
	return globals[0], err
}

func AddGlobal(db *sql.DB, ctx context.Context, g *forge.Global) error {
	if g.EntryType == "" {
		return fmt.Errorf("global entry type not specified")
	}
	if g.Name == "" {
		return fmt.Errorf("global name not specified")
	}
	if g.Type == "" {
		return fmt.Errorf("global type not specified")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return forge.Unauthorized("context user unspecified")
	}
	yes, err := isAdmin(tx, ctx, user)
	if err != nil {
		return err
	}
	if !yes {
		return forge.Unauthorized("user doesn't have permission to add global: %v", user)
	}
	err = addGlobal(tx, ctx, g)
	if err != nil {
		return err
	}
	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}

func addGlobal(tx *sql.Tx, ctx context.Context, g *forge.Global) error {
	typeID, err := getEntryTypeID(tx, ctx, g.EntryType)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO globals (
			entry_type_id,
			name,
			type,
			value
		)
		VALUES (?, ?, ?, ?)
	`,
		typeID,
		g.Name,
		g.Type,
		g.Value,
	)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	g.ID = int(id)
	return nil
}

func UpdateGlobal(db *sql.DB, ctx context.Context, upd forge.GlobalUpdater) error {
	if upd.EntryType == "" {
		return fmt.Errorf("global entry type not specified")
	}
	if upd.Name == "" {
		return fmt.Errorf("global name not specified")
	}
	if upd.Type != nil && *upd.Type == "" {
		return fmt.Errorf("global type not specified")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return forge.Unauthorized("context user unspecified")
	}
	yes, err := isAdmin(tx, ctx, user)
	if err != nil {
		return err
	}
	if !yes {
		return forge.Unauthorized("user doesn't have permission to update global: %v", user)
	}
	updateGlobal(tx, ctx, upd)
	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}

func updateGlobal(tx *sql.Tx, ctx context.Context, upd forge.GlobalUpdater) error {
	keys := make([]string, 0)
	vals := make([]any, 0)
	if upd.Type != nil {
		keys = append(keys, "type=?")
		vals = append(vals, *upd.Type)
	}
	if upd.Value != nil {
		keys = append(keys, "value=?")
		vals = append(vals, *upd.Value)
	}
	if len(keys) == 0 {
		return fmt.Errorf("need at least one field to update global: %v %v", upd.EntryType, upd.Name)
	}
	typeID, err := getEntryTypeID(tx, ctx, upd.EntryType)
	if err != nil {
		return err
	}
	vals = append(vals, typeID, upd.Name) // for where clause
	_, err = tx.ExecContext(ctx, `
		UPDATE globals
		SET `+strings.Join(keys, ", ")+`
		WHERE entry_type_id=? AND name=?
	`,
		vals...,
	)
	if err != nil {
		return err
	}
	return nil
}

func DeleteGlobal(db *sql.DB, ctx context.Context, entryType, name string) error {
	if entryType == "" {
		return fmt.Errorf("global entry type not specified")
	}
	if name == "" {
		return fmt.Errorf("global name not specified")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return forge.Unauthorized("context user unspecified")
	}
	yes, err := isAdmin(tx, ctx, user)
	if err != nil {
		return err
	}
	if !yes {
		return forge.Unauthorized("user doesn't have permission to delete default: %v", user)
	}
	err = deleteGlobal(tx, ctx, entryType, name)
	if err != nil {
		return err
	}
	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}

func deleteGlobal(tx *sql.Tx, ctx context.Context, entryType, name string) error {
	typeID, err := getEntryTypeID(tx, ctx, entryType)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		DELETE FROM globals
		WHERE entry_type_id=? AND name=?
	`,
		typeID,
		name,
	)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return forge.NotFound("no such global for entry type %v: %v", entryType, name)
	}
	return nil
}
