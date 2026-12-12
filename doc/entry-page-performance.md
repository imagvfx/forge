# Entry Page and Search Performance

Large searches on the entry page are slow on both the server and the browser.
The slowdown is sharpest when searching shots, because each shot also loads and
renders its exposed sub-entries (`part`).

## Server Bottlenecks

A single search for 1,000 shots with 6 parts each touches around 7,000 entries
and triggers tens of thousands of SQLite queries.

- Sub-entry loop per result: `handleEntry` in `cmd/forge/page_handler.go` calls
  `SubEntries` or `FindEntries` in a separate transaction per matched shot.
- Missing `entries(parent_id)` index: `entries` indexes `path`, `archived`, and
  `type_id`, but not `parent_id`, so parent-based child lookups scan more rows
  than needed.
- Per-entry access checks: `entryRowsToEntries` and `findEntries` call
  `userRead` on every entry. For non-admin users, `userAccessMode` in
  `service/sqlite/access.go` walks up to `/` and queries access rules and group
  memberships again for every entry, even when thousands of entries share the
  same parent path.
- Per-entry property queries and evaluation: every entry runs its own
  `entryPropertiesByID` query. Inside `findProperties`, reference types such as
  `user`, `entry_path`, and `entry_name` run extra queries per property in
  `service/sqlite/eval.go`.
- Unused sub-entry properties: `.subEntry` items in `cmd/forge/tmpl/entry.bml`
  only show `status`, `assignee`, `reviewer`, and `due`, yet the server loads
  and evaluates every property on each sub-entry.
- Uncached missing thumbnails: `handleEntry` caches ancestor paths that have a
  thumbnail, but does not cache ancestors without one. Many shots without
  thumbnails repeatedly call `GetEntry` (including full property loads) up to
  `/`.

## Browser and HTML Bottlenecks

On a fast office LAN, sending several megabytes of raw HTML takes only tens of
milliseconds. Response compression (`gzip`) takes little CPU time (around
10-30 ms for 5 MB) and helps on Wi-Fi or VPN links, but it does not reduce the
browser work after decompression.

The real client cost is that several megabytes of HTML turn into around 100,000
DOM nodes.

- Repeated sub-entry markup: every `.subEntry` repeats full entry paths in
  `data-entry-path` and `data-copy-key`, and every parent `.entry` renders
  `.subEntryAdderLoader` and `.subEntryAdder` even outside edit mode.
- Hidden content rendered upfront: all filtered `.entryProperties` and
  `.subEntryArea` nodes are rendered for every result, even in collapsed
  thumbnail view or far below the viewport.
- Eager startup work in `cmd/forge/asset/entry.js`: `window.onload` loops over
  `.entry`, `.subEntry`, `.statusDot`, `.thumbnail`, `.assigneeInput`,
  `.subEntryAdderInput`, `.dueLabel`, and `.entryInfoTop` to bind handlers and
  autocomplete closures, and fires `/api/get-entry` requests for linked assets
  and keyshots.
- Expensive UI toggles: clicking a `.statusCounter` filter or switching view
  modes updates and reflows tens of thousands of nodes at once.

## Workflow Constraints

Naive SQL pagination (`LIMIT` / `OFFSET`) breaks existing entry page workflows
that expect the full result set:

- `.statusSummary` counts all matched entries by type and status and filters
  them in the browser.
- `.entryTags` collects all tags across the matched entries.
- `Group By` groups the full result set by parent or property.
- Edit mode selection (`Ctrl+A`, `Ctrl+I`, `Shift+Click`) bulk-updates all
  matched or selected entries.
- `#downloadAsExcelButton` exports paths from visible or selected `.entry`
  elements in the DOM.

Any improvement should preserve these workflows or replace their DOM dependence
cleanly.

## Staged Improvement Options

### Stage 1: Backend Batching and Caching (No UI Change)

- Add an index on `entries(parent_id)`.
- Cache negative thumbnail lookups during `handleEntry` and use a lightweight
  thumbnail existence lookup instead of `GetEntry`.
- Fetch exposed sub-entries for all matched parents in one batched query rather
  than one transaction per parent.
- Load only `status`, `assignee`, `reviewer`, and `due` (or a light entry
  projection) for exposed sub-entries.
- Batch property loading with `entry_id IN (...)` and memoize users, entry
  paths, group memberships, and ancestor access modes per request or
  transaction.
- Optionally add `gzip` middleware in `cmd/forge/main.go` when remote or VPN
  users connect directly without a compressing reverse proxy.

### Stage 2: Lighter DOM and Lazy Sub-Entries (Same Page Model)

- Derive sub-entry paths in JS from the parent `.entry` path and `data-sub`
  instead of repeating full paths on every `.subEntry`.
- Create a single shared `.subEntryAdder` input on demand in edit mode instead
  of rendering one inside every `.entry`.
- Replace per-element `window.onload` bindings in `entry.js` with event
  delegation on `.entryArea`, and attach `assigneeInput` autocomplete on focus.
- Apply CSS `content-visibility: auto` (with `contain-intrinsic-size`) on
  `.entry` or `.entryListContainer` so off-screen entries skip initial layout.
- In thumbnail view or when results exceed a threshold, omit `.subEntry` DOM
  (or show `summary_sub_entries` bars) on initial load and fetch sub-entries on
  expand or when entering edit mode.

### Stage 3: Compact JSON Payload and Incremental Rendering

- Send the full result set as compact JSON (keep path, type, status, assignee,
  tags, group key, and optional sub-entry summary) instead of rendering every
  `.entry` in server HTML.
- Compute `.statusSummary`, `.entryTags`, grouping, `Ctrl+A` selection, and
  Excel export paths from the in-memory JS data model rather than querying
  `.entry` DOM nodes.
- Render `.entry` DOM nodes only for visible scroll ranges or expanded groups,
  keeping DOM size small even with thousands of matched shots.

## Open Questions

- Should large shot searches show compact sub-entry status bars by default, or
  keep individual part chips and load them lazily as rows enter the viewport?
- In edit mode, bulk updating a sub-entry property (such as `comp` status on
  selected shots) currently checks `.subEntry[data-sub="..."]` in the DOM. If
  sub-entries load lazily, should the bulk update API skip missing sub-entries
  on the server or should entering edit mode hydrate sub-entries first?
- What result count threshold makes Stage 2 enough in production before Stage 3
  virtual rendering is worth the extra client-side state?
