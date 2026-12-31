package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/imagvfx/forge"
)

// copyTypes are the property types whose values mean the same on another entry,
// so they can be copied between an entry and its version.
// Others take a change as input, or can have a path relative to the entry.
var copyTypes = map[string]bool{
	"text":     true,
	"int":      true,
	"date":     true,
	"timecode": true,
	"user":     true,
	"search":   true,
}

// updateProperty updates a property of an entry.
// If the "version" property exists on the entry, and names one of its versions,
// a property that belongs to versions is updated on that version, and then copied
// to the entry.
// The same goes for an update on the current version itself.
func updateProperty(tx *sql.Tx, ctx context.Context, upd forge.PropertyUpdater) error {
	if upd.Value == nil {
		return setProperty(tx, ctx, upd, "update")
	}
	if upd.Name == "version" {
		typ, err := versionType(tx, ctx, upd.EntryPath)
		if err != nil {
			return err
		}
		if typ != "" {
			return setCurrentVersion(tx, ctx, upd, typ)
		}
	}
	names, err := versionProperties(tx, ctx, upd.EntryPath)
	if err != nil {
		return err
	}
	if slices.Contains(names, upd.Name) {
		cur, err := currentVersion(tx, ctx, upd.EntryPath)
		if err != nil {
			return err
		}
		if cur != "" {
			// It will be copied back to this entry.
			upd.EntryPath = cur
			return updateProperty(tx, ctx, upd)
		}
	}
	err = setProperty(tx, ctx, upd, "update")
	if err != nil {
		return err
	}
	if upd.EntryPath == "/" {
		return nil
	}
	parent := path.Dir(upd.EntryPath)
	names, err = versionProperties(tx, ctx, parent)
	if err != nil {
		return err
	}
	if !slices.Contains(names, upd.Name) {
		return nil
	}
	cur, err := currentVersion(tx, ctx, parent)
	if err != nil {
		return err
	}
	if cur != upd.EntryPath {
		return nil
	}
	return copyProperty(tx, ctx, cur, parent, upd.Name)
}

