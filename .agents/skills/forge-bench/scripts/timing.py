# Usage: timing.py <port> <path> [firefox|chromium] [runs]
# Prints first contentful paint, DOMContentLoaded, load (ms) and the element
# count, averaged over fresh browser contexts.
import sys
from playwright.sync_api import sync_playwright

port, path = sys.argv[1], sys.argv[2]
kind = sys.argv[3] if len(sys.argv) > 3 else "firefox"
runs = int(sys.argv[4]) if len(sys.argv) > 4 else 3
NAV = """() => {
  const nav = performance.getEntriesByType('navigation')[0];
  const fcp = performance.getEntriesByName('first-contentful-paint')[0];
  return [fcp ? fcp.startTime : -1, nav.domContentLoadedEventEnd,
    nav.loadEventStart, document.getElementsByTagName('*').length];
}"""
rows = []
with sync_playwright() as p:
    b = getattr(p, kind).launch()
    for _ in range(runs):
        ctx = b.new_context(viewport={"width": 1600, "height": 1000})
        pg = ctx.new_page()
        ctx.request.post(f"http://127.0.0.1:{port}/login")
        pg.goto(f"http://127.0.0.1:{port}{path}", wait_until="load", timeout=600000)
        rows.append(pg.evaluate(NAV))
        ctx.close()
    b.close()
avg = [round(sum(r[i] for r in rows) / len(rows)) for i in range(4)]
print(f"{kind} fcp {avg[0]} dcl {avg[1]} load {avg[2]} elems {avg[3]} "
      f"runs {[[round(x) for x in r[:3]] for r in rows]}")
