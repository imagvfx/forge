# Entry Page and Search Performance

Large searches on the entry page are slow on both the server and the browser.
The slowdown is sharpest when searching shots, because each shot also loads and
renders its exposed sub-entries (`part`).

## Server Bottlenecks

A single search for 1,000 shots with 6 parts each touches around 7,000 entries.
Before the fixes below, it triggered tens of thousands of SQLite queries.

Fixed:

- Full table scans for typed sub-entries: `FindEntries` with `AncestorPath`
  built the GLOB pattern inside SQL (`path GLOB ? || '/*'`), so SQLite could
  not use the path index and scanned every entry. The part search ran this
  once per part (about 2,900 times). Binding the whole pattern
  (`path GLOB ?` with `path + "/*"`) turns it into an index range search.
- Per-entry access checks: `userAccessMode` walked up to `/` and queried
  access rules and group memberships again for every entry. Access modes are
  now cached by path for each lookup, so siblings reuse their parent's result.
  The cache follows the rule "a path's own rules, or else its parent's mode",
  so it stays correct if deny rules or per-entry rules are added later.
- Per-entry property queries: found entries now load their properties in
  batches of 500 IDs instead of one query per entry.
- Unused sub-entry properties: the entry page loads only the properties that
  sub-entries show (`status`, `temp_status`, `assignee`, `reviewer`, `due`)
  plus their sort property.
- Repeated thumbnail lookups: the thumbnail inheritance loop fetched the entry
  itself and each ancestor again for every entry without a thumbnail. It now
  fetches each path once per request.
- Ancestor thumbnail lookups: even once per path, the part search still
  called `GetEntry` about 900 times, about 0.24 s as an admin and 0.3 s as a
  normal user. Loading all properties of each ancestor took about 0.15 s of
  it, the access check about 0.07 to 0.11 s, and the logs subquery almost
  nothing. The loop now walks up from all entries together and reads only
  the thumbnail flags of the unchecked ancestors of each step, in batches of
  500 paths. The part search dropped from 0.99 s to 0.80 s as an admin, and
  from 1.19 s to 0.91 s as a normal user. The shot search stayed the same.
- Typed sub-entries: parts expose `part elem`, so the part search ran one
  `AncestorPath` query per part, 2,951 queries of about 0.05 ms each, for
  about 0.2 s. They are now read together (`EntryFinder.AncestorPaths`),
  with one `UNION ALL` subquery per path. `FindEntries` splits long path
  lists into chunks of 500 by itself, so callers pass all paths at once.
  GLOBs joined with `OR` scan every entry from three patterns up. One query
  under the common ancestor of the results was also tried. It read every
  part under the show with its properties and access checks, so a part
  search with 15 results went from 0.035 s to 0.14 s as an admin and from
  0.04 s to 0.24 s as a normal user. The part search dropped from 0.78 s to
  0.66 s as an admin, and from 0.89 s to 0.73 s as a normal user.
- Sub-entry loop per result: direct children of matched entries are read in
  batches of 500 parents (`EntryFinder.ParentPaths`) instead of one query per
  entry.
- Ancestors for `-get:`: each result ran its own `ChildPath` query, which
  matches the paths of all entries of the types with GLOB. The ancestor paths
  are now cut from the paths of the results and read together in chunks of 500
  (`EntryFinder.Paths`). The part search with `-get:shot` dropped from 2.48 s
  to 0.80 s as an admin, and from 3.09 s to 0.99 s as a normal user.

Remaining:

- The part search loads all 44,000 properties of its 2,951 results,
  about 0.25 s. Evaluating them takes about 0.06 s of it; the rest is
  reading the rows. Rendering the template takes about 0.29 s, spread over
  text/template's own work on every field and function call.
- Reference properties such as `user`, `entry_path`, and `entry_name` still
  run extra queries per property in `service/sqlite/eval.go`.

## Server Measurements

Benchmarks ran on a copy of the production DB in dev mode, timing
`/decibel?search_entry_type=<type>` for a normal user and an admin. The HTML
output matched the old code in every case.

At the time of measuring (December 2026), the database had about 10,600
entries and 181,000 stored properties. The `/decibel` show had 855 shots and
2,951 parts. See the `forge-bench` skill for how to run the benchmarks.

