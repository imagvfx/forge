---
name: forge-service
description: >-
  Reference for service/sqlite database schema, property validation and
  evaluation, environ and access inheritance, search queries, and audit logs.
  Use when working on service/sqlite logic.
---

# Forge SQLite Service Layer

`service/sqlite` stores Forge data using `github.com/mattn/go-sqlite3`.
`cmd/forge` calls its exported functions (`func(db *sql.DB,
ctx context.Context, ...)`) directly. Each wraps an unexported transaction
helper (`func(tx *sql.Tx, ctx context.Context, ...)`).
The exported functions own every data rule: they reject empty arguments
before opening a transaction, and sort property, environ, and access lists by
name.

## Database Setup

- `sqlite.Open` enables `PRAGMA journal_mode = wal`, `PRAGMA strict = ON`, and
  `PRAGMA foreign_keys = ON`.
- `sqlite.Init` creates all tables and indexes if they do not exist and seeds:
  - `root` entry type and `/` root entry (ID 1).
  - Built-in `everyone` and `admin` groups in `accessors`.

## Tables and Modules

- `entries` (`entry.go`): tree nodes with `parent_id`, unique `path`, `type_id`,
  `created_at`, and `archived`.
- `entry_types` (`type.go`): base types without dots and override types with
  dots (such as `category.shot`).
- `default_sub_entries`, `default_properties`, `default_environs`,
  `default_accesses` (`default.go`): type-level defaults created automatically
  for new entries.
- `globals` (`global.go`): type-level shared values without per-entry overrides.
- Versions (`version.go`): the `version_type` global of a type names the type of
  its versions, which are sub entries. Without it, the type has no versions. The
  `version_properties` global lists what belongs to them, such as `review
  preview output`, and both types need those properties. The `version` property
  holds the name of the current one. `updateProperty` keeps the entry and its
  current version the same, and `setProperty` writes one entry only. `AddEntry`
  does not make a version current. Set the `version` property after it.
  `SubmitVersion` adds a version, fills it, and makes it current in one
  transaction. Only the types in `copyTypes`, such as `text` and `date`, can be
  version properties.
- `properties` (`property.go`): per-entry values referencing
  `default_properties`.
- `environs` (`environ.go`): per-entry typed key-value pairs that inherit down
  the entry tree.
- `thumbnails` (`thumbnail.go`): WebP bytes per entry (older ones are PNG),
  and an optional tiny JPEG. Updating `data` without `tiny` clears it.
- `logs` (`log.go`): audit logs with `ctx_id`, `entry_id`, `user`, `action`,
  `ctg`, `name`, `typ`, `val`, and `time`. `index_logs_ctx_id` serves
  `ContextLogs`, which lists a context's logs the user can read. `revert.go`
  holds `Revert`, which can run as a dry run to report what it would change.
  Values copied from a version have the `copy` action, not `update`, so
  `Revert` skips them.
  `assigned.go` holds `AssignedChanges`, which reads updates and deletes
  newest first and stops at the time window, as `time` has no index. It
  drops overwritten changes, own changes, and deletes in Go, filters the
  whole window, groups it by entry in the order the finder asks, then finds
  before values only for the page. It finds
  assignees by scanning `properties`, which is fast enough without an index
  on `val`.
- `accessors`, `group_members` (`accessor.go`, `user.go`, `group.go`,
  `member.go`): shared table for users (`is_group=false`) and groups
  (`is_group=true`), plus memberships.
- `access_controls` (`access.go`): per-entry `r` or `rw` rules for accessors.
- `user_settings` (`setting.go`): per-user UI preferences including
  `show_archived`.
- `user_data` (`user_data.go`): arbitrary per-user section/key/value data.
  The `assigned_page` user data section keeps `parents`, `children`,
  `sort` (`entry_updated` or `entry_name`; the older `updated` and `name`
  read as these), `order` (`oldest` flips the sort), and `seen_until`
  (the last seen log id).
- `sessions` (`session.go`): login session ids with `user` and `created_at`.
  `AddSession` removes rows older than 30 days, the `securecookie` lifetime.

## Property Validation and Evaluation

- `validate.go` validates and normalizes values before writing. Reference types
  (`user`, `entry_path`, `entry_name`, `.predefined_sub_entries`) are stored as
  numeric IDs.
- `eval.go` resolves raw database values into display (`Eval`) and editable
  (`Value`) forms on read, setting `ValueError` if invalid.
- Supported types: `text`, `int`, `date`, `timecode`, `user`, `entry_path`,
  `entry_name`, `entry_link`, `tag`, and `search`.
- Special properties: `.sub_entry_types` and `.predefined_sub_entries`. An
  exact name in the latter fixes the type, but `*` applies only to entries of
  its base type.

## Inheritance and Access Control

- Environs: `EntryEnvirons` walks from the target path up to `/` and keeps the
  closest definition for each key. `GetEnvirons` returns only local environs.
- Access control (`access.go`):
  - Disabled users are rejected.
  - `system` and members of `admin` always get `rw`.
  - Every enabled user can read `/`.
  - Closer entries override ancestor entries.
  - On the same entry, a user rule overrides group rules; across multiple
    groups, the most permissive mode wins.
  - Missing read access returns `forge.NotFoundError` to hide the entry;
    read-only access returns `forge.UnauthorizedError` on write.
  - `accessCache` resolves modes recursively (own rules, else the parent's
    mode) and caches them by path and group membership. `findEntries` and
    `entryRowsToEntries` share one cache per lookup and skip entries that
    return `forge.NotFoundError`.
  - `isGroupMember` treats `everyone` and `everyone@<domain>` as including
    every user.

## Search

`search.go` parses keyword tokens under a search root and supports operators
`=`, `!=`, `:`, `!:`, `<=`, `>=`, `<`, and `>`. Queries filter archived entries
according to the caller's `show_archived` setting.

A type with the `hidden` global set to `1`, such as `version`, is left out
unless the query has a type. The same goes for the entries that `(sub).` and
wildcard clauses look into, such as `(sub).type=version`.

## Query Performance

- Each exported method opens its own transaction and reads the user's
  `show_archived` setting, so calling one in a handler loop adds fixed cost per
  call. Prefer batched finder fields (`ParentPaths`, `PropertyFinder.EntryIDs`).
- Properties join `default_properties` with stored `properties`; unstored ones
  use the default value. Reference types (`user`, `entry_path`, `entry_name`)
  run extra queries during evaluation.
- Bind whole GLOB patterns (`path GLOB ?` with `path + "/*"`) so SQLite uses
  `index_entries_path`. A pattern built in SQL (`? || '/*'`) scans the table.
  `ChildPath` matches the other way around and cannot use the index.
- `Init` drops `index_entries_archived`, because SQLite picked it over the path
  index for search. Search filters with `+entries.archived=0` so the column
  cannot pick an index.
- The bundled SQLite allows 32766 variables per query. Batched `IN` lists use
  chunks of 500.
- Check slow queries with `EXPLAIN QUERY PLAN`. pprof cannot tell which query
  is slow, because go-sqlite3 runs `sqlite3_step` in another goroutine.
