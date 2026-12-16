package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imagvfx/forge"
)

// AssignedSection is the user data section of the assigned page.
// It keeps "parents" and "children" as "on" or "off", "sort" as "updated",
// "name", "entry_updated" or "entry_name", "order" as "oldest" to flip the
// sort or "newest", and "seen_until" as the id of the last log the user saw.
const AssignedSection = "assigned_page"

// MaxChangeDays is how many days back unseen changes go.
const MaxChangeDays = 30

// diffTypes are the property types whose logs keep only the changed lines.
var diffTypes = map[string]bool{"tag": true, "entry_link": true, "chat": true}

// assignedEntries returns the paths of the entries, not archived, whose
// assignee is the user.
// It scans all properties, which is fast enough without an index on values.
func assignedEntries(tx *sql.Tx, ctx context.Context, user string) ([]string, error) {
	userID, err := getUserID(tx, ctx, user)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT entries.path
		FROM default_properties
		JOIN properties ON properties.default_id = default_properties.id
		JOIN entries ON entries.id = properties.entry_id
		WHERE default_properties.name = 'assignee'
			AND properties.val = ?
			AND NOT entries.archived
		ORDER BY entries.path
	`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	paths := make([]string, 0)
	for rows.Next() {
		var p string
		err := rows.Scan(&p)
		if err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, rows.Err()
}

// assignedData returns the value of the key in the user's assigned page
// data, or empty if not set.
func assignedData(tx *sql.Tx, ctx context.Context, user, key string) (string, error) {
	sec := AssignedSection
	data, err := findUserData(tx, ctx, forge.UserDataFinder{User: user, Section: &sec})
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", nil
	}
	return data[0].Data[key], nil
}

// seenMark returns the id of the last log the user saw.
func seenMark(tx *sql.Tx, ctx context.Context, user string) (int, error) {
	v, err := assignedData(tx, ctx, user, "seen_until")
	if err != nil {
		return 0, err
	}
	if v == "" {
		return 0, nil
	}
	return strconv.Atoi(v)
}

// MarkAllSeen marks all changes, up to the log, as seen by the user.
// It returns the mark before, to undo it with UnmarkAllSeen.
func MarkAllSeen(db *sql.DB, ctx context.Context, user string, logID int) (int, error) {
	if forge.UserNameFromContext(ctx) != user {
		return 0, forge.Unauthorized("cannot mark seen for another user")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	seen, err := seenMark(tx, ctx, user)
	if err != nil {
		return 0, err
	}
	if logID <= seen {
		// Already seen.
		return seen, nil
	}
	err = setUserData(tx, ctx, user, AssignedSection, "seen_until", strconv.Itoa(logID))
	if err != nil {
		return 0, err
	}
	return seen, tx.Commit()
}

// UnmarkAllSeen moves the seen mark of the user back to the log.
// It does not move the mark forward.
func UnmarkAllSeen(db *sql.DB, ctx context.Context, user string, logID int) error {
	if forge.UserNameFromContext(ctx) != user {
		return forge.Unauthorized("cannot unmark seen for another user")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	seen, err := seenMark(tx, ctx, user)
	if err != nil {
		return err
	}
	if logID >= seen {
		return nil
	}
	err = setUserData(tx, ctx, user, AssignedSection, "seen_until", strconv.Itoa(logID))
	if err != nil {
		return err
	}
	return tx.Commit()
}

// AssignedChanges returns a page of changes by others on the entries
// assigned to the user, in the view and order of the finder.
// It skips entries the user cannot read.
func AssignedChanges(db *sql.DB, ctx context.Context, find forge.AssignedChangeFinder) (*forge.AssignedPage, error) {
	if forge.UserNameFromContext(ctx) != find.User {
		return nil, forge.Unauthorized("cannot get changes for another user")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	page, err := assignedChanges(tx, ctx, find)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return page, nil
}

func assignedChanges(tx *sql.Tx, ctx context.Context, find forge.AssignedChangeFinder) (*forge.AssignedPage, error) {
	related, err := relatedEntries(tx, ctx, find)
	if err != nil {
		return nil, err
	}
	seen, err := seenMark(tx, ctx, find.User)
	if err != nil {
		return nil, err
	}
	until := find.Until
	if until == 0 {
		until = math.MaxInt
	}
	since := time.Now().Add(-MaxChangeDays * 24 * time.Hour)
	logs, err := logsByOthers(tx, ctx, find.User, seen, until, since)
	if err != nil {
		return nil, err
	}
	// Filter all before paging, so the pages do not depend on the access.
	access := newAccessCache(ctx)
	changes := make([]*forge.Change, 0)
	for _, l := range logs {
		if !related[l.EntryPath] {
			continue
		}
		mode, err := access.mode(tx, ctx, l.EntryPath)
		if err != nil {
			return nil, err
		}
		if mode == nil {
			continue
		}
		changes = append(changes, &forge.Change{Log: l})
	}
	if find.Group {
		groupByEntry(changes, find.ByName, find.Reverse)
	} else {
		sortChanges(changes, find.ByName, find.Reverse)
	}
	err = addUserCalled(tx, ctx, changes)
	if err != nil {
		return nil, err
	}
	start, end := pageRange(changes, find.Offset, find.Limit, find.Group)
	page := changes[start:end]
	err = addBefore(tx, ctx, page)
	if err != nil {
		return nil, err
	}
	err = addOverwritten(tx, ctx, page, until)
	if err != nil {
		return nil, err
	}
	return &forge.AssignedPage{Changes: page, Offset: start, More: end < len(changes)}, nil
}

// pageRange returns where the page of the offset and limit starts and ends
// in the changes.
// When grouped, it moves the start back and the end forward to keep the
// entries at both ends whole.
func pageRange(changes []*forge.Change, offset, limit int, group bool) (int, int) {
	start := min(offset, len(changes))
	for group && start > 0 && start < len(changes) && changes[start-1].EntryPath == changes[start].EntryPath {
		start--
	}
	end := min(start+limit, len(changes))
	for group && end > 0 && end < len(changes) && changes[end-1].EntryPath == changes[end].EntryPath {
		end++
	}
	return start, end
}

// sortChanges sorts the changes, which come newest first, by item name
// and entry path if byName, then flips them if reverse.
// Changes of the same item stay newest first.
func sortChanges(changes []*forge.Change, byName, reverse bool) {
	if byName {
		slices.SortStableFunc(changes, func(a, b *forge.Change) int {
			return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.EntryPath, b.EntryPath))
		})
	}
	if reverse {
		slices.Reverse(changes)
	}
}

// groupByEntry puts the changes of an entry together, from changes that come
// newest first.
// Entries go by their latest change, newest first, or by path if byName;
// reverse flips only the entries.
// Inside an entry, changes go by item name, or newest first if byName.
func groupByEntry(changes []*forge.Change, byName, reverse bool) {
	latest := make(map[string]int)
	for i, c := range changes {
		_, ok := latest[c.EntryPath]
		if !ok {
			latest[c.EntryPath] = i
		}
	}
	slices.SortStableFunc(changes, func(a, b *forge.Change) int {
		n := cmp.Compare(latest[a.EntryPath], latest[b.EntryPath])
		if byName {
			n = strings.Compare(a.EntryPath, b.EntryPath)
		}
		if reverse {
			n = -n
		}
		if n != 0 || byName {
			return n
		}
		return strings.Compare(a.Name, b.Name)
	})
}

// addUserCalled sets how the user of each change is called, or the user
// name when it has none.
func addUserCalled(tx *sql.Tx, ctx context.Context, changes []*forge.Change) error {
	users, err := findUsers(tx, ctx, forge.UserFinder{})
	if err != nil {
		return err
	}
	called := make(map[string]string)
	for _, u := range users {
		called[u.Name] = u.Called
	}
	for _, c := range changes {
		c.UserCalled = called[c.User]
		if c.UserCalled == "" {
			c.UserCalled = c.User
		}
	}
	return nil
}

// addBefore sets the value before each change.
// Logs that keep only the changed lines, like tags, have none.
func addBefore(tx *sql.Tx, ctx context.Context, changes []*forge.Change) error {
	for _, c := range changes {
		if diffTypes[c.Type] {
			continue
		}
		var err error
		c.Before, err = earlierValue(tx, ctx, c.Log)
		if err != nil {
			return err
		}
	}
	return nil
}

// addOverwritten marks the changes that a later log, up to the until log,
// set again.
// Logs that keep only the changed lines, like tags, are not overwritten.
func addOverwritten(tx *sql.Tx, ctx context.Context, changes []*forge.Change, until int) error {
	for _, c := range changes {
		if diffTypes[c.Type] {
			continue
		}
		err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM logs
				JOIN entries ON logs.entry_id = entries.id
				WHERE entries.path = ?
					AND logs.ctg = ?
					AND logs.name = ?
					AND logs.id > ?
					AND logs.id <= ?
					AND logs.action != 'rename'
			)
		`,
			c.EntryPath, c.Category, c.Name, c.ID, until,
		).Scan(&c.Overwritten)
		if err != nil {
			return err
		}
	}
	return nil
}