- Admin, shot search: 1.01 s before, 0.48 s after.
- Admin, part search: 3.35 s before, 1.09 s after.
- Normal user, shot search: 1.47 s before, 0.55 s after.
- Normal user, part search: 4.51 s before, 1.35 s after.

Lessons from the measurements:

- The single largest gain came from one query plan (the GLOB scan), not from
  cutting the number of queries. Check `EXPLAIN QUERY PLAN` before batching.
- In-process SQLite queries are cheap. Loading access rules for many paths in
  one query gave almost no gain over the per-path cache.
- go-sqlite3 runs `sqlite3_step` in a separate goroutine, so pprof cannot tell
  which query is slow. Timing the SQL helper functions directly found it.
- A larger rewrite (about +870 lines) reached similar speed to the final
  changes (about +210 lines plus a one-line GLOB fix). Measure each small step
  before adding more.

## Browser and HTML Bottlenecks

On a fast office LAN, sending several megabytes of raw HTML takes only tens of
milliseconds. On slower links the raw size matters, so `handleEntry` now sends
the page with `gzip` when the browser accepts it. The `/decibel` shot search
dropped from 9.8 MB to 265 KB with no change in server time (about 0.45 s).
With a simulated 50 Mbps link in Chromium, `DOMContentLoaded` fell from
2.4 s to 1.0 s. Compression does not reduce the browser work after
decompression.

Thumbnails are small (about 28 KB) and the server returns each in about 1 ms.
When a proxy talks HTTP/1.1 to the browser, the browser opens at most six
connections to it, so thumbnails load in rounds and each round waits for the
proxy round trip. Lazy loading lowers the count but not the queueing. HTTP/2
on the browser side removes this limit; Forge itself serves HTTP/2 when it
runs with TLS.

The real client cost is that several megabytes of HTML turn into around 100,000
DOM nodes.

For a while, thumbnail view did not render `.entryProperties`. They were
hidden there, yet held about two thirds of the shot search HTML. Switching to
the normal view reloaded the page. For the shot search in thumbnail view, when
an entry loaded them from `/api/render-entry-properties` on expand:

- HTML: 9.8 MB before, 3.6 MB after (gzip: 240 KB before, 71 KB after).
- Part search HTML: 17.6 MB before, 5.5 MB after.
- First frame in Chromium: 1.16 s before, 0.86 s after.
- `DOMContentLoaded` in Firefox: 0.75 to 1.05 s before, 0.60 to 0.70 s after.

On a slow connection each expand then waited for a round trip. A prefetch
of the skipped properties in one request at `DOMContentLoaded` was tried
first. API responses over 1 KB are gzipped, which cut the shot search
prefetch from 6.1 MB to 154 KB. Chunks of 100 entries sent after load were
slower: over HTTP/1.1 each chunk waited behind thumbnail images for a free
connection. Measured in Chromium:

- Local: prefetch ends at about 1.5 s, and expand takes 30 to 50 ms. Applying
  the result blocks the main thread for about 140 ms once.
- Throttled to 2 Mbps with 300 ms latency: prefetch ends at about 4.7 s
  (12 to 13 s with chunks, 58 s before gzip). Visible thumbnails finish at
  about 7.3 to 7.6 s, against about 7.2 s without prefetch. Expand drops from
  about 590 ms to under 50 ms.

An expand right after load still waited for the prefetch, about 5.5 s for
the shot search on the throttled network. So the page now embeds the
property data of all entries as one compact JSON block, and JS renders the
properties of an entry when it expands. Values follow the property filter
of the entry type without keys, and times are Unix seconds. Compared with
the prefetch in Chromium, expanding one entry right after load:

- HTML gzip: 61 KB to 129 KB for the shot search, 113 KB to 151 KB for the
  part search. Raw: 3.5 MB to 4.1 MB, and 4.9 MB to 5.6 MB.
- Local: expand takes 36 to 114 ms against 50 to 190 ms. The first frame is
  about the same.
- Throttled: expand takes under 100 ms, against about 5.5 s for the shot
  search and up to 620 ms for the part search. The first frame is about the
  same, but `DOMContentLoaded` of the shot search moves from 1.6 s to 3.2 s.