// SubmitVersion adds a version to an entry, fills it, and makes it the current one.
// The updates that belong to versions go to the new version, and the others to the entry.
// If there's an error, nothing is changed.
func SubmitVersion(db *sql.DB, ctx context.Context, entryPath, name string, upds []forge.PropertyUpdater) error {
	if entryPath == "" {
		return fmt.Errorf("entry path not specified")
	}
	if name == "" {
		return fmt.Errorf("version name not specified")
	}
	tx, err := beginWrite(db, ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	typ, err := versionType(tx, ctx, entryPath)
	if err != nil {
		return err
	}
	if typ == "" {
		return fmt.Errorf("entry does not use versions: %v", entryPath)
	}
	names, err := versionProperties(tx, ctx, entryPath)
	if err != nil {
		return err
	}
	ver := path.Join(entryPath, name)
	err = addEntryR(tx, ctx, &forge.Entry{Path: ver, Type: typ})
	if err != nil {
		return err
	}
	// Fill the version before it becomes current, so the entry takes the values only once.
	for _, upd := range upds {
		upd.EntryPath = entryPath
		if slices.Contains(names, upd.Name) {
			upd.EntryPath = ver
		}
		err := updateProperty(tx, ctx, upd)
		if err != nil {
			return fmt.Errorf("%v %v: %w", upd.EntryPath, upd.Name, err)
		}
	}
	err = setCurrentVersion(tx, ctx, forge.PropertyUpdater{EntryPath: entryPath, Name: "version", Value: &name}, typ)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// setCurrentVersion sets the "version" property of an entry, and copies the values of that version.
func setCurrentVersion(tx *sql.Tx, ctx context.Context, upd forge.PropertyUpdater, typ string) error {
	name := strings.TrimSpace(*upd.Value)
	if name == "" {
		return setProperty(tx, ctx, upd, "update")
	}
	if name == "." || name == ".." || strings.Contains(name, "/") {
		return fmt.Errorf("invalid version name: %v", name)
	}
	ver, err := getEntry(tx, ctx, path.Join(upd.EntryPath, name))
	if err != nil {
		return err
	}
	if ver.Type != typ {
		return fmt.Errorf("not a version: %v", ver.Path)
	}
	names, err := versionProperties(tx, ctx, upd.EntryPath)
	if err != nil {
		return err
	}
	err = setProperty(tx, ctx, upd, "update")
	if err != nil {
		return err
	}
	for _, n := range names {
		err := copyProperty(tx, ctx, ver.Path, upd.EntryPath, n)
		if err != nil {
			return err
		}
	}
	return nil
}

// versionType returns the type of the versions of an entry.
// It returns an empty type when the entry does not use versions.
func versionType(tx *sql.Tx, ctx context.Context, entryPath string) (string, error) {
	return versionGlobal(tx, ctx, entryPath, "version_type")
}

// versionProperties returns the names of the properties that belong to the versions of an entry.
func versionProperties(tx *sql.Tx, ctx context.Context, entryPath string) ([]string, error) {
	val, err := versionGlobal(tx, ctx, entryPath, "version_properties")
	if err != nil {
		return nil, err
	}
	return strings.Fields(val), nil
}

// versionGlobal returns the value of a global of the entry type, or an empty one if there is none.
func versionGlobal(tx *sql.Tx, ctx context.Context, entryPath, name string) (string, error) {
	typ, err := getEntryType(tx, ctx, entryPath)
	if err != nil {
		return "", err
	}
	g, err := getGlobal(tx, ctx, typ, name)
	if err != nil {
		var e *forge.NotFoundError
		if errors.As(err, &e) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(g.Value), nil
}

// currentVersion returns the path of the current version of an entry.
// It returns an empty path if there is none.
func currentVersion(tx *sql.Tx, ctx context.Context, entryPath string) (string, error) {
	p, err := getProperty(tx, ctx, entryPath, "version")
	if err != nil {
		return "", err
	}
	if p.Value == "" {
		return "", nil
	}
	ver := path.Join(entryPath, p.Value)
	typ, err := getEntryType(tx, ctx, ver)
	if err != nil {
		var e *forge.NotFoundError
		if errors.As(err, &e) {
			return "", nil
		}
		return "", err
	}
	verType, err := versionType(tx, ctx, entryPath)
	if err != nil {
		return "", err
	}
	if typ != verType {
		return "", nil
	}
	return ver, nil
}

// copyProperty copies the value of a property to the same property of another entry.
// It is logged as a copy, so a revert leaves it to the entry the value came from.
func copyProperty(tx *sql.Tx, ctx context.Context, from, to, name string) error {
	src, err := getProperty(tx, ctx, from, name)
	if err != nil {
		return err
	}
	dst, err := getProperty(tx, ctx, to, name)
	if err != nil {
		return err
	}
	if src.Type != dst.Type {
		return fmt.Errorf("cannot be a version property: %v is %v on %v, but %v on %v", name, src.Type, from, dst.Type, to)
	}
	if !copyTypes[src.Type] {
		return fmt.Errorf("cannot be a version property: %v (%v)", name, src.Type)
	}
	return setProperty(tx, ctx, forge.PropertyUpdater{EntryPath: to, Name: name, Value: &src.Value}, "copy")
}

// EntryVersions returns the versions of an entry, from the oldest.
func EntryVersions(db *sql.DB, ctx context.Context, entryPath string) ([]*forge.Entry, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	vers, err := entryVersions(tx, ctx, entryPath)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return vers, nil
}

func entryVersions(tx *sql.Tx, ctx context.Context, entryPath string) ([]*forge.Entry, error) {
	typ, err := versionType(tx, ctx, entryPath)
	if err != nil {
		return nil, err
	}
	if typ == "" {
		return nil, nil
	}
	vers, err := findEntries(tx, ctx, forge.EntryFinder{ParentPath: &entryPath, Types: []string{typ}, Archived: true})
	if err != nil {
		return nil, err
	}
	sortVersions(vers)
	return vers, nil
}

// sortVersions sorts versions, which are in the order they were added, by the number
// at the end of their names.
// One without a number comes after those that were there when it was added.
func sortVersions(vers []*forge.Entry) {
	order := make(map[*forge.Entry]int)
	largest := 0
	for _, v := range vers {
		name := v.Name()
		num := name[len(strings.TrimRight(name, "0123456789")):]
		n, err := strconv.Atoi(num)
		if err != nil {
			n = largest
		}
		order[v] = n
		largest = max(largest, n)
	}
	slices.SortStableFunc(vers, func(a, b *forge.Entry) int { return order[a] - order[b] })
}
