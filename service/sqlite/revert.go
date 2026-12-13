package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/imagvfx/forge"
)

// Revert sets the properties and environs updated in a context back to their earlier values.
// It skips other changes, such as entry creation, and chat properties.
// All updates run in one transaction, which is rolled back at the end with dryRun.
// The reverts are logged in the context of ctx, so they can be reverted again.
func Revert(db *sql.DB, ctx context.Context, rev forge.Reverter, dryRun bool) (*forge.RevertResult, error) {
	if rev.ContextID == "" {
		return nil, fmt.Errorf("context id not specified")
	}
	if rev.EntryPath != "" && (rev.Category == "" || rev.Name == "") {
		return nil, fmt.Errorf("category and name needed with entry path")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	result, err := revert(tx, ctx, rev)
	if err != nil {
		return nil, err
	}
	if dryRun {
		return result, nil
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return result, nil
}

func revert(tx *sql.Tx, ctx context.Context, rev forge.Reverter) (*forge.RevertResult, error) {
	find := forge.LogFinder{ContextID: &rev.ContextID}
	if rev.EntryPath != "" {
		find.EntryPath = &rev.EntryPath
		find.Category = &rev.Category
		find.Name = &rev.Name
	}
	logs, err := findLogs(tx, ctx, find)
	if err != nil {
		return nil, err
	}
	// Revert each item once, to the value before its first log in the context.
	done := make(map[string]bool)
	entries := make(map[string]bool)
	names := make(map[string]bool)
	for _, l := range logs {
		if l.Category != "property" && l.Category != "environ" {
			continue
		}
		if l.Action != "update" || l.Type == "chat" {
			continue
		}
		key := l.EntryPath + "\x00" + l.Category + "\x00" + l.Name
		if done[key] {
			continue
		}
		done[key] = true
		v, err := revertValue(tx, ctx, l)
		if err != nil {
			return nil, err
		}
		upd := forge.PropertyUpdater{EntryPath: l.EntryPath, Name: l.Name, Value: &v}
		if l.Category == "property" {
			err = updateProperty(tx, ctx, upd)
		} else {
			err = updateEnviron(tx, ctx, upd)
		}
		var notFound *forge.NotFoundError
		if errors.As(err, &notFound) {
			// Do not tell the path of an entry the user cannot see.
			return nil, forge.NotFound("cannot revert: this update changed entries you cannot see")
		}
		var unauthorized *forge.UnauthorizedError
		if errors.As(err, &unauthorized) {
			return nil, forge.Unauthorized("cannot revert: no permission to change %v of %v", l.Name, l.EntryPath)
		}
		if err != nil {
			return nil, fmt.Errorf("%v %v: %w", l.EntryPath, l.Name, err)
		}
		entries[l.EntryPath] = true
		names[l.Name] = true
	}
	if len(done) == 0 {
		return nil, forge.NotFound("nothing to revert in context: %v", rev.ContextID)
	}
	result := &forge.RevertResult{}
	for p := range entries {
		result.Paths = append(result.Paths, p)
	}
	sort.Strings(result.Paths)
	for n := range names {
		result.Names = append(result.Names, n)
	}
	sort.Strings(result.Names)
	return result, nil
}

// revertValue returns the input that undoes the log.
// Tag and entry link logs keep only +/- lines of the change, so it flips them.
// Other logs keep the whole value, so it returns the earlier value.
func revertValue(tx *sql.Tx, ctx context.Context, l *forge.Log) (string, error) {
	if l.Type != "tag" && l.Type != "entry_link" {
		return earlierValue(tx, ctx, l)
	}
	lines := strings.Split(l.Value, "\n")
	for i, ln := range lines {
		if strings.HasPrefix(ln, "+") {
			lines[i] = "-" + ln[1:]
			continue
		}
		if strings.HasPrefix(ln, "-") {
			lines[i] = "+" + ln[1:]
		}
	}
	return strings.Join(lines, "\n"), nil
}

// earlierValue returns the value of the item right before the log.
// It returns the default of the entry type when the item has no earlier log.
func earlierValue(tx *sql.Tx, ctx context.Context, l *forge.Log) (string, error) {
	logs, err := getLogs(tx, ctx, l.EntryPath, l.Category, l.Name)
	if err != nil {
		return "", err
	}
	i := 0
	for i < len(logs) && logs[i].ID != l.ID {
		i++
	}
	for i--; i >= 0; i-- {
		e := logs[i]
		if e.Action == "rename" {
			continue
		}
		if e.Action == "delete" {
			return "", nil
		}
		return e.Value, nil
	}
	if l.Category != "property" {
		return "", nil
	}
	typ, err := getEntryType(tx, ctx, l.EntryPath)
	if err != nil {
		return "", err
	}
	d, err := getDefaultProperty(tx, ctx, typ, l.Name)
	var notFound *forge.NotFoundError
	if errors.As(err, &notFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return d.Value, nil
}