A slower first load is better than a delay while using the page, and two
renderers had to stay in sync, so Go renders all entry properties again, as
before the skip. Measured in December 2026 against
the embedded data, on a copy of the production DB in thumbnail view. The HTML
matched the version before the skip.

- HTML gzip: 139 KB to 234 KB for the shot search, 137 KB to 258 KB for the
  part search. Raw: 4.2 MB to 7.9 MB, and 5.8 MB to 12.6 MB.
- Server time: about 0.1 to 0.2 s more for both an admin and a normal user
  (admin shot search 0.37 s to 0.46 s, part search 0.90 s to 1.09 s).
- Local, in Chromium: the first contentful paint is about the same.
  `DOMContentLoaded` moves from 0.83 s to 0.98 s for the shot search, and
  from 1.28 s to 1.80 s for the part search. Expand takes 45 to 95 ms either
  way.
- Throttled: `DOMContentLoaded` moves from 1.3 s to 3.2 s for the shot
  search, and from 1.6 s to 3.7 s for the part search.

Why Go renders them is in `entry-properties-rendering.md`.

Whitespace from template indentation was also tried. Trimming it in bml cut
the shot search from 9.8 MB to 5.8 MB, but only 240 KB to 193 KB after gzip,
and the first frame only by about 0.13 s. It is on hold.

Most of the part search markup came from `.entryInfo`: 32k infos made 70%
of the elements, and 86% of them had an empty value. The UI stays the same,
but each info now leaves out the empty `.infoValue`, the entry path and
category it shares with its `.entry`, and the whitespace between its tags.
Whitespace text nodes went from 215k to 87k. Measured in December 2026
against main, in thumbnail view:

- HTML gzip: 301 KB to 169 KB for the part search, 245 KB to 174 KB for the
  shot search. Raw: 12.6 MB to 8.8 MB, and 7.9 MB to 6.3 MB.
- Server time: about the same.
- Local: `DOMContentLoaded` of the part search moves from about 1.8 s to
  1.5 to 1.6 s for an admin, and from 2.0 s to 1.8 s for a normal user. The
  shot search gains 0.05 to 0.1 s. The empty value alone gave about 0.1 s.
- Throttled: `DOMContentLoaded` moves from 3.6 s to 2.0 s for the part
  search, and from 3.2 s to 2.0 s for the shot search.

Every parent `.entry` also rendered a hidden `.subEntryAdder` input with its
own keydown handler, though only one is used at a time. Now one input is
made on demand and moved to the clicked entry. Measured in December 2026
against main, in thumbnail view:

- Elements: 130k to 122k for the part search, 88k to 86k for the shot search.
- HTML gzip: 149 KB to 142 KB for the part search, about the same for the
  shot search. Raw: 8.8 MB to 8.4 MB, and 6.3 MB to 6.1 MB.
- Local: the first contentful paint and `DOMContentLoaded` stay within the
  noise, about 1.1 to 1.2 s for the part search and 0.8 to 0.9 s for the shot
  search.

- Repeated sub-entry markup: every `.subEntry` repeats full entry paths in
  `data-entry-path` and `data-copy-key`, and every parent `.entry` renders
  `.subEntryAdderLoader` even outside edit mode.
- Hidden content rendered upfront: all `.subEntryArea` nodes are rendered for
  every result, even far below the viewport, and `.entryProperties` too,
  even in thumbnail view.
- Eager startup work in `cmd/forge/asset/entry.js`: `window.onload` loops over
  `.entry`, `.subEntry`, `.statusDot`, `.thumbnail`, `.assigneeInput`,
  `.dueLabel`, and `.entryInfoTop` to bind handlers and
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

Mostly done; see Server Bottlenecks above. Remaining options:

- Memoize reference property lookups (users, entry paths) per request.

### Stage 2: Lighter DOM and Lazy Sub-Entries (Same Page Model)

- Derive sub-entry paths in JS from the parent `.entry` path and `data-sub`
  instead of repeating full paths on every `.subEntry`.
- Replace per-element `window.onload` bindings in `entry.js` with event
  delegation on `.entryArea`, and attach `assigneeInput` autocomplete on focus.
- CSS `content-visibility: auto` on `.entry` was tried and dropped. In
  Chromium it saved only about 0.08 s to the first frame. In Firefox it felt
  slower, likely because lazy thumbnails inside skipped entries start loading
  only once the entry is on screen.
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
