package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imagvfx/forge"
)

func SearchEntries(db *sql.DB, ctx context.Context, search forge.EntrySearcher) ([]*forge.Entry, error) {
	if search.SearchRoot == "" {
		return nil, fmt.Errorf("entry path not specified")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ents, err := searchEntries(tx, ctx, search)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return ents, nil
}

type where struct {
	Sub     string
	Key     string
	Cmp     string
	Val     string
	Exact   bool
	Exclude bool
}

// sqlCond holds a SQL condition and its bound parameters.
type sqlCond struct {
	sql  string
	vals []any
}

func (w where) Equal() string {
	if w.Exact {
		return "="
	}
	return "GLOB"
}

func (w where) Not() string {
	if !w.Exclude {
		return ""
	}
	if w.Exact {
		return "!"
	}
	return "NOT "
}

func (w where) Value() string {
	if w.Exact {
		return w.Val
	}
	if w.Val == "" {
		return w.Val
	}
	return `*` + w.Val + `*`
}

func (w where) Values() []string {
	if w.Val == "" {
		return nil
	}
	vals := make([]string, 0)
	for _, v := range strings.Split(w.Val, ",") {
		if !w.Exact {
			v = "*" + v + "*"
		}
		vals = append(vals, v)
	}
	return vals
}

// notHiddenCond leaves out entries of the types that have the hidden global.
var notHiddenCond = sqlCond{sql: "entries.type_id NOT IN (SELECT entry_type_id FROM globals WHERE name='hidden' AND value='1')"}

// searchEntries searches entries matching the given search criteria.
// Entries of a hidden type are found only by a search with a type.
func searchEntries(tx *sql.Tx, ctx context.Context, search forge.EntrySearcher) ([]*forge.Entry, error) {
	user := forge.UserNameFromContext(ctx)
	if user == "" {
		return nil, forge.Unauthorized("context user unspecified")
	}
	showArchived, err := getUserSettingShowArchived(tx, ctx, user)
	if err != nil {
		return nil, err
	}
	if search.SearchRoot == "/" {
		// Prevent the search root from having two slashes when a slash is added later.
		search.SearchRoot = ""
	}
	wheres := parseSearchKeywords(search.Keywords)
	if len(wheres) == 0 {
		return nil, nil
	}
	// handle '(sub)', '(*)' queries separately to join them with INTERSECT.
	subQueries := make(map[string][]sqlCond)
	allSubQueries := make(map[string][]sqlCond)
	allSubInclusive := make(map[string]bool)
	typed := make(map[string]bool) // by sub, which is empty for the entries to find
	whereConds := make([]string, 0)
	whereVals := make([]any, 0)
	for _, wh := range wheres {
		cond := buildWhereCond(tx, ctx, search.SearchRoot, wh)
		hasType := wh.Key == "type" && !wh.Exclude
		if wh.Sub != "" {
			sub := wh.Sub
			if sub == "(*)" || strings.Contains(sub, "*") {
				// e.g. "(*).prop=val", "a*.prop=val" (self or any descendant)
				if sub == "(*)" {
					sub = "*"
				}
				allSubQueries[sub] = append(allSubQueries[sub], cond)
				allSubInclusive[sub] = true
				typed[sub] = typed[sub] || hasType
			} else if sub == "(sub)" {
				// e.g. "(sub).prop=val" (any descendant, excluding self)
				sub = "**" // trick to distinguish it from * query
				allSubQueries[sub] = append(allSubQueries[sub], cond)
				allSubInclusive[sub] = false
				typed[sub] = typed[sub] || hasType
			} else {
				// e.g. "fx.prop=val", "a/b.prop=val" (fixed relative child path)
				subQueries[sub] = append(subQueries[sub], cond)
			}
			continue
		}
		typed[""] = typed[""] || hasType
		whereConds = append(whereConds, cond.sql)
		whereVals = append(whereVals, cond.vals...)
	}
	if !typed[""] {
		whereConds = append(whereConds, notHiddenCond.sql)
	}
	if len(subQueries) != 0 {
		// Fixed-depth child search, e.g. "fx.prop=val", "a/b.prop=val".
		cond := buildSubQueryCond(subQueries)
		whereConds = append(whereConds, cond.sql)
		whereVals = append(whereVals, cond.vals...)
	}
	for sub, conds := range allSubQueries {
		// Wildcard or arbitrary-depth descendant search, e.g. "(*).prop=val", "(sub).prop=val".
		if !typed[sub] {
			conds = append(conds, notHiddenCond)
		}
		cond := buildAllSubQueryCond(sub, conds, allSubInclusive[sub])
		whereConds = append([]string{cond.sql}, whereConds...)
		whereVals = append(cond.vals, whereVals...)
	}
	// build main query
	queryTmpl := `
		SELECT
			entries.id,
			entries.path,
			entry_types.name,
			entries.archived,
			entries.created_at,
			(SELECT time FROM logs WHERE logs.entry_id=entries.id ORDER BY id DESC LIMIT 1),
			thumbnails.id
		FROM entries
		LEFT JOIN entry_types ON entries.type_id = entry_types.id
		LEFT JOIN thumbnails ON entries.id = thumbnails.entry_id
		WHERE %s AND %s AND %s
	`
	vals := make([]any, 0)
	whereArchived := "TRUE"
	if !showArchived {
		// The + keeps SQLite from searching by archived instead of path.
		whereArchived = "+entries.archived=0"
	}
	whereRoot := "entries.path GLOB ?"
	vals = append(vals, search.SearchRoot+`/*`)
	whereInner := "TRUE"
	if len(whereConds) != 0 {
		whereInner = strings.Join(whereConds, "\n\t\tAND ")
		vals = append(vals, whereVals...)
	}
	query := fmt.Sprintf(queryTmpl, whereArchived, whereRoot, whereInner)
	if false {
		// We need these prints from time to time. Do not delete.
		// NOTE: this query may not be valid, especially when a value has a quote (') in it.
		query := strings.Replace(query, "?", "'%s'", -1)
		query = fmt.Sprintf(query, vals...)
		fmt.Println(query)
	}
	valNeeds := strings.Count(query, "?")
	if len(vals) != valNeeds {
		return nil, fmt.Errorf("query doesn't get exact amount of values: got %v, want %v", len(vals), valNeeds)
	}
	rows, err := tx.QueryContext(ctx, query, vals...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return entryRowsToEntries(tx, ctx, rows)
}

// parseSearchKeywords parses raw search keyword tokens into structured where clauses.
func parseSearchKeywords(keywords []string) []where {
	wheres := make([]where, 0, len(keywords))
	// the order of cmps is important. don't let earlier values shadow later ones.
	// ex) if "<" comes before "<=", "<=" never matches.
	cmps := []string{"=", "!=", ":", "!:", "<=", ">=", "<", ">"}
	for _, kwd := range keywords {
		kwd = strings.TrimSpace(kwd)
		if kwd == "" {
			continue
		}
		wh := where{}
		cmp := ""
		idx := len(kwd)
		for _, c := range cmps {
			i := strings.Index(kwd, c)
			if i != -1 && i < idx {
				idx = i
				cmp = c
			}
		}
		if idx == len(kwd) {
			wh.Val = kwd
			wheres = append(wheres, wh)
			continue
		}
		key, val, _ := strings.Cut(kwd, cmp)
		sub := ""
		if strings.Contains(key, ".") {
			sub, key, _ = strings.Cut(key, ".")
		}
		if key == "" || key == "$" {
			// Invalid search. Having ':' or '=' without a keyword or environ name.
			continue
		}
		if val == "" {
			if key == "path" || key == "name" || key == "type" || key == "updated" {
				continue
			}
		}
		for _, ch := range cmp {
			if ch == '=' {
				wh.Exact = true
			}
			if ch == '!' {
				wh.Exclude = true
			}
		}
		wh.Sub = sub
		wh.Key = key
		wh.Cmp = cmp
		wh.Val = val // exclude colon or equal
		// some keywords are special and aren't actual properties.
		// multiple queries on a special keyword aren't supported yet, and the last one is used.
		wheres = append(wheres, wh)
	}
	return wheres
}

// buildWhereCond builds a SQL condition for a single parsed where clause.
func buildWhereCond(tx *sql.Tx, ctx context.Context, searchRoot string, wh where) sqlCond {
	if wh.Key == "" {
		// Bare keyword search across path and properties, e.g. "foo".
		return buildGenericCond(tx, ctx, searchRoot, wh)
	}
	if wh.Key == "path" {
		vals := wh.Values()
		queryVals := make([]any, 0, len(vals))
		q := "("
		for i, v := range vals {
			if i != 0 {
				q += " OR "
			}
			q += "entries.path " + wh.Not() + wh.Equal() + " ?"
			queryVals = append(queryVals, v)
		}
		q += ")"
		return sqlCond{sql: q, vals: queryVals}
	}
	if wh.Key == "name" {
		// workaround for a glob limitation.
		// use exact values with a glob query
		// eg. path (NOT) GLOB '*/fx'
		// user should provide the exact name.
		wh.Exact = true
		vals := wh.Values()
		wh.Exact = false
		queryVals := make([]any, 0, len(vals))
		q := "("
		for i, v := range vals {
			if i != 0 {
				q += " OR "
			}
			q += "entries.path " + wh.Not() + wh.Equal() + " ?"
			queryVals = append(queryVals, "*/"+v)
		}
		q += ")"
		return sqlCond{sql: q, vals: queryVals}
	}
	if wh.Key == "type" {
		// couldn't think of a use for inexact type search
		wh.Exact = true
		vals := wh.Values()
		queryVals := make([]any, 0, len(vals))
		q := "("
		for i, v := range vals {
			if i != 0 {
				q += " OR "
			}
			q += "entry_types.name " + wh.Not() + wh.Equal() + " ?"
			queryVals = append(queryVals, v)
		}
		q += ")"
		return sqlCond{sql: q, vals: queryVals}
	}
	if wh.Key == "has" {
		wh.Exact = true
		vals := wh.Values()
		if len(vals) == 0 {
			// "has=" means find entries that don't have any children.
			not := "NOT "
			if wh.Exclude {
				not = ""
			}
			q := "(" + not + "EXISTS (SELECT 1 FROM entries AS c WHERE c.parent_id = entries.id))"
			return sqlCond{sql: q}
		}
		not := ""
		if wh.Exclude {
			not = "NOT "
		}
		queryVals := make([]any, 0, len(vals))
		q := "("
		for i, v := range vals {
			if i != 0 {
				q += " OR "
			}
			q += not + "EXISTS (SELECT 1 FROM entries AS c WHERE c.path = entries.path || '/' || ?)"
			queryVals = append(queryVals, v)
		}
		q += ")"
		return sqlCond{sql: q, vals: queryVals}
	}
	if wh.Key == "updated" {
		// Last updated date search, e.g. "updated=0", "updated>-7".
		return buildUpdatedCond(tx, ctx, wh)
	}
	if strings.HasPrefix(wh.Key, "$") {
		// Local environ search, e.g. "$ENV=val".
		return buildEnvironCond(wh)
	}
	// Named property search, e.g. "status=done", "assignee:@user".
	return buildPropertyCond(tx, ctx, wh)
}

// buildGenericCond builds a SQL condition for an untyped keyword search across path and properties.
func buildGenericCond(tx *sql.Tx, ctx context.Context, searchRoot string, wh where) sqlCond {
	rawval := expandSpecialValue(tx, ctx, wh.Val)
	val := "*" + rawval + "*"
	// Generic search. Not tied to a property.
	// Materialized 'user' properties store accessor IDs, while defaults store accessor names.
	q := `
		(entries.path GLOB ? OR EXISTS (
			SELECT 1 FROM default_properties
			LEFT JOIN properties ON properties.entry_id=entries.id AND properties.default_id=default_properties.id
			WHERE default_properties.entry_type_id=entries.type_id
				AND default_properties.name NOT GLOB '.*'
				AND (
					(default_properties.type!='user' AND
						COALESCE(properties.val, default_properties.value) GLOB ?) OR
					(default_properties.type='user' AND EXISTS (
						SELECT 1 FROM accessors
						WHERE (
							(properties.id IS NOT NULL AND properties.val=accessors.id) OR
							(properties.id IS NULL AND default_properties.value=accessors.name)
						) AND (accessors.called GLOB ? OR accessors.name GLOB ?)
					))
				)
		))
	`
	pathl := rawval + "*"
	if !strings.HasPrefix(rawval, "/") {
		// relative path
		pathl = searchRoot + "*" + rawval + "*"
	}
	return sqlCond{sql: q, vals: []any{pathl, val, val, val}}
}

// buildUpdatedCond builds a SQL condition for the "updated" special search keyword.
func buildUpdatedCond(tx *sql.Tx, ctx context.Context, wh where) sqlCond {
	wh.Exact = true // there will be too many results if we allow inexact search.
	vals := wh.Values()
	queries := make([]string, 0, len(vals))
	queryVals := make([]any, 0)
	for _, v := range vals {
		q, vs := func() (string, []any) {
			if wh.Exclude {
				// there will be too many results.
				return "FALSE", nil
			}
			cmp := wh.Cmp
			if cmp == "<" || cmp == "<=" || cmp == ">" || cmp == ">=" {
				ds, de := expandValueForDate(tx, ctx, v, cmp)
				if de != "" {
					// a date range is not suitable for these comparison types
					return "FALSE", nil
				}
				ts, err := time.Parse("2006/01/02", ds)
				if err != nil {
					return "FALSE", nil
				}
				if cmp == ">" {
					// for example, updated>-1 should be treated as updated>=0.
					// without this, updated>-1 will also find everything updated on the previous day.
					cmp = ">="
					ts = ts.Add(24 * time.Hour)
				}
				if cmp == "<=" {
					// updated<=0 should also find updates made today.
					cmp = "<"
					ts = ts.Add(24 * time.Hour)
				}
				q := "(entries.created_at " + cmp + " ? OR EXISTS (SELECT 1 FROM properties WHERE properties.entry_id=entries.id AND properties.updated_at " + cmp + " ?))"
				return q, []any{ts, ts}
			}
			ds, de := expandValueForDate(tx, ctx, v, cmp)
			ts, err := time.Parse("2006/01/02", ds)
			if err != nil {
				return "FALSE", nil
			}
			if de == "" {
				// updated_at is an exact time, but the search is by day.
				// define the start and end of the day.
				te := ts.Add(24 * time.Hour)
				q := "((entries.created_at >= ? AND entries.created_at < ?)"
				q += " OR EXISTS (SELECT 1 FROM properties WHERE properties.entry_id=entries.id AND properties.updated_at >= ? AND properties.updated_at < ?))"
				return q, []any{ts, te, ts, te}
			}
			te, err := time.Parse("2006/01/02", de)
			if err != nil {
				return "FALSE", nil
			}
			te = te.Add(24 * time.Hour)
			q := "((entries.created_at >= ? AND entries.created_at < ?)"
			q += " OR EXISTS (SELECT 1 FROM properties WHERE properties.entry_id=entries.id AND properties.updated_at >= ? AND properties.updated_at < ?))"
			return q, []any{ts, te, ts, te}
		}()
		queries = append(queries, q)
		queryVals = append(queryVals, vs...)
	}
	return sqlCond{sql: "(" + strings.Join(queries, " OR ") + ")", vals: queryVals}
}

// buildEnvironCond builds a SQL condition for a local "$ENV" environ search.
func buildEnvironCond(wh where) sqlCond {
	envName := strings.TrimPrefix(wh.Key, "$")
	eq := wh.Equal()
	not := ""
	if wh.Exclude {
		not = "NOT"
	}
	q := "EXISTS (SELECT 1 FROM environs WHERE environs.entry_id = entries.id AND environs.name = ? AND " + not + " ("
	queryVals := []any{envName}
	vs := strings.Split(wh.Val, ",")
	for i, v := range vs {
		if i != 0 {
			q += " OR "
		}
		vl := v
		if !wh.Exact {
			vl = "*" + v + "*"
		}
		entryNameCmp := ""
		entryNameVals := make([]any, 0)
		if v == "" {
			entryNameCmp = "environs.val = ''"
			if !wh.Exact {
				entryNameCmp = "TRUE"
			}
		} else {
			entryNameCmp = "((environs.val = '0' AND entries.path GLOB ?)"
			entryNameCmp += " OR EXISTS (SELECT 1 FROM entries AS e WHERE e.id = environs.val AND e.path GLOB ?))"
			entryNameVals = append(entryNameVals, "*/"+vl, "*/"+vl)
		}
		q += fmt.Sprintf(
			"((environs.typ != 'entry_name' AND environs.val %s ?) OR (environs.typ = 'entry_name' AND %s))",
			eq, entryNameCmp,
		)
		queryVals = append(queryVals, vl)
		queryVals = append(queryVals, entryNameVals...)
	}
	q += "))"
	return sqlCond{sql: q, vals: queryVals}
}

// buildPropertyCond builds a SQL condition for a named property search.
func buildPropertyCond(tx *sql.Tx, ctx context.Context, wh where) sqlCond {
	eq := wh.Equal()
	q := "EXISTS (SELECT 1 FROM default_properties"
	q += " LEFT JOIN properties ON properties.entry_id=entries.id AND properties.default_id=default_properties.id"
	q += " WHERE default_properties.entry_type_id=entries.type_id AND default_properties.name=? AND "
	queryVals := []any{wh.Key}
	not := ""
	if wh.Exclude {
		not = "NOT "
	}
	q += not + "("
	vs := strings.Split(wh.Val, ",")
	for i, v := range vs {
		// multiple values separated by comma
		if i != 0 {
			q += " OR "
		}
		v = expandSpecialValue(tx, ctx, v)
		vl := v
		if !wh.Exact {
			vl = "*" + v + "*"
		}
		itemGlob := ""
		if wh.Exact {
			if v != "" {
				itemGlob = "*\n" + v + "\n*"
			}
		} else {
			itemGlob = "*" + v + "*"
		}
		// date
		dateCmp := ""
		dateVals := make([]any, 0)
		if wh.Cmp == "<" || wh.Cmp == "<=" || wh.Cmp == ">" || wh.Cmp == ">=" {
			ds, de := expandValueForDate(tx, ctx, v, wh.Cmp)
			if de != "" {
				// a date range is not suitable for these comparison types
				dateCmp = "FALSE"
			} else {
				dateCmp = "COALESCE(properties.val, default_properties.value) != ''"
				dateCmp += " AND COALESCE(properties.val, default_properties.value) " + wh.Cmp + " ?"
				dateVals = append(dateVals, ds)
			}
		} else {
			ds, de := expandValueForDate(tx, ctx, v, wh.Cmp)
			if de == "" {
				if !wh.Exact {
					ds = "*" + ds + "*"
				}
				dateCmp = "COALESCE(properties.val, default_properties.value) " + eq + " ?"
				dateVals = append(dateVals, ds)
			} else {
				dateCmp = "COALESCE(properties.val, default_properties.value) >= ?"
				dateCmp += " AND COALESCE(properties.val, default_properties.value) <= ?"
				dateVals = append(dateVals, ds, de)
			}
		}
		// user: materialized properties store accessor IDs, while defaults store accessor names.
		userWhere := ""
		userVals := make([]any, 0)
		if v != "" {
			userWhere = fmt.Sprintf(`EXISTS (
				SELECT 1 FROM accessors
				WHERE (
					(properties.id IS NOT NULL AND properties.val=accessors.id) OR
					(properties.id IS NULL AND default_properties.value=accessors.name)
				) AND (accessors.called %s ? OR accessors.name %s ?)
			)`, eq, eq)
			userVals = append(userVals, vl, vl)
		} else {
			userWhere = "(COALESCE(properties.val, default_properties.value) = '')"
			if !wh.Exact {
				userWhere = "TRUE"
			}
		}
		vq := fmt.Sprintf(`
			(
				(default_properties.type NOT IN ('tag', 'entry_link', 'user', 'date') AND
					COALESCE(properties.val, default_properties.value) %s ?) OR
				(default_properties.type IN ('tag', 'entry_link') AND
					COALESCE(properties.val, default_properties.value) GLOB ?) OR
				(default_properties.type='date' AND %s) OR
				(default_properties.type='user' AND %s)
			)
		`, eq, dateCmp, userWhere)
		queryVals = append(queryVals, vl, itemGlob)
		queryVals = append(queryVals, dateVals...)
		queryVals = append(queryVals, userVals...)
		q += vq
	}
	q += "))"
	return sqlCond{sql: q, vals: queryVals}
}

// buildSubQueryCond builds a SQL condition for fixed-depth sub-entry queries such as "sub.prop=val".
func buildSubQueryCond(subQueries map[string][]sqlCond) sqlCond {
	queries := make([]string, 0, len(subQueries))
	vals := make([]any, 0)
	for sub, conds := range subQueries {
		subWhere := make([]string, 0, len(conds))
		vals = append(vals, "*/"+sub)
		for _, c := range conds {
			subWhere = append(subWhere, c.sql)
			vals = append(vals, c.vals...)
		}
		pq := fmt.Sprintf(`
			SELECT DISTINCT entries.parent_id FROM entries
			LEFT JOIN entry_types ON entries.type_id = entry_types.id
			WHERE entries.path GLOB ? AND %v
		`, strings.Join(subWhere, " AND "))
		nParent := strings.Count(sub, "/")
		for range nParent {
			pq = fmt.Sprintf("SELECT DISTINCT entries.parent_id FROM entries WHERE entries.id IN (%v)", pq)
		}
		queries = append(queries, pq)
	}
	return sqlCond{
		sql:  fmt.Sprintf("entries.id IN (%s)", strings.Join(queries, " INTERSECT ")),
		vals: vals,
	}
}

// buildAllSubQueryCond builds a recursive SQL condition for wildcard or arbitrary-depth sub-entry queries.
func buildAllSubQueryCond(sub string, conds []sqlCond, inclusive bool) sqlCond {
	subWhere := make([]string, 0, len(conds))
	vals := []any{"*/" + sub}
	for _, c := range conds {
		subWhere = append(subWhere, c.sql)
		vals = append(vals, c.vals...)
	}
	query := fmt.Sprintf(`
		WITH RECURSIVE parent_of AS (
			SELECT entries.id, entries.parent_id FROM entries
			LEFT JOIN entry_types ON entries.type_id = entry_types.id
			WHERE entries.path GLOB ? AND %v
			UNION ALL
			SELECT parent_of.id, e.parent_id
			FROM parent_of
			JOIN entries AS e ON e.id = parent_of.parent_id
			WHERE e.parent_id IS NOT NULL
		)
		SELECT DISTINCT parent_of.parent_id FROM parent_of`, strings.Join(subWhere, " AND "))
	if inclusive {
		query += `
		UNION
		SELECT DISTINCT parent_of.id FROM parent_of`
	}
	return sqlCond{
		sql:  fmt.Sprintf("entries.id IN (%s)", query),
		vals: vals,
	}
}

// SearchEntriesByPropertyValues searches entries whose property value is one of the given values.
// Currently it only works well with text properties. Not sure I want more, as it is only used
// to search by id now.
func SearchEntriesByPropertyValues(db *sql.DB, ctx context.Context, path, prop string, vals []string) ([]*forge.Entry, error) {
	if path == "" {
		return nil, fmt.Errorf("entry path not specified")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ents, err := searchEntriesByPropertyValues(tx, ctx, path, prop, vals)
	if err != nil {
		return nil, err
	}
	err = tx.Commit()
	if err != nil {
		return nil, err
	}
	return ents, nil
}

func searchEntriesByPropertyValues(tx *sql.Tx, ctx context.Context, path, prop string, vals []string) ([]*forge.Entry, error) {
	// build main query
	qs := strings.Join(slices.Repeat([]string{"?"}, len(vals)), ", ")
	if path == "/" {
		path = ""
	}
	query := fmt.Sprintf(`
		SELECT
			entries.id,
			entries.path,
			entry_types.name,
			entries.archived,
			entries.created_at,
			(SELECT time FROM logs WHERE logs.entry_id=entries.id ORDER BY id DESC LIMIT 1),
			thumbnails.id
		FROM entries
		LEFT JOIN entry_types ON entries.type_id = entry_types.id
		LEFT JOIN thumbnails ON entries.id = thumbnails.entry_id
		LEFT JOIN default_properties ON entries.type_id = default_properties.entry_type_id
		LEFT JOIN properties ON entries.id = properties.entry_id AND properties.default_id = default_properties.id
		WHERE entries.path GLOB ?
			AND default_properties.name=?
			AND COALESCE(properties.val, default_properties.value) IN (%s)
	`, qs)
	queryVals := make([]any, 0, len(vals)+2)
	queryVals = append(queryVals, path+"/*", prop)
	for _, v := range vals {
		queryVals = append(queryVals, v)
	}
	rows, err := tx.QueryContext(ctx, query, queryVals...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return entryRowsToEntries(tx, ctx, rows)
}

func entryRowsToEntries(tx *sql.Tx, ctx context.Context, rows *sql.Rows) ([]*forge.Entry, error) {
	access := newAccessCache(ctx)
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
	err := loadEntryProperties(tx, ctx, ents, nil)
	if err != nil {
		return nil, err
	}
	return ents, nil
}

func expandSpecialValue(tx *sql.Tx, ctx context.Context, v string) string {
	if strings.HasPrefix(v, "@today") {
		day := time.Now().Local()
		if v == "@today" {
			return day.Format("2006/01/02")
		}
		// check if it is in @today+n or @today-n form
		suffix := v[len("@today"):]
		op := suffix[0]
		n, err := strconv.Atoi(suffix[1:])
		if err != nil {
			return v
		}
		// time.Hour is already a big number and
		// if n is also too big, e.g. 10000000000,
		// the duration will overflow.
		// let's limit n to +- 10000
		n = min(n, 10000)
		d := time.Duration(n) * 24 * time.Hour
		if op == '+' {
			day = day.Add(d)
		} else {
			day = day.Add(-d)
		}
		return day.Format("2006/01/02")
	}
	if v == "@user" {
		user := forge.UserNameFromContext(ctx)
		return user
	}
	return v
}

func expandValueForDate(tx *sql.Tx, ctx context.Context, v, cmp string) (string, string) {
	day := time.Now().Local()
	parseDate := func(v string) (string, bool) {
		if v == "" {
			// today
			return day.Format("2006/01/02"), true
		}
		sign := v[0]
		if v == "0" {
			sign = '+'
			v = "+0"
		} else if v[len(v)-1] == 'd' {
			v = v[:len(v)-1]
			if sign != '+' && sign != '-' {
				sign = '+'
				v = string(sign) + v
			}
		}
		if sign != '+' && sign != '-' {
			return v, false
		}
		n, err := strconv.Atoi(v[1:])
		if err != nil {
			return v, false
		}
		// time.Hour is already a big number and
		// if n is also too big, e.g. 10000000000,
		// the duration will overflow.
		// let's limit n to +- 10000
		n = min(n, 10000)
		d := time.Duration(n) * 24 * time.Hour
		var date time.Time
		if sign == '+' {
			date = day.Add(d)
		} else {
			date = day.Add(-d)
		}
		return date.Format("2006/01/02"), true
	}
	if v != "0" && !strings.HasPrefix(v, "+") && !strings.HasPrefix(v, "-") && !strings.Contains(v, "..") && !strings.HasSuffix(v, "d") {
		if cmp != "=" && cmp != "!=" && cmp != ":" && cmp != "!:" {
			// rest fills in the rest of the date when the user enters only yyyy or yyyy/mm
			// date <  2024  <=  date <  2024/00/00
			// date <= 2024  <=  date <= 2024/99/99
			// date >= 2024  =>  date >= 2024/00/00
			// date >  2024  =>  date >  2024/99/99
			// TODO: this complicates the logic, is it worth it?
			rest := "0000/00/00"
			if cmp == ">" || cmp == "<=" {
				rest = "9999/99/99"
			}
			dv := v
			if len(v) < len(rest) {
				dv += rest[len(v):]
			}
			return dv, ""
		}
		return v, ""
	}
	if strings.Contains(v, "..") {
		// range
		toks := strings.SplitN(v, "..", 2)
		ds, ok := parseDate(toks[0])
		if !ok {
			return v, ""
		}
		de, ok := parseDate(toks[1])
		if !ok {
			return v, ""
		}
		if ds > de {
			ds, de = de, ds
		}
		return ds, de
	}
	ds, _ := parseDate(v)
	return ds, ""
}
