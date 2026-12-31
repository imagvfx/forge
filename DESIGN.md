# Forge Design

Forge is a production tracking and pipeline data server written in Go. It stores
hierarchical production entries in SQLite and serves a web interface and a JSON
POST API.

## Architecture

The codebase has three layers:

- Core (`package forge` at the repository root): defines domain types
  (`forge.go`), shared errors and context helpers (`service.go`), config
  loading (`config.go`), OIDC settings (`oidc.go`), and the API response type
  (`api.go`).
- Service (`service/sqlite`): owns every data rule. It checks arguments,
  validates values, enforces access, and stores and reads data with SQLite.
  See the `forge-service` skill for schema, evaluation, search, and access
  control details.
- HTTP and UI (`cmd/forge`): reads requests, calls `service/sqlite`, and
  renders the results as web pages or JSON POST API responses. It also
  handles authentication, static assets, and thumbnail resizing. See the
  `forge-cmd` skill for flags, handlers, templates, and session details.

## Core Concepts

- Entry types: base types (such as `show`, `shot`, `asset`, `part`, `elem`,
  `ver`) and override types (such as `category.shot`, `group.asset`).
- Defaults and globals: defaults belong to an entry type and define initial
  properties, environs, accesses, and sub-entries; globals are shared at the
  entry type level without per-entry overrides.
- Audit logs: changes record user, action, category, target, value, and a
  per-request `ctx_id` for grouping bulk updates.
- Users and groups: accounts, group memberships, per-user UI settings, and
  custom client data.

## Domain Model

### Entry

An entry is a node in a single tree rooted at `/`, identified by its path and
assigned a base entry type. Entries can hold an optional thumbnail and can be
archived to hide them from default views and searches without deleting them.

- Base vs override types: every entry belongs to a base type. Override types
  (such as `category.shot`) act only as creation templates that override
  initial property, environ, or access values and create default sub-entries.
- Type inference: when a child entry is created without an explicit type, its
  type can be inferred from the parent's allowed or predefined sub-entry rules.
- Tree operations: renaming an entry updates all descendant paths; deleting an
  entry removes its subtree and all attached data.
- Thumbnails: an uploaded image is stored at its own ratio without margins,
  so each view fills the rest with its own background. A smaller JPEG copy is
  kept for places that cannot show the main format, such as Excel. It is
  derived data: replacing the image clears it, and an export can fill it in
  without access checks or logs. See `doc/thumbnail.md`.

### Version

A version is an entry under the entry it is a version of, such as `v003` of a
part. It is one submission with its own paths and direction, so the next one
adds a new version and leaves the old one as it was. The status is where the
work of the part is now, so it stays on the part.

- Type: each entry type chooses the type of its versions, so versions of parts
  and shots can have different properties. A type without one has no versions.
- Current version: an entry names one of its versions as the current one. The
  version owns the values, and the entry keeps a copy, so lists and searches
  of entries need not read versions. A change on either one changes both.
- Adding: a version is added like any other entry, and holds only what was
  submitted with it. It does not become current by itself, so it can be filled
  in first, and what it shows is what its parent will have. A program that
  already has all the values can submit them at once: the version is added,
  filled, and made current together with changes of the entry, or not at all.
- Losing it: when the current version is renamed or deleted, the entry keeps
  the values and works as one without versions.
- Lists: a type can be hidden, and versions are. Entries of a hidden type stay
  out of lists and searches unless asked for, as each version would come along
  with its entry.

### Property

A property is a typed attribute scoped to a single entry. Properties are not
inherited from parent entries; their definitions come from the entry's base
type.

- Lazy storage: adding a default property or creating an entry does not create
  per-entry rows for base defaults. Reads and searches fall back to the type
  default, and an entry stores its own value only when modified to a
  non-default value or overridden at creation.
- Validation and evaluation: writes validate and normalize input into an
  internal form (such as IDs for references to users or other entries). Reads
  resolve that form into `Eval` (the value shown to the user) and `Value` (the
  input or prompt value used when editing).
