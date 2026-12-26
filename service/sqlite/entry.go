package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/imagvfx/forge"
)

func createEntriesTable(tx *sql.Tx) error {
	_, err := tx.Exec(`
		CREATE TABLE IF NOT EXISTS entries (
			id INTEGER PRIMARY KEY,
			parent_id INTEGER,
			path TEXT NOT NULL UNIQUE,
			type_id INTEGER NOT NULL,
			created_at TIMESTAMP NOT NULL,
			archived BOOLEAN NOT NULL,
			FOREIGN KEY (parent_id) REFERENCES entries (id),
			FOREIGN KEY (type_id) REFERENCES entry_types (id)
		)
	`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`ALTER TABLE entries ADD COLUMN archived NOT NULL DEFAULT false`)
	if err != nil {
		if !strings.Contains(err.Error(), "duplicate column name") {
			return err
		}
	}
	_, err = tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS index_entries_path ON entries (path)`)
	if err != nil {
		return err
	}
	// The archived index made search skip the path index, so drop it.
	_, err = tx.Exec(`DROP INDEX IF EXISTS index_entries_archived`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`CREATE INDEX IF NOT EXISTS index_entries_type_id ON entries (type_id)`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`CREATE INDEX IF NOT EXISTS index_entries_parent_id ON entries (parent_id)`)
	return err
}

func addRootEntry(tx *sql.Tx) error {
	_, err := tx.Exec(`
		INSERT OR IGNORE INTO entries
			(id, path, type_id, created_at, archived)
		VALUES
			(?, ?, ?, ?, ?)
	`,
		1, "/", 1, time.Now().UTC(), false, // sqlite IDs are 1 based
	)
	if err != nil {
		return err
	}
	return nil
}

func FindEntries(db *sql.DB, ctx context.Context, find forge.EntryFinder) ([]*forge.Entry, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return nil, forge.Unauthorized("context user unspecified")
	}
	if !find.Archived {
		find.Archived, err = getUserSettingShowArchived(tx, ctx, user)
		if err != nil {
			return nil, err
		}
	}
	ents, err := findEntries(tx, ctx, find)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return ents, nil
}

// SubEntries returns the direct children of an entry.
func SubEntries(db *sql.DB, ctx context.Context, path string) ([]*forge.Entry, error) {
	if path == "" {
		return nil, fmt.Errorf("entry path not specified")
	}
	return FindEntries(db, ctx, forge.EntryFinder{ParentPath: &path})
}

// ParentEntries returns the parents of an entry, from the root down.
// It does not include the entry itself.
func ParentEntries(db *sql.DB, ctx context.Context, path string) ([]*forge.Entry, error) {
	if path == "" {
		return nil, fmt.Errorf("entry path not specified")
	}
	ents, err := FindEntries(db, ctx, forge.EntryFinder{ChildPath: &path})
	if err != nil {
		return nil, err
	}
	sort.Slice(ents, func(i, j int) bool {
		return ents[i].Path < ents[j].Path
	})
	return ents, nil
}

// maxFindPaths is the most paths of a list that one query looks up.
// SQLite limits the variables of a query, and joins at most 500 SELECTs, which
// AncestorPaths uses one of for each path.
const maxFindPaths = 500

// findEntries finds the entries that match find, in the order of their IDs.
// It ignores nil fields of find.
// The path lists can be of any size, as it splits long ones into many queries.
func findEntries(tx *sql.Tx, ctx context.Context, find forge.EntryFinder) ([]*forge.Entry, error) {
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return nil, forge.Unauthorized("context user unspecified")
	}
	access := newAccessCache(ctx)
	ents := make([]*forge.Entry, 0)
	for _, paths := range splitPaths(find.Paths) {
		for _, parents := range splitPaths(find.ParentPaths) {
			for _, ancestors := range splitPaths(find.AncestorPaths) {
				// Keep find as it is, as the loops read its lists again.
				part := find
				part.Paths = paths
				part.ParentPaths = parents
				part.AncestorPaths = ancestors
				found, err := queryEntries(tx, ctx, access, part)
				if err != nil {
					return nil, err
				}
				ents = append(ents, found...)
			}
		}
	}
	// An entry is found again when its ancestors are in different chunks.
	slices.SortFunc(ents, func(a, b *forge.Entry) int {
		return a.ID - b.ID
	})
	ents = slices.CompactFunc(ents, func(a, b *forge.Entry) bool {
		return a.ID == b.ID
	})
	err := loadEntryProperties(tx, ctx, ents, find.Properties)
	if err != nil {
		return nil, err
	}
	return ents, nil
}

// splitPaths splits paths into chunks for a query.
// It keeps a short list as it is, as nil and empty lists mean different things.
func splitPaths(paths []string) [][]string {
	if len(paths) <= maxFindPaths {
		return [][]string{paths}
	}
	return slices.Collect(slices.Chunk(paths, maxFindPaths))
}

// queryEntries finds the entries that match find with one query.
// It does not load their properties.
func queryEntries(tx *sql.Tx, ctx context.Context, access *accessCache, find forge.EntryFinder) ([]*forge.Entry, error) {
	keys := make([]string, 0)
	vals := make([]any, 0)
	joins := make([]string, 0)
	if !find.Archived {
		keys = append(keys, "NOT entries.archived")
	}
	if find.ID != nil {
		keys = append(keys, "entries.id=?")
		vals = append(vals, *find.ID)
	}
	if find.Path != nil {
		keys = append(keys, "entries.path=?")
		vals = append(vals, *find.Path)
	}
	if find.Paths != nil {
		qs := []string{}
		for _, p := range find.Paths {
			qs = append(qs, "?")
			vals = append(vals, p)
		}
		keys = append(keys, "entries.path IN ("+strings.Join(qs, ", ")+")")
	}
	if find.ParentPath != nil {
		keys = append(keys, "parents.path=?")
		vals = append(vals, *find.ParentPath)
		joins = append(joins, "LEFT JOIN entries AS parents ON entries.parent_id = parents.id")
	}
	if find.ParentPaths != nil {
		qs := []string{}
		for _, p := range find.ParentPaths {
			qs = append(qs, "?")
			vals = append(vals, p)
		}
		keys = append(keys, "parents.path IN ("+strings.Join(qs, ", ")+")")
		joins = append(joins, "LEFT JOIN entries AS parents ON entries.parent_id = parents.id")
	}
	if find.AncestorPath != nil {
		// Bind the whole pattern, so GLOB can use the path index.
		// The ? keeps the root from matching as its own sub entry.
		keys = append(keys, "entries.path GLOB ?")
		vals = append(vals, strings.TrimSuffix(*find.AncestorPath, "/")+"/?*")
	}
	if find.AncestorPaths != nil {
		// Each subquery searches the path index on its own, while GLOBs joined
		// with OR make SQLite scan every entry.
		globs := make([]string, 0, len(find.AncestorPaths))
		for _, p := range find.AncestorPaths {
			globs = append(globs, "SELECT id FROM entries WHERE path GLOB ?")
			vals = append(vals, p+"/*")
		}
		keys = append(keys, "entries.id IN ("+strings.Join(globs, " UNION ALL ")+")")
	}
	if find.ChildPath != nil {
		if *find.ChildPath != "/" {
			keys = append(keys, "(? GLOB entries.path || '/*' OR entries.path='/')")
			vals = append(vals, *find.ChildPath)
		} else {
			// root has no parent entry
			keys = append(keys, "FALSE")
		}
	}
	if find.Types != nil {
		qs := []string{}
		for _, typ := range find.Types {
			qs = append(qs, "?")
			vals = append(vals, typ)
		}
		keys = append(keys, "entry_types.name IN ("+strings.Join(qs, ", ")+")")
	}
	where := ""
	if len(keys) != 0 {
		where = "WHERE " + strings.Join(keys, " AND ")
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT
			entries.id,
			entries.path,
			entry_types.name,
			entries.archived,
			entries.created_at,
			(SELECT time FROM logs WHERE logs.entry_id=entries.id ORDER BY id DESC LIMIT 1),
			thumbnails.id
		FROM entries
		`+strings.Join(joins, "\n")+`
		LEFT JOIN entry_types ON entries.type_id = entry_types.id
		LEFT JOIN thumbnails ON entries.id = thumbnails.entry_id
		`+where+`
	`,
		vals...,
	)
	if err != nil {
		return nil, fmt.Errorf("find entries: %w", err)
	}
	defer rows.Close()
	ents := make([]*forge.Entry, 0)
	for rows.Next() {
		e := &forge.Entry{}
		created := Time{}
		updated := sql.NullTime{}
		var thumbID *int
		err := rows.Scan(
			&e.ID,
			&e.Path,
			&e.Type,
			&e.Archived,
			&created,
			&updated,
			&thumbID,
		)
		if err != nil {
			return nil, err
		}
		e.CreatedAt = time.Time(created)
		e.UpdatedAt = updated.Time
		if !updated.Valid {
			e.UpdatedAt = e.CreatedAt
		}
		if thumbID != nil {
			e.HasThumbnail = true
		}
		err = access.read(tx, ctx, e.Path)
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return nil, err
			}
			// userRead returns forge.NotFoundError
			// because the user doesn't have permission to see the entry.
			continue
		}
		ents = append(ents, e)
	}
	return ents, nil
}