// LastLogID returns the id of the latest log, or zero when there is none.
func LastLogID(db *sql.DB, ctx context.Context) (int, error) {
	var id int
	err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM logs`).Scan(&id)
	return id, err
}

// relatedEntries returns the paths of the entries assigned to the user.
// It adds their ancestors and descendants as the finder asks.
func relatedEntries(tx *sql.Tx, ctx context.Context, find forge.AssignedChangeFinder) (map[string]bool, error) {
	assigned, err := assignedEntries(tx, ctx, find.User)
	if err != nil {
		return nil, err
	}
	related := make(map[string]bool)
	for _, p := range assigned {
		related[p] = true
	}
	for _, p := range assigned {
		if find.Ancestors {
			for a := p; a != "/"; {
				a = path.Dir(a)
				related[a] = true
			}
		}
		if find.Descendants {
			err := addDescendants(tx, ctx, p, related)
			if err != nil {
				return nil, err
			}
		}
	}
	return related, nil
}

// addDescendants adds the paths of the entries under the path.
func addDescendants(tx *sql.Tx, ctx context.Context, pth string, ents map[string]bool) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT path FROM entries WHERE path GLOB ?
	`,
		pth+"/*",
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		err := rows.Scan(&p)
		if err != nil {
			return err
		}
		ents[p] = true
	}
	return rows.Err()
}

// logsByOthers returns the property and environ updates after the log up to
// the until log, made since the time by anyone but the user, newest first.
func logsByOthers(tx *sql.Tx, ctx context.Context, user string, after, until int, since time.Time) ([]*forge.Log, error) {
	// Read the newest first and stop at the time, as the time has no index.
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
		JOIN entries ON logs.entry_id = entries.id
		WHERE logs.id > ?
			AND logs.id <= ?
			AND logs.action = 'update'
			AND logs.ctg IN ('property', 'environ')
			AND logs.user != ?
		ORDER BY logs.id DESC
	`,
		after, until, user,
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
		if l.When.Before(since) {
			break
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}
