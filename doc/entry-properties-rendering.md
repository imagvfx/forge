# Entry Property Rendering

Entry property infos on the entry page are rendered by both Go and JS. This
note records which side renders what, and why. It may change later.

## Rule

The first page and the result of an edit are rendered by Go. JS renders only
the properties of an entry that starts collapsed in thumbnail view, when it
first expands.

- Page load: Go renders the infos of the current entry at the top
  (properties, environs and access), and the properties of every result
  entry in normal view.
- Thumbnail view: result entries start collapsed, so Go leaves their
  properties empty. Instead it embeds the property data of all entries in the
  page as one compact JSON block. When an entry expands, JS renders its
  properties from that data.
- After an edit: the server renders the new values, and JS swaps them into
  every matching info on the page, whether it is shown or collapsed.
- Switching between normal and thumbnail view reloads the page.

## Exceptions

- Being hidden is not the rule. Hidden properties at the top, and entries
  collapsed in normal view, are rendered by Go up front and hidden by CSS.
- When an entry that was never expanded in thumbnail view is edited, JS first
  renders its properties from the page data with the old values. The value
  rendered by the server then replaces only the value part. So the frame of
  such an info (name and update marker) comes from JS, and its value from Go.

## Why

Thumbnail view hides the entry properties, yet they used to be rendered with
the page and held about two thirds of the shot search HTML.

1. Skipping them and loading them from the server on expand made the page
   much lighter, but on a slow network each expand waited for a round trip.
2. Prefetching them in one request after the page loaded helped once it was
   done. But over HTTP/1.1 it waited behind thumbnail images, so an expand
   right after load could still wait several seconds.
3. Embedding the data in the page removes the wait. The data is much smaller
   than the rendered markup, so the page stays far lighter than before.

Measurements are in `entry-page-performance.md`.

## Alternatives Considered

- Render everything in Go and hide it with CSS, as before. It has one
  renderer and is the simplest. For the shot search in thumbnail view the
  page is 240 KB after gzip, against 129 KB now.
- Render everything in JS from the page data, normal view included. It would
  leave mostly one renderer and halve the normal view HTML. But properties
  would show up 0.4 to 1.6 s after the first frame, and the layout would
  shift when they do.
- Render edit results in JS. It still needs an API that returns the values
  of many entries at once, and Go still renders the first page. So it removes
  little code, and an edit could look different from a reload.

## Keep in Sync

Go and JS render the same markup in two pairs. A change on one side needs the
same change on the other.

- `entry-properties.bml` and `entryPropertiesHTML`
- `infoValueElement` and `infoValueHTML`