// loadEntryProperties fills the entries' properties.
// It loads only the named properties when names is not empty.
func loadEntryProperties(tx *sql.Tx, ctx context.Context, ents []*forge.Entry, names []string) error {
	// Load properties in chunks to keep the query under SQLite's variable limit.
	entByPath := make(map[string]*forge.Entry)
	ids := make([]int, 0, len(ents))
	for _, e := range ents {
		e.Property = make(map[string]*forge.Property)
		entByPath[e.Path] = e
		ids = append(ids, e.ID)
	}
	for len(ids) != 0 {
		n := min(len(ids), 500)
		props, err := findProperties(tx, ctx, forge.PropertyFinder{EntryIDs: ids[:n], Names: names})
		if err != nil {
			return err
		}
		for _, p := range props {
			entByPath[p.EntryPath].Property[p.Name] = p
		}
		ids = ids[n:]
	}
	return nil
}

func CountAllSubEntries(db *sql.DB, ctx context.Context, path string) (int, error) {
	if path == "" {
		return 0, fmt.Errorf("entry path not specified")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	err = userRead(tx, ctx, path)
	if err != nil {
		return 0, err
	}
	n, err := countAllSubEntries(tx, ctx, path)
	if err != nil {
		return 0, err
	}
	err = tx.Commit()
	if err != nil {
		return 0, err
	}
	return n, nil
}

func countAllSubEntries(tx *sql.Tx, ctx context.Context, path string) (int, error) {
	if path == "/" {
		path = ""
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT COUNT(*) FROM entries WHERE path GLOB ?`,
		path+"/*",
	)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return 0, err
		}
	}
	var n int
	err = rows.Scan(&n)
	if err != nil {
		return 0, err
	}
	return n, nil
}

func GetEntry(db *sql.DB, ctx context.Context, path string) (*forge.Entry, error) {
	if path == "" {
		return nil, fmt.Errorf("entry path not specified")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ent, err := getEntry(tx, ctx, path)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return ent, nil
}

func getEntry(tx *sql.Tx, ctx context.Context, path string) (*forge.Entry, error) {
	ents, err := findEntries(tx, ctx, forge.EntryFinder{Path: &path, Archived: true})
	if err != nil {
		return nil, err
	}
	if len(ents) == 0 {
		return nil, forge.NotFound("entry not found: %v", path)
	}
	return ents[0], nil
}

// HasThumbnails reports whether the entry of each path has a thumbnail.
// It returns forge.NotFoundError when an entry is missing or not readable.
func HasThumbnails(db *sql.DB, ctx context.Context, paths []string) (map[string]bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Read paths in chunks to keep the query under SQLite's variable limit.
	access := newAccessCache(ctx)
	has := make(map[string]bool)
	for i := 0; i < len(paths); i += 500 {
		chunk := paths[i:min(i+500, len(paths))]
		err := hasThumbnails(tx, ctx, access, chunk, has)
		if err != nil {
			return nil, err
		}
	}
	for _, p := range paths {
		if _, ok := has[p]; !ok {
			return nil, forge.NotFound("entry not found: %v", p)
		}
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return has, nil
}

// hasThumbnails records in has whether each readable entry of the paths has a thumbnail.
func hasThumbnails(tx *sql.Tx, ctx context.Context, access *accessCache, paths []string, has map[string]bool) error {
	vals := make([]any, 0, len(paths))
	for _, p := range paths {
		vals = append(vals, p)
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT entries.path, thumbnails.id IS NOT NULL
		FROM entries
		LEFT JOIN thumbnails ON entries.id = thumbnails.entry_id
		WHERE entries.path IN (?`+strings.Repeat(", ?", len(paths)-1)+`)
	`,
		vals...,
	)
	if err != nil {
		return fmt.Errorf("find thumbnails: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var path string
		var thumb bool
		err := rows.Scan(&path, &thumb)
		if err != nil {
			return err
		}
		err = access.read(tx, ctx, path)
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return err
			}
			continue
		}
		has[path] = thumb
	}
	return rows.Err()
}

