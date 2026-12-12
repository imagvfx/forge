# Forge Agent Rules

This repository is already used in production.

- When implementing a feature or making a fix, always propose the option with
  minimal changes first.
- Use `./forge.sh` to test, build, and start the server. It loads optional
  local environment variables from `forge.env` (such as `FORGE_HOST`,
  `FORGE_DOMAIN`, `FORGE_DEV_USER`, and `FORGE_ADDR`).
- Always restart the server with `./forge.sh` after changing code.
- Use `biome lint` to lint JS, CSS, and JSON files after editing them.
- Check `doc/` and read relevant design or performance notes before discussing,
  planning, or changing an area they cover.
- This repository merges branches into `main` locally instead of pushing them.
  Merge only when the user asks, not right after the work is done. Push only
  when asked.
- For performance work, measure each small step on a copy of the production
  DB as both a normal user and an admin, and check that the HTML output still
  matches `main`.
- Check `EXPLAIN QUERY PLAN` for hot SQLite queries before batching them. Bind
  whole GLOB patterns (such as `path + "/*"`); a pattern built in SQL cannot
  use the path index.
