---
name: forge-cmd
description: >-
  Reference for cmd/forge HTTP server, page handlers, JSON POST API,
  authentication, sessions, templates, and startup flags. Use when working on
  cmd/forge, routing, web UI, API endpoints, login, or server deployment.
---

# Forge Command and HTTP Layer

`cmd/forge` is the main server binary. Its handlers call `service/sqlite`
directly with the shared `*sql.DB` and render the results with templates.
It owns HTTP, rendering, and thumbnail resizing (`thumbnail.go`); data rules
stay in `service/sqlite`.

## Files

- `cmd/forge/main.go`: flag parsing, config loading, database init and seeding,
  route registration, and HTTP/HTTPS startup.
- `cmd/forge/page_handler.go`: HTML page handlers, thumbnail serving, Excel
  download and backup, and user data routes.
- `cmd/forge/api_handler.go`: POST-only JSON API handlers under `/api/`.
- `cmd/forge/handler_func.go`: template helper functions for BML templates.
- `cmd/forge/login_handler.go`: Google OIDC login, callback, and logout.
- `cmd/forge/session.go`: `securecookie` helpers and `AppSessionManager`.
- `cmd/forge/thumbnail.go`: resizes uploaded images, keeping the ratio, to
  webp fitting in 512x288 and a tiny jpeg fitting in 192x108 for Excel.
  Excel export converts old thumbnails without tiny on the spot and stores
  them with `SetTinyThumbnails`.
- `cmd/forge/sub_entry.go`: `readSubEntries` reads exposed sub-entries of many
  parents in batches, for the entry page and the Excel download.
- `cmd/forge/tmpl/`: BML templates and templated CSS (`entry.bml.css`).
  `updated-by.bml` lists the changes of one `ctx_id` (`/updated-by`), linked
  from the item history, which also posts reverts to `/api/revert`.
  `assigned.bml` (`/assigned`) lists a page of unseen changes on the user's
  assigned entries. Opening it without `until` moves the seen mark, and its
  query (`days`, `after`, the old mark, `until`, `offset`) picks the page,
  which it fetches and swaps in place.
  Its data lives in the `assigned_page` user data section. `nav.bml` links
  it with a bell, dimmed unless `/api/has-unseen-changes` says otherwise.
- `cmd/forge/asset/`: client-side JS, static CSS, icons, and images served
  under `/asset/`. `common.js` has `confirmDialog`, the shared confirm popup.
- `cmd/forge/config/`: `forge.toml` and `entry.toml`.
- `etc/forge.service`: systemd service unit template.

## Startup and Flags

`main.go` accepts these flags:

- `-addr`: bind address (`0.0.0.0:80:443` by default). In HTTPS mode, two ports
  enable HTTP-to-HTTPS redirect from the first port to the second.
- `-host` / `FORGE_HOST`: public hostname used in OIDC redirect URI.
- `-domain` / `FORGE_DOMAIN`: comma list of mail domains allowed to log in,
  or `*` for every domain (defaults to the root domain of the host). The
  Google login page shows only that domain's accounts for one domain, and
  every Workspace account for several.
- `-insecure`: run plain HTTP without TLS cert/key files.
- `-dev`: bypass login and sign in as `-dev-user`.
- `-dev-user` / `FORGE_DEV_USER`: user email for `-dev` mode (auto-created if
  missing without changing permissions).
- `-cert`, `-key`: TLS files (`cert.pem`, `key.pem`) used when not insecure.
- `-cookie-hash`, `-cookie-block`: key files for `securecookie`, auto-generated
  with mode `0600` if missing.
- `-db`: SQLite database path (`forge.db` by default).

`main.go` always runs `sqlite.Init`. When `-db` is newly created, it also seeds
entry types and defaults from `config/entry.toml` using the `system` user
context.

## Page and API Conventions

- `pageHandler.Handler` decodes the browser `session` cookie. Unauthenticated
  requests render `login.bml` instead of redirecting. Authenticated requests
  attach a UUID `ctx_id` and `user` to `context.Context`.
- `apiHandler.Handler` requires HTTP `POST`. It accepts either a `session` form
  value (for external apps) or the browser `session` cookie, attaches `ctx_id`,
  `time`, and `user` to `context.Context`, and returns `forge.APIResponse` JSON
  (`Msg`, `Err`).
- `httpStatusFromError` maps `nil` to 200, `forge.NotFoundError` to 404,
  `forge.UnauthorizedError` to 401, and other errors to 400.
