---
name: forge-bench
description: >-
  How to benchmark and profile Forge pages against main with a copy of the
  production database. Use when measuring page speed, comparing branches, or
  finding slow server code.
---

# Forge Benchmarks

Compare builds side by side on copies of the same database, and check that
each change keeps the page output the same.

## Scripts

Reuse the scripts in `scripts/` instead of writing new ones. Run the Python
ones with the Playwright setup below. When a new check is likely to come up
again, add it here as a script with a usage line.

- `serve.sh <dir> <user> <port> [db]`: start a dev server from a version
  folder and print its pid.
- `times.sh <port> <tag> <outdir> <path>...`: time pages with curl and save
  each response for comparison.
- `timing.py <port> <path> [firefox|chromium] [runs]`: first contentful
  paint, DOMContentLoaded, load, and element count in a browser.
- `look.py <port> <path> [-edit] [-js <expr>]... [-shot <selector> <png>]...`:
  open a page in Firefox, print what each expression returns, and save
  screenshots. Use it to check layout, such as which element is on top with
  `document.elementFromPoint`.

## Setup

- Work in the session scratch folder, never in `cmd/forge`.
- Build one binary per version, such as `bin/forge-main` and
  `bin/forge-<branch>`. Use `git worktree add --detach` to build other
  branches without switching the checkout.
- Copy the database once per version with `sqlite3 cmd/forge/forge.db
  ".backup <name>.db"`, so writes from one server do not affect another.
- Link `asset`, `tmpl`, and `config` from `cmd/forge` next to the binaries.
  The server loads them from its working directory.

## Running

- Start each server with `-addr 127.0.0.1:<port> -insecure -dev
  -dev-user <email> -db <name>.db`. `-dev` signs in as that user on a
  `POST /login`.
- Post to `/login` once with a cookie jar, then time requests with
  `curl -w '%{time_total}'`. Run each request three times and compare
  averages.
- Measure as both a normal user and an admin. Admins skip most access checks,
  so their numbers show the cost of everything else.
- Useful pages are entry type searches under a show, such as
  `/<show>?search_entry_type=shot&search=` and `...=part`, plus plain browsing.
- Stop every server by its PID when done.

## Checking Output

- Save one response per version and compare them after removing `?v=...`
  cache-busting strings. Any difference means the change altered behavior.

## Browser Timing

- Playwright for Python with headless Chromium and Firefox is installed in
  `~/.local/share/forge-bench`. Run scripts with
  `PLAYWRIGHT_BROWSERS_PATH=~/.local/share/forge-bench/browsers
  ~/.local/share/forge-bench/venv/bin/python <script>`.
- Do not install another copy. If it is missing, recreate it there with
  `uv venv` and `playwright install chromium-headless-shell firefox`.
- Firefox is the main browser of the user, so check browser changes in
  Firefox as well as Chromium.
- Post to `/login` first in each new context, then load the page and read
  the first contentful paint and `domContentLoadedEventEnd` from the
  performance API.
  Average three runs, each in a fresh context.
- When templates or JS differ between versions, give each version its own
  copy of `asset` and `tmpl` (such as `git archive main cmd/forge/asset
  cmd/forge/tmpl`) instead of links to the checkout.

## Profiling

- Add a temporary file in `cmd/forge` that serves `net/http/pprof` on a
  separate local port, build a profiling binary, then delete the file.
- go-sqlite3 runs `sqlite3_step` in another goroutine, so profiles show SQL
  time without its caller. To find a slow query, wrap SQL helper functions with
  temporary timers and log the totals per request.
- Check suspect queries with `EXPLAIN QUERY PLAN` in `sqlite3`. `SCAN entries`
  on a hot query is a red flag.
- Database copies take several GB. Remove them when the work is done.