func getEntryByID(tx *sql.Tx, ctx context.Context, id int) (*forge.Entry, error) {
	ents, err := findEntries(tx, ctx, forge.EntryFinder{ID: &id, Archived: true})
	if err != nil {
		return nil, err
	}
	if len(ents) == 0 {
		return nil, forge.NotFound("entry not found: %v", id)
	}
	return ents[0], nil
}

func getEntryID(tx *sql.Tx, ctx context.Context, path string) (int, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM entries WHERE path=?", path)
	if err != nil {
		return -1, err
	}
	defer rows.Close()
	if !rows.Next() {
		return -1, forge.NotFound("entry not found: %v", path)
	}
	var id int
	err = rows.Scan(&id)
	if err != nil {
		return -1, err
	}
	return id, nil
}

func getEntryType(tx *sql.Tx, ctx context.Context, path string) (string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT entry_types.name
		FROM entries
		LEFT JOIN entry_types ON entries.type_id=entry_types.id
		WHERE entries.path=?`,
		path,
	)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	if !rows.Next() {
		return "", forge.NotFound("entry not found: %v", path)
	}
	var typ string
	err = rows.Scan(&typ)
	if err != nil {
		return "", err
	}
	return typ, nil
}

func AddEntry(db *sql.DB, ctx context.Context, e *forge.Entry) error {
	if e.Path == "" {
		return fmt.Errorf("entry path not specified")
	}
	tx, err := beginWrite(db, ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = addEntryR(tx, ctx, e)
	if err != nil {
		return err
	}
	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}

// checkEntryName checks that name has only the characters allowed in an entry name.
func checkEntryName(name string) error {
	validChars := strings.Join([]string{
		"abcdefghijklmnopqrstuvwxyz",
		"ABCDEFGHIJKLMNOPQRSTUVWXYZ",
		"0123456789",
		"_-",
	}, "")
	for _, r := range name {
		if !strings.ContainsRune(validChars, r) {
			return fmt.Errorf("entry name has invalid character '%v'", string(r))
		}
	}
	return nil
}

func addEntryR(tx *sql.Tx, ctx context.Context, e *forge.Entry) error {
	e.Path = path.Clean(e.Path)
	if e.Path == "/" {
		return fmt.Errorf("root entry cannot be created or deleted by user")
	}
	e.Path = strings.TrimSuffix(e.Path, "/")
	// Check and apply the type if it is a predefined sub entry of the parent.
	parentPath := filepath.Dir(e.Path)
	entName := filepath.Base(e.Path)
	err := checkEntryName(entName)
	if err != nil {
		return fmt.Errorf("%w: %v", err, e.Path)
	}
	parent, err := getEntry(tx, ctx, parentPath)
	if err != nil {
		return fmt.Errorf("check parent: %v", err)
	}
	_, err = getEntry(tx, ctx, e.Path)
	if err == nil {
		return fmt.Errorf("entry exists: %v", e.Path)
	}
	if e.Type == "" {
		// '.sub_entry_types' property should have only one sub entry type to fill the type.
		subTypes, err := getProperty(tx, ctx, parentPath, ".sub_entry_types")
		if err != nil {
			var e *forge.NotFoundError
			if errors.As(err, &e) {
				return fmt.Errorf("cannot guess entry type: '.sub_entry_types' property not exist on entry: %v", parentPath)
			} else {
				return err
			}
		}
		toks := strings.Split(subTypes.Value, ",")
		if len(toks) != 1 {
			return fmt.Errorf("cannot guess entry type: multiple sub entry types defined on entry: %v", parentPath)
		}
		firstType := strings.TrimSpace(toks[0])
		if firstType == "" {
			return fmt.Errorf("cannot guess entry type: no sub entry type defined on entry: %v", parentPath)
		}
		e.Type = firstType
	}
	predefinedValue := ""
	predefined, err := getProperty(tx, ctx, parent.Path, ".predefined_sub_entries")
	if err != nil {
		var e *forge.NotFoundError
		if !errors.As(err, &e) {
			return err
		}
		// find in the globals
		predefinedGlobal, err := getGlobal(tx, ctx, parent.Type, "predefined_sub_entries")
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return err
			}
		} else {
			predefinedValue = predefinedGlobal.Value
		}
	} else {
		predefinedValue = predefined.Value
	}
	if predefinedValue != "" {
		predefinedType := ""
		for _, sub := range strings.Split(predefinedValue, ",") {
			sub = strings.TrimSpace(sub)
			toks := strings.Split(sub, ":")
			if len(toks) != 2 {
				// It's an error, but let's just continue.
				continue
			}
			subName := strings.TrimSpace(toks[0])
			subType := strings.TrimSpace(toks[1])
			if subName == "*" || subName == entName {
				// Star (*) is a catch-all name.
				predefinedType = subType
				break
			}
		}
		if predefinedType != "" {
			baseType := strings.Split(predefinedType, ".")[0]
			if e.Type != baseType {
				return fmt.Errorf("cannot create predefined sub entry %v as type %v, should be %v", entName, e.Type, baseType)
			}
			e.Type = predefinedType
		}
	}
	err = addEntry(tx, ctx, e)
	if err != nil {
		return err
	}
	entTypes := make([]string, 0)
	if strings.Contains(e.Type, ".") {
		baseType := strings.Split(e.Type, ".")[0]
		entTypes = append(entTypes, baseType, e.Type)
	} else {
		entTypes = append(entTypes, e.Type)
	}
	seenEnv := make(map[string]bool)
	seenAcc := make(map[string]bool)
	for _, entType := range entTypes {
		// Base-type defaults are resolved on read; only override types need materialized values.
		if strings.Contains(entType, ".") {
			defProps, err := findDefaultProperties(tx, ctx, forge.DefaultFinder{EntryType: &entType})
			if err != nil {
				return err
			}
			for _, d := range defProps {
				upd := forge.PropertyUpdater{
					EntryPath: e.Path,
					Name:      d.Name,
					Value:     &d.Value,
				}
				err := updateProperty(tx, ctx, upd)
				if err != nil {
					return err
				}
			}
		}
		defEnvs, err := findDefaultEnvirons(tx, ctx, forge.DefaultFinder{EntryType: &entType})
		if err != nil {
			return err
		}
		for _, d := range defEnvs {
			if !seenEnv[d.Name] {
				denv := &forge.Property{
					EntryPath: e.Path,
					Name:      d.Name,
					Type:      d.Type,
					Value:     d.Value,
				}
				err := addEnviron(tx, ctx, denv)
				if err != nil {
					return err
				}
				seenEnv[d.Name] = true
			} else {
				upd := forge.PropertyUpdater{
					EntryPath: e.Path,
					Name:      d.Name,
					Value:     &d.Value,
				}
				err := updateEnviron(tx, ctx, upd)
				if err != nil {
					return err
				}
			}
		}
		defAccs, err := findDefaultAccessList(tx, ctx, forge.DefaultFinder{EntryType: &entType})
		if err != nil {
			return err
		}
		for _, d := range defAccs {
			if !seenAcc[d.Name] {
				dacc := &forge.Access{
					EntryPath: e.Path,
					Name:      d.Name,
					Type:      d.Type,
					Value:     d.Value,
				}
				err := addAccess(tx, ctx, dacc)
				if err != nil {
					return err
				}
				seenAcc[d.Name] = true
			} else {
				upd := forge.AccessUpdater{
					EntryPath: e.Path,
					Name:      d.Name,
					Value:     &d.Value,
				}
				err := updateAccess(tx, ctx, upd)
				if err != nil {
					return err
				}
			}
		}
	}
	defSubs, err := findDefaultSubEntries(tx, ctx, forge.DefaultFinder{EntryType: &e.Type})
	if err != nil {
		return err
	}
	for _, d := range defSubs {
		de := &forge.Entry{
			Path: filepath.Join(e.Path, d.Name),
			Type: d.Type,
		}
		err = addEntryR(tx, ctx, de)
		if err != nil {
			return err
		}
	}
	return nil
}

func addEntry(tx *sql.Tx, ctx context.Context, e *forge.Entry) error {
	if e.Path == "" {
		return fmt.Errorf("path unspecified")
	}
	if e.Path == "/" {
		return fmt.Errorf("cannot create root path")
	}
	if !strings.HasPrefix(e.Path, "/") {
		return fmt.Errorf("path is not started with /")
	}
	baseType := strings.Split(e.Type, ".")[0]
	typeID, err := getEntryTypeID(tx, ctx, baseType)
	if err != nil {
		return err
	}
	parent := filepath.Dir(e.Path)
	err = userWrite(tx, ctx, parent)
	if err != nil {
		return err
	}
	p, err := getEntry(tx, ctx, parent)
	if err != nil {
		return err
	}
	result, err := tx.Exec(`
		INSERT INTO entries (
			path,
			type_id,
			parent_id,
			created_at,
			archived
		)
		VALUES (?, ?, ?, ?, ?)
	`,
		e.Path,
		typeID,
		p.ID,
		time.Now().UTC(),
		false,
	)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	e.ID = int(id)
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return forge.Unauthorized("context user unspecified")
	}
	err = addLog(tx, ctx, &forge.Log{
		EntryPath: e.Path,
		User:      user,
		Action:    "create",
		Category:  "entry",
		Name:      e.Path,
		Type:      e.Type,
	})
	if err != nil {
		return err
	}
	return nil
}

func RenameEntry(db *sql.DB, ctx context.Context, path, newName string) error {
	if path == "" {
		return fmt.Errorf("entry path not specified")
	}
	if newName == "" {
		return fmt.Errorf("new entry name not specified")
	}
	tx, err := beginWrite(db, ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = renameEntry(tx, ctx, path, newName)
	if err != nil {
		return err
	}
	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}

func renameEntry(tx *sql.Tx, ctx context.Context, path, newName string) error {
	// Renaming an entry affects its sub entries too,
	// so check the arguments strictly.
	if path == "" {
		return fmt.Errorf("need a path for rename")
	}
	if path == "/" {
		return fmt.Errorf("cannot rename root entry")
	}
	if !strings.HasPrefix(path, "/") {
		return fmt.Errorf("entry path should be started with /")
	}
	if strings.HasSuffix(path, "/") {
		return fmt.Errorf("entry path shouldn't be ended with /")
	}
	if newName == "" {
		return fmt.Errorf("need a new name for rename")
	}
	base := filepath.Base(path)
	if newName == base {
		return nil
	}
	err := checkEntryName(newName)
	if err != nil {
		return fmt.Errorf("%w: %v", err, newName)
	}
	parent := filepath.Dir(path)
	if path == "/" {
		// the result is a slash (/), but it should be an empty string.
		parent = ""
	}
	err = userWrite(tx, ctx, parent)
	if err != nil {
		return err
	}
	newPath := filepath.Join(parent, newName)
	_, err = getEntry(tx, ctx, newPath)
	if err != nil {
		var e *forge.NotFoundError
		if !errors.As(err, &e) {
			return err
		}
	} else {
		return fmt.Errorf("rename target path already exists: %v", newPath)
	}
	err = updateEntryPath(tx, ctx, path, newPath)
	if err != nil {
		return err
	}
	// Let's log only for the entry (not for sub entries).
	// This might be changed in the future.
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return forge.Unauthorized("context user unspecified")
	}
	err = addLog(tx, ctx, &forge.Log{
		EntryPath: newPath,
		User:      user,
		Action:    "rename",
		Category:  "entry",
		Name:      newName,
	})
	if err != nil {
		return err
	}
	// the entry itself is renamed,
	// now do it for all its sub entries.
	like := path + `/*`
	rows, err := tx.QueryContext(ctx, `
		SELECT
			path
		FROM entries
		WHERE path GLOB ?
	`,
		like,
	)
	if err != nil {
		return err
	}
	subEnts := make([]string, 0)
	defer rows.Close()
	for rows.Next() {
		var path string
		err := rows.Scan(
			&path,
		)
		if err != nil {
			return err
		}
		subEnts = append(subEnts, path)
	}
	for _, subEntPath := range subEnts {
		newSubEntPath := strings.Replace(subEntPath, path, newPath, 1)
		err := updateEntryPath(tx, ctx, subEntPath, newSubEntPath)
		if err != nil {
			return err
		}
	}
	return nil
}

func updateEntryPath(tx *sql.Tx, ctx context.Context, path, newPath string) error {
	result, err := tx.ExecContext(ctx, `
		UPDATE entries
		SET path=?
		WHERE path=?
	`,
		newPath,
		path,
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
	return nil
}

func ArchiveEntry(db *sql.DB, ctx context.Context, path string) error {
	if path == "" {
		return fmt.Errorf("entry path not specified")
	}
	tx, err := beginWrite(db, ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = archiveEntry(tx, ctx, path)
	if err != nil {
		return err
	}
	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}

func archiveEntry(tx *sql.Tx, ctx context.Context, path string) error {
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return forge.Unauthorized("context user unspecified")
	}
	err := userWrite(tx, ctx, path)
	if err != nil {
		return err
	}
	toks := strings.Split(path, "/")
	if len(toks) != 2 {
		return fmt.Errorf("archive support only for root branches: %v", path)
	}
	if toks[0] != "" || toks[1] == "" {
		return fmt.Errorf("archive support only for root branches: %v", path)
	}
	_, err = getEntry(tx, ctx, path)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE entries
		SET archived=1
		WHERE path=? OR path GLOB ?
	`,
		path,
		path+"/*",
	)
	if err != nil {
		return err
	}
	return nil
}

func UnarchiveEntry(db *sql.DB, ctx context.Context, path string) error {
	if path == "" {
		return fmt.Errorf("entry path not specified")
	}
	tx, err := beginWrite(db, ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = unarchiveEntry(tx, ctx, path)
	if err != nil {
		return err
	}
	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}

func unarchiveEntry(tx *sql.Tx, ctx context.Context, path string) error {
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return forge.Unauthorized("context user unspecified")
	}
	err := userWrite(tx, ctx, path)
	if err != nil {
		return err
	}
	toks := strings.Split(path, "/")
	if len(toks) != 2 {
		return fmt.Errorf("unarchive applies only for root branches: %v", path)
	}
	if toks[0] != "" || toks[1] == "" {
		return fmt.Errorf("unarchive support only for root branches: %v", path)
	}
	_, err = getEntry(tx, ctx, path)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE entries
		SET archived=0
		WHERE path=? OR path GLOB ?
	`,
		path,
		path+"/*",
	)
	if err != nil {
		return err
	}
	return nil
}

func DeleteEntry(db *sql.DB, ctx context.Context, path string) error {
	if path == "" {
		return fmt.Errorf("entry path not specified")
	}
	tx, err := beginWrite(db, ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = deleteEntry(tx, ctx, path)
	if err != nil {
		return err
	}
	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}

func deleteEntry(tx *sql.Tx, ctx context.Context, path string) error {
	// Deleting an entry can affect its sub entries,
	// so check the arguments strictly.
	if path == "" {
		return fmt.Errorf("need a path to delete")
	}
	if path == "/" {
		return fmt.Errorf("cannot delete root entry")
	}
	// The entry to delete shouldn't have sub entries.
	like := path + `/*`
	rows, err := tx.QueryContext(ctx, `
		SELECT
			path
		FROM entries
		WHERE path GLOB ?
	`,
		like,
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return fmt.Errorf("entry shouldn't have sub entries: %v", path)
	}
	if rows.Err() != nil {
		return rows.Err()
	}
	e, err := getEntry(tx, ctx, path)
	if err != nil {
		return err
	}
	err = userWrite(tx, ctx, filepath.Dir(path))
	if err != nil {
		return err
	}
	relatedTables := []string{"thumbnails", "properties", "environs", "access_controls", "logs"}
	for _, table := range relatedTables {
		stmt := fmt.Sprintf(`
			DELETE FROM %v
			WHERE entry_id=?
		`, table)
		_, err := tx.ExecContext(ctx, stmt,
			e.ID,
		)
		if err != nil {
			return err
		}
	}
	result, err := tx.Exec(`
		DELETE FROM entries
		WHERE id=?
	`,
		e.ID,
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
	return nil
}

func DeleteEntryRecursive(db *sql.DB, ctx context.Context, path string) error {
	if path == "" {
		return fmt.Errorf("entry path not specified")
	}
	tx, err := beginWrite(db, ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = deleteEntryR(tx, ctx, path)
	if err != nil {
		return err
	}
	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}

func deleteEntryR(tx *sql.Tx, ctx context.Context, path string) error {
	subEnts, err := findEntries(tx, ctx, forge.EntryFinder{ParentPath: &path, Archived: true})
	if err != nil {
		return err
	}
	for _, ent := range subEnts {
		err := deleteEntryR(tx, ctx, ent.Path)
		if err != nil {
			return err
		}
	}
	err = deleteEntry(tx, ctx, path)
	if err != nil {
		return err
	}
	return nil
}
