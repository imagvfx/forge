#!/usr/bin/env bash
# Remove materialized properties that were never updated and still match
# their entry type default value.
# Run without -apply first to inspect counts and sample rows.

set -euo pipefail

# usage prints command line usage and exits with failure.
usage() {
	echo "usage: $0 [-apply] <db-path>" >&2
	exit 1
}

apply=0
if [[ "${1:-}" == "-apply" ]]; then
	apply=1
	shift
fi

if [[ $# -ne 1 ]]; then
	usage
fi

db="$1"
if [[ ! -f "$db" ]]; then
	echo "db file not found: $db" >&2
	exit 1
fi

target_where="
	dp.name != '.predefined_sub_entries'
	AND (
		(dp.type NOT IN ('user', 'entry_path', 'entry_name', 'entry_link', 'tag')
			AND p.val = dp.value)
		OR (dp.value = '' AND p.val = '')
		OR (dp.type = 'user' AND dp.value != '' AND EXISTS (
			SELECT 1 FROM accessors a
			WHERE a.is_group = 0
				AND a.name = dp.value
				AND p.val = CAST(a.id AS TEXT)
		))
	)
	AND EXISTS (
		SELECT 1 FROM logs l
		WHERE l.entry_id = p.entry_id
			AND l.ctg = 'property'
			AND l.name = dp.name
			AND l.action = 'create'
	)
	AND NOT EXISTS (
		SELECT 1 FROM logs l
		WHERE l.entry_id = p.entry_id
			AND l.ctg = 'property'
			AND l.name = dp.name
			AND l.action != 'create'
	)
"

if [[ "$apply" -eq 0 ]]; then
	sqlite3 -bail -batch "$db" <<SQL
.timeout 5000
.headers on
.mode column
SELECT
	(SELECT COUNT(*) FROM properties) AS total_properties,
	COUNT(*) AS prunable_properties
FROM properties p
JOIN default_properties dp ON dp.id = p.default_id
JOIN entries e ON e.id = p.entry_id AND e.type_id = dp.entry_type_id
WHERE $target_where;

SELECT
	et.name AS entry_type,
	dp.name AS property,
	dp.type AS type,
	COUNT(*) AS count
FROM properties p
JOIN default_properties dp ON dp.id = p.default_id
JOIN entries e ON e.id = p.entry_id AND e.type_id = dp.entry_type_id
JOIN entry_types et ON et.id = dp.entry_type_id
WHERE $target_where
GROUP BY et.name, dp.name, dp.type
ORDER BY count DESC, et.name ASC, dp.name ASC;

SELECT
	p.id,
	e.path,
	dp.name AS property,
	p.val
FROM properties p
JOIN default_properties dp ON dp.id = p.default_id
JOIN entries e ON e.id = p.entry_id AND e.type_id = dp.entry_type_id
WHERE $target_where
ORDER BY p.id ASC
LIMIT 10;
SQL
	echo "dry-run complete (pass -apply to delete)"
	exit 0
fi

sqlite3 -bail -batch "$db" <<SQL
.timeout 5000
PRAGMA foreign_keys = ON;
BEGIN IMMEDIATE;
DELETE FROM properties
WHERE id IN (
	SELECT p.id
	FROM properties p
	JOIN default_properties dp ON dp.id = p.default_id
	JOIN entries e ON e.id = p.entry_id AND e.type_id = dp.entry_type_id
	WHERE $target_where
);
SELECT 'deleted: ' || changes();
COMMIT;
SELECT 'remaining: ' || COUNT(*) FROM properties;
SQL
