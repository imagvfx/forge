# Entry Property Rendering

Entry property infos on the entry page are rendered only by Go. This note
records why, after a try with a second renderer in JS.

## Rule

- Page load: Go renders every info on the page, including the properties of
  result entries in thumbnail view. Collapsed entries and hidden properties
  are hidden by CSS.
- After an edit: the server renders the new values, and JS swaps them into
  every matching info on the page.
- JS does not render infos itself, so an edit looks the same as a reload.

## Why

A slower first load is better than any delay while using the page. Users
open a search once and then expand, switch views and edit for a long time,
so work is done up front instead of when they act.

Thumbnail view hides the entry properties, yet they hold about two thirds of
the shot search HTML. To skip them, the page tried three ways in turn:
loading them from the server on expand, prefetching them after load, and
embedding their data in the page for JS to render on expand. The first two
made an expand wait for the network.

The last one cut the shot search from 234 KB to 139 KB after gzip and made
`DOMContentLoaded` faster, but it needed a JS copy of the Go renderer. The two
had to stay in sync, an edit on a never expanded entry mixed both, and
switching to the normal view reloaded the page. The first paint stayed about
the same, so Go renders everything again.

Measurements are in `entry-page-performance.md`.

## Alternatives Considered

- Render properties of thumbnail view inside `<template>`, and clone them on
  expand. Go stays the only renderer, but the HTML stays as large. Not
  measured yet.
