package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/imagvfx/forge"
)

// AssignedSection is the user data section of the assigned page.
// It keeps "parents" and "children" as "on" or "off", "seen_until" as the id
// of the last log the user saw, and "pinned" as the ids of the pinned logs
// joined by commas.
const AssignedSection = "assigned_page"

// unseenLimit is how far back unseen changes go.
const unseenLimit = 30 * 24 * time.Hour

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

// pinnedLogs returns the ids of the logs the user pinned, in the order pinned.
func pinnedLogs(tx *sql.Tx, ctx context.Context, user string) ([]int, error) {
	v, err := assignedData(tx, ctx, user, "pinned")
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0)
	if v == "" {
		return ids, nil
	}
	for _, s := range strings.Split(v, ",") {
		id, err := strconv.Atoi(s)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// setPinnedLogs keeps the ids of the logs the user pinned.
func setPinnedLogs(tx *sql.Tx, ctx context.Context, user string, ids []int) error {
	if len(ids) == 0 {
		return deleteUserData(tx, ctx, user, AssignedSection, "pinned")
	}
	strs := make([]string, len(ids))
	for i, id := range ids {
		strs[i] = strconv.Itoa(id)
	}
	return setUserData(tx, ctx, user, AssignedSection, "pinned", strings.Join(strs, ","))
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

// PinChange pins the change of the log on top of the user's assigned page,
// even after it is seen.
func PinChange(db *sql.DB, ctx context.Context, user string, logID int) error {
	if forge.UserNameFromContext(ctx) != user {
		return forge.Unauthorized("cannot pin a change for another user")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int
	err = tx.QueryRowContext(ctx, `SELECT id FROM logs WHERE id=?`, logID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return forge.NotFound("log not found: %v", logID)
	}
	if err != nil {
		return err
	}
	ids, err := pinnedLogs(tx, ctx, user)
	if err != nil {
		return err
	}
	if slices.Contains(ids, logID) {
		return nil
	}
	err = setPinnedLogs(tx, ctx, user, append(ids, logID))
	if err != nil {
		return err
	}
	return tx.Commit()
}

// UnpinChange unpins the change of the log for the user.
func UnpinChange(db *sql.DB, ctx context.Context, user string, logID int) error {
	if forge.UserNameFromContext(ctx) != user {
		return forge.Unauthorized("cannot unpin a change for another user")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ids, err := pinnedLogs(tx, ctx, user)
	if err != nil {
		return err
	}
	ids = slices.DeleteFunc(ids, func(id int) bool { return id == logID })
	err = setPinnedLogs(tx, ctx, user, ids)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// AssignedChanges returns unseen changes by others on the entries assigned
// to the user, grouped by entry, with the latest changed entry first.
// It skips changes older than unseenLimit and entries the user cannot read.
func AssignedChanges(db *sql.DB, ctx context.Context, find forge.AssignedChangeFinder) ([]*forge.EntryChanges, error) {
	if forge.UserNameFromContext(ctx) != find.User {
		return nil, forge.Unauthorized("cannot get changes for another user")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	changes, err := assignedChanges(tx, ctx, find)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return changes, nil
}

func assignedChanges(tx *sql.Tx, ctx context.Context, find forge.AssignedChangeFinder) ([]*forge.EntryChanges, error) {
	related, err := relatedEntries(tx, ctx, find)
	if err != nil {
		return nil, err
	}
	seen, err := seenMark(tx, ctx, find.User)
	if err != nil {
		return nil, err
	}
	since := time.Now().Add(-unseenLimit)
	logs, err := logsByOthers(tx, ctx, find.User, seen, since)
	if err != nil {
		return nil, err
	}
	unseen := make([]*forge.Log, 0)
	for _, l := range logs {
		if !related[l.EntryPath] {
			continue
		}
		unseen = append(unseen, l)
	}
	return groupChanges(tx, ctx, unseen)
}

// PinnedChanges returns the changes the user pinned, grouped by entry, with
// the latest changed entry first.
// It skips entries the user cannot read.
func PinnedChanges(db *sql.DB, ctx context.Context, user string) ([]*forge.EntryChanges, error) {
	if forge.UserNameFromContext(ctx) != user {
		return nil, forge.Unauthorized("cannot get changes for another user")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	logs, err := pinnedChangeLogs(tx, ctx, user)
	if err != nil {
		return nil, err
	}
	changes, err := groupChanges(tx, ctx, logs)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return changes, nil
}

// pinnedChangeLogs returns the logs the user pinned, oldest first.
func pinnedChangeLogs(tx *sql.Tx, ctx context.Context, user string) ([]*forge.Log, error) {
	ids, err := pinnedLogs(tx, ctx, user)
	if err != nil {
		return nil, err
	}
	logs := make([]*forge.Log, 0)
	if len(ids) == 0 {
		return logs, nil
	}
	vals := make([]any, len(ids))
	for i, id := range ids {
		vals[i] = id
	}
	marks := strings.Repeat(",?", len(ids))[1:]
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
		WHERE logs.id IN (`+marks+`)
		ORDER BY logs.id
	`,
		vals...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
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
	return logs, rows.Err()
}

// groupChanges groups the logs, oldest first, by entry with the values
// before them, with the latest changed entry first.
// It skips entries the user cannot read.
func groupChanges(tx *sql.Tx, ctx context.Context, logs []*forge.Log) ([]*forge.EntryChanges, error) {
	access := newAccessCache(ctx)
	group := make(map[string]*forge.EntryChanges)
	list := make([]*forge.EntryChanges, 0)
	for _, l := range logs {
		mode, err := access.mode(tx, ctx, l.EntryPath)
		if err != nil {
			return nil, err
		}
		if mode == nil {
			continue
		}
		c := &forge.Change{Log: l}
		if !diffTypes[l.Type] {
			c.Before, err = earlierValue(tx, ctx, l)
			if err != nil {
				return nil, err
			}
		}
		g := group[l.EntryPath]
		if g == nil {
			g = &forge.EntryChanges{EntryPath: l.EntryPath}
			group[l.EntryPath] = g
			list = append(list, g)
		}
		g.Changes = append(g.Changes, c)
	}
	sort.SliceStable(list, func(i, j int) bool {
		ci := list[i].Changes
		cj := list[j].Changes
		return ci[len(ci)-1].ID > cj[len(cj)-1].ID
	})
	return list, nil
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

// logsByOthers returns the property and environ updates after the log,
// made since the time by anyone but the user, oldest first.
func logsByOthers(tx *sql.Tx, ctx context.Context, user string, after int, since time.Time) ([]*forge.Log, error) {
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
			AND logs.action = 'update'
			AND logs.ctg IN ('property', 'environ')
			AND logs.user != ?
		ORDER BY logs.id DESC
	`,
		after, user,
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
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(logs)-1; i < j; i, j = i+1, j-1 {
		logs[i], logs[j] = logs[j], logs[i]
	}
	return logs, nil
}
