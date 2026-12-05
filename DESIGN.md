# Forge Design

Forge is a production tracking and pipeline data server written in Go. It stores
hierarchical production entries in SQLite and serves a web interface and a JSON
POST API.

## Architecture

The codebase has three layers:

- Core (`package forge` at the repository root): defines domain types
  (`forge.go`), the `Service` interface (`service.go`), the `Server` wrapper
  (`server.go`), config loading (`config.go`), OIDC settings (`oidc.go`), and
  the API response type (`api.go`).
- Service (`service/sqlite`): implements `forge.Service` using SQLite. See the
  `forge-service` skill for schema, evaluation, search, and access control
  details.
- HTTP and UI (`cmd/forge`): serves web pages, JSON POST APIs, authentication,
  and static assets. See the `forge-cmd` skill for flags, handlers, templates,
  and session details.

## Core Concepts

- Entries: a tree of nodes rooted at `/`, each identified by a unique path and
  assigned an entry type. Entries can be archived without deleting them.
- Entry types: base types (such as `show`, `shot`, `asset`, `part`, `elem`,
  `ver`) and override types (such as `category.shot`, `group.asset`).
- Defaults and globals: defaults belong to an entry type and are created
  automatically for new entries; globals are shared at the entry type level.
- Properties and environs: typed values attached to entries. Properties are
  scoped to each entry; environs inherit down the tree from parent entries.
- Access control: `r` or `rw` rules assigned to users and groups (`accessors`),
  inherited down the entry tree.
- Audit logs: changes record user, action, category, target, value, and a
  per-request `ctx_id` for grouping bulk updates.
- Users and groups: accounts, group memberships, per-user UI settings, and
  custom client data.