- `/api/update-property` sets one value on many `path`s, each saved on its own.
  It returns every changed property, so the page can also refresh an entry and
  its current version together.
  `/api/update-properties` takes repeated `path`, `name`, and `value` matched by
  order, like `/api/get-properties`, and saves all of them or none.
- `/api/submit-version` takes one `path` and `version`, and repeated `name` and
  `value` matched by order. It adds the version, fills it, and makes it current,
  or changes nothing. Names in `version_properties` go to the version, and the
  others to the entry. An existing version is an error. To submit to it again,
  use `/api/update-properties`.
- Templates are loaded from `tmpl/*` via `github.com/kybin/bml`.

## Authentication and Sessions

- Browser login uses Google OIDC (`/login`, `/login/callback/google`) with
  `OIDC_CLIENT_ID` and `OIDC_CLIENT_SECRET`. New users are auto-created on first
  login.
- Sessions are stored in the `session` cookie encoded with `securecookie`.
  The cookie is `HttpOnly`, `SameSite=Lax`, and `Secure` unless `-insecure`.
- Each login adds a row in `sessions` and puts its id in the cookie as `sid`.
  `checkSession` runs on every page and API request: a deleted `sid` sends
  pages to `/login` and fails API calls with `please login`. A cookie with no
  `sid` (made before this) is accepted until it expires.
- `/logout` deletes the `sid` row, then clears the cookie. An app login gets
  its own `sid`, so a browser logout keeps the app signed in.
- An app opens `/login` with `app_port` and `app_state`. After the login, the
  callback renders `app_login_post.bml`, which posts `user`, `session`, and
  `state` to `http://127.0.0.1:<app_port>/login`. The app answers with a
  redirect to `/app-login-completed`. `appLoginAction` checks the port and
  state, and the server never takes the address itself from the client.
  In `-dev` mode, a page opened without a session signs in as the dev user at
  once. `/login` posts to the app at once when `app_port` is set.
  Without it, `/login` shows `dev_login.bml`, which has a button to sign in
  as the dev user and a link to `/app-login-test`. That page, served only in
  `-dev` mode, shows how to test an app login by hand. Its `nc` loop prints
  each post and answers with the redirect the app sends, so the tab ends on
  `/app-login-completed`.
- Older apps wait on `/api/app-login` with a `key` while the user logs in
  through a browser with `app_session_key`. `AppSessionManager` delivers the
  encoded session over a channel with a 5-minute timeout. Remove it once
  every app posts through its loopback port.

## Entry Page UI Conventions

- Entry DOM hierarchy uses `.dirEntry` (current directory entry at the top),
  `.entry` (listed child or search result entries), and `.subEntry` (nested
  inside `.entry`).
- Entry pages leave out sub entries of types with the `hidden` global. The
  button at the end of the version row lists versions by their type.
- The version row at the top of an entry page switches versions in the page.
  Values of versions are infos of the version entries, so `propertyPath` in
  `entry.js` gives the entry to read or save for the version shown. History is
  the exception: for any version shown it opens that of the entry itself,
  which has the logs before the versions and then those of each version, with
  the current one at the end.
- On the page of a version, the values copied to its parent have a background:
  yellow for a past version, and blue for the current one. The page of the
  parent uses the same colors for the version picked in the version row.
- Multi-selection works at the `.entry` level only, not `.subEntry`.
- Property popups for `.entry` and its `.subEntry` items open only in edit
  mode, while `.dirEntry` triggers work in normal mode too.
- `#updatePropertyPopup` is a standalone overlay (never nested inside triggers)
  opened by `.statusDot`, `.subEntry`, or `.infoTitle`.
- Exposed sub-entries come from the `expose_sub_entries` global of the entry
  type. An empty value shows direct children (read in batches with
  `ParentPaths`); a list of types finds descendants of those types with
  `AncestorPaths`. `readSubEntries` does both.
- `.subEntry` items use only `status`, `assignee`, `reviewer`, and `due`, plus
  the type's `EntryPageSortProperty`, so `handleEntry` loads only those.
  `statusSummary` counts the evaluated `status`.
- An entry without a thumbnail inherits the closest ancestor's thumbnail.
  `handleEntry` checks each path once per request.
- Excel download and backup put thumbnails in a `*thumbnail` column. Bulk
  update reads only a column named `thumbnail`, so uploading an exported file
  keeps the stored thumbnails.
