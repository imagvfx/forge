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
  -dev-user <email> -db <name>.db`. `-dev` signs in as that user without
  login.
- Visit `/` once with a cookie jar, then time requests with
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

## Profiling

- Add a temporary file in `cmd/forge` that serves `net/http/pprof` on a
  separate local port, build a profiling binary, then delete the file.
- go-sqlite3 runs `sqlite3_step` in another goroutine, so profiles show SQL
  time without its caller. To find a slow query, wrap SQL helper functions with
  temporary timers and log the totals per request.
- Check suspect queries with `EXPLAIN QUERY PLAN` in `sqlite3`. `SCAN entries`
  on a hot query is a red flag.
- Database copies take several GB. Remove them when the work is done.