- Special rules: assigning a user to `assignee` grants that user read-write
  access on the entry. Entry types can also delegate write permission for
  specific properties to the assignee of a named sub-entry.

### Environ

An environ is a typed key-value setting attached to an entry and inherited
down the entry tree. Unlike properties, environs are free-form per entry rather
than fixed to an entry type schema.

- Inheritance: resolving environs for an entry walks up to `/` and keeps the
  closest definition for each key. Local-only inspection returns just the
  environs defined directly on that entry.
- Defaults and overrides: type-level default environs are copied onto entries
  when added or created. Environs use the same type validation and evaluation
  as properties and can be overridden per user.

### Access

An access rule grants read (`r`) or read-write (`rw`) permission on an entry
to a user or a group. Rules inherit down the entry tree.

- Precedence: disabled users are always denied. Admins always have read-write
  access, and enabled users can always read `/`. Closer entries override
  ancestors. On the same entry, a user rule overrides group rules; across
  multiple groups, the most permissive mode wins.
- Locality: a path's mode comes only from the rules on the path itself, or
  else from its parent's mode. New rule kinds (such as deny rules) should keep
  this shape, so a parent's result can be reused for its children.
- Existence hiding: missing read access is reported as not found so callers
  cannot tell whether a hidden entry exists. Read-only access rejects writes
  as unauthorized.
- Defaults: type-level default access rules are copied onto entries when added
  or created.

### Audit Log

Every change is logged. One request shares one context ID, so a bulk update
can be viewed and undone as a unit.

- Revert: a change can be reverted for one item, or for every item in its
  context. Each item goes back to its value before the change, or to the
  default when there is none. Tag and entry link values flip the added and
  removed lines instead, so later edits to other lines stay.
- Copies: a value an entry takes from its version is logged as a copy. A revert
  changes only the version it came from, and the copy follows. The history of
  an entry shows the changes of each version instead of the copies.
- A revert changes every item or none: if the user cannot change one of them,
  the whole revert fails, so a bulk update is never left half undone.
- Items that already hold the earlier value are skipped. A revert is a normal
  change and is logged under its own context.
- Context view: the changes of a context are listed by entry, and entries the
  user cannot read are left out.

### Assigned Changes

A user sees what others changed on the entries assigned to them, so they do
not miss a change that affects their work.

- Scope: the assigned entries that are not archived, plus their ancestors up
  to the root and their descendants. Ancestors are on and descendants are
  off until the user changes them, and the choice is kept per user.
- Only property and environ updates by others show, from entries the user can
  read. An entry shows once even when reached from several assigned entries.
- Each change shows the value before it. Tag and entry link changes
  already show only what changed.
- Views: the unseen changes, or all changes of the last 1 or 3 days, seen
  or not. Changes older than 30 days do not show.
- Order: the changes of an entry always sit together. By time, the entry
  changed last comes first and its changes go by item name. By name,
  entries go by path and their changes go newest first. The user can flip
  the order of the entries. The choices are kept per user. Users show by
  how they are called.
- Overwritten: a change does not show when a later change, by anyone,
  set the same item again. It is left out before paging, so a page is not
  short. Tag and entry link changes are never overwritten.
- Pages: the list shows a page at a time. It holds to the latest change when
  it was opened, so a new change does not shift the pages; changing the
  sort, order or scope takes the latest changes again. A page keeps each
  entry whole, so it may hold a few more changes.
- Seen mark: opening the list marks all changes up to the latest one as
  seen, and the list shows the changes after the old mark. Users did not
  mark them by hand. The list keeps the old mark while it is open, so its
  pages, views and options still show the same changes, and the next visit
  shows only newer ones.


### Session

A login starts a session that the server keeps, and the browser holds it in
a cookie.

- Logout ends the session on the server, so a copy of the cookie stops
  working too.
- An app login gets its own session, so a browser logout keeps the app signed
  in.
- An app session goes only to the app's port on the user's own machine, so a
  login link someone else made cannot hand them the session.
- Sessions end after 30 days. Older cookies with no server session are
  accepted until they expire.
