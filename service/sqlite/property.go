package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/imagvfx/forge"
)

func createPropertiesTable(tx *sql.Tx) error {
	_, err := tx.Exec(`
		CREATE TABLE IF NOT EXISTS properties (
			id INTEGER PRIMARY KEY,
			entry_id INTEGER,
			default_id INTEGER NOT NULL,
			val TEXT NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			FOREIGN KEY (entry_id) REFERENCES entries (id),
			FOREIGN KEY (default_id) REFERENCES default_properties (id),
			UNIQUE (entry_id, default_id)
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`CREATE INDEX IF NOT EXISTS index_properties_entry_id ON properties (entry_id)`)
	return err
}

func EntryProperties(db *sql.DB, ctx context.Context, path string) ([]*forge.Property, error) {
	if path == "" {
		return nil, fmt.Errorf("entry path not specified")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	props, err := entryProperties(tx, ctx, path)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	sort.Slice(props, func(i, j int) bool {
		return props[i].Name < props[j].Name
	})
	return props, nil
}

func entryProperties(tx *sql.Tx, ctx context.Context, path string) ([]*forge.Property, error) {
	return findProperties(tx, ctx, forge.PropertyFinder{EntryPath: &path})
}

// findProperties finds the properties that match find.
// It ignores nil fields of find.
func findProperties(tx *sql.Tx, ctx context.Context, find forge.PropertyFinder) ([]*forge.Property, error) {
	keys := make([]string, 0)
	vals := make([]any, 0)
	if find.Name != nil {
		keys = append(keys, "default_properties.name=?")
		vals = append(vals, *find.Name)
	}
	if len(find.Names) != 0 {
		keys = append(keys, "default_properties.name IN (?"+strings.Repeat(", ?", len(find.Names)-1)+")")
		for _, name := range find.Names {
			vals = append(vals, name)
		}
	}
	if find.EntryID != nil {
		keys = append(keys, "entries.id=?")
		vals = append(vals, *find.EntryID)
	}
	if len(find.EntryIDs) != 0 {
		keys = append(keys, "entries.id IN (?"+strings.Repeat(", ?", len(find.EntryIDs)-1)+")")
		for _, id := range find.EntryIDs {
			vals = append(vals, id)
		}
	}
	if find.EntryPath != nil {
		keys = append(keys, "entries.path=?")
		vals = append(vals, *find.EntryPath)
	}
	if find.DefaultID != nil {
		keys = append(keys, "default_properties.id=?")
		vals = append(vals, *find.DefaultID)
	}
	if find.Materialized {
		keys = append(keys, "properties.id IS NOT NULL")
	}
	where := ""
	if len(keys) != 0 {
		where = "WHERE " + strings.Join(keys, " AND ")
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT
			COALESCE(properties.id, 0),
			default_properties.name,
			default_properties.type,
			COALESCE(properties.val, default_properties.value),
			properties.updated_at,
			entries.created_at,
			entries.path
		FROM entries
		JOIN default_properties ON entries.type_id = default_properties.entry_type_id
		LEFT JOIN properties ON properties.entry_id = entries.id AND properties.default_id = default_properties.id
		`+where,
		vals...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	props := make([]*forge.Property, 0)
	for rows.Next() {
		p := &forge.Property{}
		var updated sql.NullTime
		var created Time
		err := rows.Scan(
			&p.ID,
			&p.Name,
			&p.Type,
			&p.RawValue,
			&updated,
			&created,
			&p.EntryPath,
		)
		if err != nil {
			return nil, fmt.Errorf("find properties: %w", err)
		}
		// Select updated_at and created_at separately so go-sqlite3 keeps TIMESTAMP parsing.
		p.UpdatedAt = updated.Time
		if !updated.Valid {
			p.UpdatedAt = time.Time(created)
		}
		if p.ID == 0 && p.RawValue != "" && needsDefaultValidation(p) {
			p.Value = p.RawValue
			err = validateProperty(tx, ctx, p, nil)
			if err != nil {
				p.ValueError = err
				props = append(props, p)
				continue
			}
		}
		evalProperty(tx, ctx, p)
		props = append(props, p)
	}
	return props, nil
}

// needsDefaultValidation reports whether a default property value needs
// conversion from user format to raw DB format before evaluation.
// Types like text are excluded because their raw format matches and validateText
// queries user settings, which can recurse back into findProperties.
func needsDefaultValidation(p *forge.Property) bool {
	if p.Name == ".predefined_sub_entries" {
		return true
	}
	switch p.Type {
	case "user", "entry_path", "entry_name", "entry_link", "tag":
		return true
	}
	return false
}

func GetProperty(db *sql.DB, ctx context.Context, path, name string) (*forge.Property, error) {
	if path == "" {
		return nil, fmt.Errorf("property path not specified")
	}
	if name == "" {
		return nil, fmt.Errorf("property name not specified")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	p, err := getProperty(tx, ctx, path, name)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return p, nil
}

func getProperty(tx *sql.Tx, ctx context.Context, path, name string) (*forge.Property, error) {
	props, err := findProperties(tx, ctx, forge.PropertyFinder{EntryPath: &path, Name: &name})
	if err != nil {
		return nil, err
	}
	if len(props) == 0 {
		return nil, forge.NotFound("property not found: %v.%v", path, name)
	}
	p := props[0]
	return p, nil
}

// UpdateProperties updates properties of entries efficiently, by grouping them in a transaction.
// If there's an error, all changes are reverted.
func UpdateProperties(db *sql.DB, ctx context.Context, upds []forge.PropertyUpdater) error {
	tx, err := beginWrite(db, ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if len(upds) == 0 {
		return nil
	}
	for _, upd := range upds {
		if upd.EntryPath == "" {
			return fmt.Errorf("property path not specified")
		}
		if upd.Name == "" {
			return fmt.Errorf("property name not specified")
		}
	}
	for _, upd := range upds {
		err := updateProperty(tx, ctx, upd)
		if err != nil {
			return fmt.Errorf("%v %v: %w", upd.EntryPath, upd.Name, err)
		}
	}
	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}

func UpdateProperty(db *sql.DB, ctx context.Context, upd forge.PropertyUpdater) error {
	if upd.EntryPath == "" {
		return fmt.Errorf("property path not specified")
	}
	if upd.Name == "" {
		return fmt.Errorf("property name not specified")
	}
	tx, err := beginWrite(db, ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = updateProperty(tx, ctx, upd)
	if err != nil {
		return err
	}
	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}

// setProperty updates a property of an entry only, and logs it as the action.
// Use updateProperty, unless its current version should stay as it is.
func setProperty(tx *sql.Tx, ctx context.Context, upd forge.PropertyUpdater, action string) error {
	var deferredErr error
	err := userWrite(tx, ctx, upd.EntryPath)
	if err != nil {
		e := &forge.UnauthorizedError{}
		if !errors.As(err, &e) {
			return err
		}
		deferredErr = err
	}
	old, err := getProperty(tx, ctx, upd.EntryPath, upd.Name)
	if err != nil {
		return err
	}
	if deferredErr != nil {
		// check whether the context user is property_owner.
		// if so, allow update.
		ctxUser := forge.UserNameFromContext(ctx)
		entType, err := getEntryType(tx, ctx, upd.EntryPath)
		if err != nil {
			return err
		}
		gl, err := getGlobal(tx, ctx, entType, "property_owner")
		if err != nil {
			e := &forge.NotFoundError{}
			if !errors.As(err, &e) {
				return err
			}
			return deferredErr
		}
		for _, ln := range strings.Split(gl.Value, "\n") {
			// eg. "undistort_resolution: match.assignee"
			// each owner of a property should be defined on its own line.
			ln = strings.TrimSpace(ln)
			if ln == "" {
				continue
			}
			prop, owner, ok := strings.Cut(ln, ":")
			if !ok {
				continue
			}
			prop = strings.TrimSpace(prop)
			if prop != upd.Name {
				continue
			}
			owner = strings.TrimSpace(owner)
			sub, userProp, ok := strings.Cut(owner, ".")
			if !ok {
				continue
			}
			subPath := path.Join(upd.EntryPath, sub)
			p, err := getProperty(tx, ctx, subPath, userProp)
			if err != nil {
				e := &forge.NotFoundError{}
				if !errors.As(err, &e) {
					return err
				}
				// subPath does not exist.
				continue
			}
			if p.Value != ctxUser {
				continue
			}
			// the user has the right to update.
			deferredErr = nil
			break
		}
		if deferredErr != nil {
			return deferredErr
		}
	}
	p := &forge.Property{EntryPath: upd.EntryPath, Name: upd.Name, Type: old.Type}
	keys := make([]string, 0)
	vals := make([]any, 0)
	if upd.Value != nil {
		p.Value = *upd.Value
		err := validateProperty(tx, ctx, p, old)
		if err != nil {
			return err
		}
		if p.RawValue != old.RawValue {
			keys = append(keys, "val=?")
			vals = append(vals, p.RawValue)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	if old.ID == 0 {
		ent, err := getEntry(tx, ctx, upd.EntryPath)
		if err != nil {
			return err
		}
		d, err := getDefaultProperty(tx, ctx, ent.Type, upd.Name)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO properties (
				entry_id,
				default_id,
				val,
				updated_at
			)
			VALUES (?, ?, ?, ?)
		`,
			ent.ID,
			d.ID,
			p.RawValue,
			time.Now().UTC(),
		)
		if err != nil {
			return err
		}
	} else {
		keys = append(keys, "updated_at=?")
		vals = append(vals, time.Now().UTC())
		vals = append(vals, old.ID) // for where clause
		result, err := tx.ExecContext(ctx, `
			UPDATE properties
			SET `+strings.Join(keys, ", ")+`
			WHERE id=?
		`,
			vals...,
		)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("want 1 property affected, got %v", n)
		}
	}
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return forge.Unauthorized("context user unspecified")
	}
	err = addLog(tx, ctx, &forge.Log{
		EntryPath: p.EntryPath,
		User:      user,
		Action:    action,
		Category:  "property",
		Name:      p.Name,
		Type:      p.Type,
		Value:     p.Value,
	})
	if err != nil {
		return err
	}
	if p.Name == "assignee" && p.Value != "" {
		assignee := p.Value
		_, err := getAccess(tx, ctx, p.EntryPath, assignee)
		if err != nil {
			e := &forge.NotFoundError{}
			if !errors.As(err, &e) {
				return err
			}
			a := &forge.Access{
				EntryPath: p.EntryPath,
				Name:      assignee,
				Value:     "rw",
			}
			return addAccess(tx, ctx, a)
		}
		mode := "rw"
		upd := forge.AccessUpdater{
			EntryPath: p.EntryPath,
			Name:      assignee,
			Value:     &mode,
		}
		return updateAccess(tx, ctx, upd)
	}
	return nil
}

func deleteProperty(tx *sql.Tx, ctx context.Context, path, name string) error {
	err := userWrite(tx, ctx, path)
	if err != nil {
		return err
	}
	_, err = getEntry(tx, ctx, path)
	if err != nil {
		return err
	}
	p, err := getProperty(tx, ctx, path, name)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		DELETE FROM properties
		WHERE id=?
	`,
		p.ID,
	)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("want 1 property affected, got %v", n)
	}
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return forge.Unauthorized("context user unspecified")
	}
	err = addLog(tx, ctx, &forge.Log{
		EntryPath: p.EntryPath,
		User:      user,
		Action:    "delete",
		Category:  "property",
		Name:      p.Name,
		Type:      p.Type,
	})
	if err != nil {
		return err
	}
	return nil
}
