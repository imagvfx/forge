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
		// Prevent search root become two slashes by adding slash again.
		search.SearchRoot = ""
	}
	wheres := make([]where, 0, len(search.Keywords))
	for _, kwd := range search.Keywords {
		kwd = strings.TrimSpace(kwd)
		if kwd == "" {
			continue
		}
		wh := where{}
		cmp := ""
		idx := len(kwd)
		// order of cmps are important. don't let prior values shadow later.
		// ex) if compare a keyword with "<" earlier, "<=" cannot be compared.
		cmps := []string{"=", "!=", ":", "!:", "<=", ">=", "<", ">"}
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
		if key == "" {
			// Invalid search. Having ':' or '=' without the keyword.
			continue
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
		// special keywords those aren't actual properties.
		// multiple queries on special keywords aren't supported yet and will pick up the last one.
		wheres = append(wheres, wh)
	}
	if len(wheres) == 0 {
		return nil, nil
	}

	// handle '(sub)', '(*)' queries separately to join them with INTERSECT.
	// eventually merge it to innerQueries.
	subQueries := make(map[string][]string)
	subVals := make(map[string][]any)
	allSubQueries := make(map[string][]string)
	allSubVals := make(map[string][]any)
	allSubInclusive := make(map[string]bool)

	innerQueries := make([]string, 0)
	innerVals := make([]any, 0)
	for _, wh := range wheres {
		sub := wh.Sub
		key := wh.Key
		rawval := wh.Val
		eq := wh.Equal()
		queries := make([]string, 0)
		queryVals := make([]any, 0)
		if wh.Key == "" {
			rawval := expandSpecialValue(tx, ctx, rawval)
			val := "*" + rawval + "*"
			// Generic search. Not tied to a property.
			// Materialized 'user' properties store accessor IDs, while defaults store accessor names.
			queries = append(queries, `
				(entries.path GLOB ? OR
					(default_properties.name NOT GLOB '.*' AND
						(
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
					)
				)
			`)
			pathl := rawval + "*"
			if !strings.HasPrefix(rawval, "/") {
				// relative path
				pathl = search.SearchRoot + "*" + rawval + "*"
			}
			queryVals = append(queryVals, pathl, val, val, val)
		} else if key == "path" {
			// special keyword "path"
			vals := wh.Values()
			if len(vals) != 0 {
				q := "("
				for i, v := range vals {
					if i != 0 {
						q += " OR "
					}
					q += "entries.path " + wh.Not() + wh.Equal() + " ?"
					queryVals = append(queryVals, v)
				}
				q += ")"
				queries = append(queries, q)
			}
		} else if key == "name" {
			// workaround to glob limitation.
			// exact values with glob query
			// eg. path (NOT) GLOB '*/fx'
			// user should provide the exact name.
			wh.Exact = true
			vals := wh.Values()
			wh.Exact = false
			if len(vals) != 0 {
				q := "("
				for i, v := range vals {
					if i != 0 {
						q += " OR "
					}
					q += "entries.path " + wh.Not() + wh.Equal() + " ?"
					queryVals = append(queryVals, "*/"+v)
				}
				q += ")"
				queries = append(queries, q)
			}
		} else if key == "type" {
			// special keyword "type"
			// could't think of in-exact type search
			wh.Exact = true
			vals := wh.Values()
			if len(vals) != 0 {
				q := "("
				for i, v := range vals {
					if i != 0 {
						q += " OR "
					}
					q += "entry_types.name " + wh.Not() + wh.Equal() + " ?"
					queryVals = append(queryVals, v)
				}
				q += ")"
				queries = append(queries, q)
			}
		} else if key == "has" {
			wh.Exact = true
			vals := wh.Values()
			if len(vals) != 0 {
				not := ""
				if wh.Exclude {
					not = "NOT"
				}
				q := "("
				for i, v := range vals {
					if i != 0 {
						q += " OR "
					}
					q += "entries.path || '/' || ? " + not + " IN (SELECT entries.path FROM entries)"
					queryVals = append(queryVals, v)
				}
				q += ")"
				queries = append(queries, q)
			} else {
				// "has=" means find entries which don't have any child.
				not := "NOT"
				if wh.Exclude {
					not = ""
				}
				q := "(entries.id " + not + " IN (SELECT entries.parent_id FROM entries WHERE entries.parent_id IS NOT NULL))"
				queries = append(queries, q)
			}
		} else if key == "updated" {
			wh.Exact = true // there will be too many results if we allow in-exact search.
			for _, v := range wh.Values() {
				q, vs := func() (string, []any) {
					if wh.Exclude {
						// there will be too many results.
						return "FALSE", nil
					}
					if wh.Cmp == "<" || wh.Cmp == "<=" || wh.Cmp == ">" || wh.Cmp == ">=" {
						ds, de := expandValueForDate(tx, ctx, v, wh.Cmp)
						if de != "" {
							// date range not suitable for these comparison types
							return "FALSE", nil
						}
						ts, err := time.Parse("2006/01/02", ds)
						if err != nil {
							return "FALSE", nil
						}
						if wh.Cmp == ">" {
							// for example, updated>-1 should be treated as updated>=0.
							// without this, updated>-1 will search everything updated the previous day.
							wh.Cmp = ">="
							ts = ts.Add(24 * time.Hour)
						}
						if wh.Cmp == "<=" {
							// updated<=0 should be able to search updates made today.
							wh.Cmp = "<"
							ts = ts.Add(24 * time.Hour)
						}
						q := "COALESCE(properties.updated_at, entries.created_at) " + wh.Cmp + " ?"
						return q, []any{ts}
					} else {
						ds, de := expandValueForDate(tx, ctx, v, wh.Cmp)
						ts, err := time.Parse("2006/01/02", ds)
						if err != nil {
							return "FALSE", nil
						}
						if de == "" {
							// value of updated_at is an exact time, but search cannot be worked that way.
							// define start and end of the day.
							te := ts.Add(24 * time.Hour)
							q := "COALESCE(properties.updated_at, entries.created_at) >= ?"
							q += " AND COALESCE(properties.updated_at, entries.created_at) < ?"
							return q, []any{ts, te}
						}
						te, err := time.Parse("2006/01/02", de)
						if err != nil {
							return "FALSE", nil
						}
						te = te.Add(24 * time.Hour)
						q := "COALESCE(properties.updated_at, entries.created_at) >= ?"
						q += " AND COALESCE(properties.updated_at, entries.created_at) < ?"
						return q, []any{ts, te}
					}
				}()
				queries = append(queries, q)
				queryVals = append(queryVals, vs...)
			}
		} else if strings.HasPrefix(key, "$") {
			envName := strings.TrimPrefix(key, "$")
			if envName == "" {
				continue
			}
			not := ""
			if wh.Exclude {
				not = "NOT"
			}
			q := "EXISTS (SELECT 1 FROM environs WHERE environs.entry_id = entries.id AND environs.name = ? AND " + not + " ("
			queryVals = append(queryVals, envName)
			vs := strings.Split(rawval, ",")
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
			queries = append(queries, q)
		} else {
			q := fmt.Sprintf("(default_properties.name=? AND ")
			queryVals = append(queryVals, key)
			not := ""
			if wh.Exclude {
				not = "NOT"
			}
			q += " " + not + " ("
			vs := strings.Split(rawval, ",")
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
					if v == "" {
						itemGlob = "''"
					} else {
						itemGlob = "'*' || char(10) || '" + v + "' || char(10) || '*'"
					}
				} else {
					itemGlob = "'*" + v + "*'"
				}
				// date
				dateCmp := ""
				dateVals := make([]any, 0)
				if wh.Cmp == "<" || wh.Cmp == "<=" || wh.Cmp == ">" || wh.Cmp == ">=" {
					ds, de := expandValueForDate(tx, ctx, v, wh.Cmp)
					if de != "" {
						// date range not suitable for these comparation types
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
				whereVals := make([]any, 0)
				if v != "" {
					userWhere = fmt.Sprintf(`EXISTS (
						SELECT 1 FROM accessors
						WHERE (
							(properties.id IS NOT NULL AND properties.val=accessors.id) OR
							(properties.id IS NULL AND default_properties.value=accessors.name)
						) AND (accessors.called %s ? OR accessors.name %s ?)
					)`, eq, eq)
					whereVals = append(whereVals, vl, vl)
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
							COALESCE(properties.val, default_properties.value) GLOB %s) OR
						(default_properties.type='date' AND %s) OR
						(default_properties.type='user' AND %s)
					)
				`, eq, itemGlob, dateCmp, userWhere)
				queryVals = append(queryVals, vl)
				queryVals = append(queryVals, dateVals...)
				queryVals = append(queryVals, whereVals...)
				q += vq
			}
			q += "))"
			queries = append(queries, q)
		}
		if sub != "" {
			if sub == "(*)" || strings.Contains(sub, "*") {
				if sub == "(*)" {
					sub = "*"
				}
				if allSubQueries[sub] == nil {
					allSubQueries[sub] = make([]string, 0)
					allSubVals[sub] = make([]any, 0)
				}
				allSubQueries[sub] = append(allSubQueries[sub], queries...)
				allSubVals[sub] = append(allSubVals[sub], queryVals...)
				allSubInclusive[sub] = true
			} else if sub == "(sub)" {
				sub = "**" // trick to distinquish it from * query
				allSubQueries[sub] = append(allSubQueries[sub], queries...)
				allSubVals[sub] = append(allSubVals[sub], queryVals...)
				allSubInclusive[sub] = false
			} else {
				subQueries[sub] = append(subQueries[sub], queries...)
				subVals[sub] = append(subVals[sub], queryVals...)
			}
			continue
		}
		where := "TRUE"
		if len(queries) != 0 {
			where = strings.Join(queries, " AND ")
		}
		query := fmt.Sprintf(`
			SELECT entries.id FROM entries
			LEFT JOIN default_properties ON entries.type_id=default_properties.entry_type_id
			LEFT JOIN properties ON entries.id=properties.entry_id AND properties.default_id=default_properties.id
			LEFT JOIN entry_types ON entries.type_id = entry_types.id
			WHERE %v
		`, where)
		innerQueries = append(innerQueries, query)
		innerVals = append(innerVals, queryVals...)
	}
	if len(subQueries) != 0 {
		// for example, search "(sub).prop=val"
		subs := make([]string, 0, len(subQueries))
		queries := make([]string, 0, len(subQueries))
		for sub, qs := range subQueries {
			subs = append(subs, sub)
			for _, q := range qs {
				if sub != "" {
					q += fmt.Sprintf(" AND entries.path GLOB '*/%v'", sub)
				}
				pq := fmt.Sprintf(`
					SELECT entries.id FROM entries
					LEFT JOIN default_properties ON entries.type_id=default_properties.entry_type_id
					LEFT JOIN properties ON entries.id=properties.entry_id AND properties.default_id=default_properties.id
					LEFT JOIN entry_types ON entries.type_id = entry_types.id
					WHERE %v
				`, q)
				nParent := strings.Count(sub, "/") + 1
				for range nParent {
					pq = fmt.Sprintf("SELECT DISTINCT entries.parent_id FROM entries WHERE entries.id IN (%v)", pq)
				}
				queries = append(queries, pq)
			}
		}
		query := fmt.Sprintf(`
			SELECT DISTINCT entries.id FROM entries WHERE entries.id IN (%v)
		`, strings.Join(queries, " INTERSECT "))
		innerQueries = append(innerQueries, query)
		for _, sub := range subs {
			innerVals = append(innerVals, subVals[sub]...)
		}
	}
	for sub := range allSubQueries {
		allQ := allSubQueries[sub]
		allV := allSubVals[sub]
		// for example, search "(*).prop=val"
		where := ""
		for i, q := range allQ {
			if i != 0 {
				where += `
					AND `
			}
			where += fmt.Sprintf(`entries.id IN (
						SELECT entries.id FROM entries
						LEFT JOIN default_properties ON entries.type_id=default_properties.entry_type_id
						LEFT JOIN properties ON entries.id=properties.entry_id AND properties.default_id=default_properties.id
						LEFT JOIN entry_types ON entries.type_id = entry_types.id
						WHERE %v
				)`, q)
		}
		query := fmt.Sprintf(`
			WITH RECURSIVE parent_of as (
				SELECT id, parent_id from (
					SELECT entries.id, entries.parent_id FROM entries
					WHERE entries.path GLOB %v AND %v
				)
				UNION ALL
				SELECT
					parent_of.id,
					(SELECT parent_id from entries WHERE entries.id=parent_of.parent_id) ancestor
				FROM parent_of
				WHERE ancestor IS NOT NULL
			)
			SELECT DISTINCT parent_of.parent_id FROM parent_of`, "'*/"+sub+"'", where)
		if allSubInclusive[sub] {
			query += `
			UNION
			SELECT DISTINCT parent_of.id FROM parent_of`
		}
		innerQueries = append([]string{query}, innerQueries...)
		innerVals = append(allV, innerVals...)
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
		whereArchived = "entries.archived=0"
	}
	whereRoot := "entries.path GLOB ?"
	vals = append(vals, search.SearchRoot+`/*`)
	whereInner := "TRUE"
	if len(innerQueries) != 0 {
		whereInner = ""
		for i, q := range innerQueries {
			if i != 0 {
				whereInner += `
		AND `
			}
			whereInner += fmt.Sprintf("entries.id IN (%s)", q)
		}
		vals = append(vals, innerVals...)
	}
	query := fmt.Sprintf(queryTmpl, whereArchived, whereRoot, whereInner)
	if false {
		// We need these prints time to time. Do not delete.
		// NOTE: don't sure this query will be valid. it could fall especially when a value has quote(') in it.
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

// SearchEntriesByPropertyValues search entries those property value is one of suggested values.
// Currently it only works well with text properties. Not sure I want more as it is only used
// for search by id now.
func SearchEntriesByPropertyValues(db *sql.DB, ctx context.Context, path, prop string, vals []string) ([]*forge.Entry, error) {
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
		WHERE entries.path GLOB '%s/*'
			AND default_properties.name='%s'
			AND COALESCE(properties.val, default_properties.value) IN (%s)
	`, path, prop, qs)
	queryVals := make([]any, 0, len(vals))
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
		err = userRead(tx, ctx, e.Path)
		if err != nil {
			var e *forge.NotFoundError
			if !errors.As(err, &e) {
				return nil, err
			}
			// userRead returns forge.NotFoundError
			// because of the user doesn't have permission to see the entry.
			continue
		}
		ents = append(ents, e)
	}
	for _, e := range ents {
		e.Property = make(map[string]*forge.Property)
		props, err := entryPropertiesByID(tx, ctx, e.ID)
		if err != nil {
			return nil, err
		}
		for _, p := range props {
			e.Property[p.Name] = p
		}
	}
	return ents, nil
}

func expandSpecialValue(tx *sql.Tx, ctx context.Context, v string) string {
	if strings.HasPrefix(v, "@today") {
		day := time.Now().Local()
		if v == "@today" {
			return day.Format("2006/01/02")
		}
		// check it is @today+n, @today-n form
		suffix := v[len("@today"):]
		op := suffix[0]
		n, err := strconv.Atoi(suffix[1:])
		if err != nil {
			return v
		}
		// time.Hour is already a big number and
		// if n is also too big, i.e 10000000000,
		// ParseDuration will raise error.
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
		// if n is also too big, i.e 10000000000,
		// ParseDuration will raise error.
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
			// dateRest fills rest date when user put imcomplete yy or yy/mm format
			// date <  2024  <=  date <  2024/00/00
			// date <= 2024  <=  date <= 2024/99/99
			// date >= 2024  =>  date >= 2024/00/00
			// date >  2024  =>  date >  2024/99/99
			// TODO: this complecates logic, is it worth?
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
