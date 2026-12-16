# Usage: look.py <port> <path> [-edit] [-js <expr>]... [-shot <selector> <png>]...
# Opens a page in Firefox, runs each -js expression in order and prints its
# result, then saves a screenshot of each -shot selector.
# An expression may be async; wait for UI work with
# `await new Promise(r => setTimeout(r, 500))`.
import json
import sys
from playwright.sync_api import sync_playwright

port, path, args = sys.argv[1], sys.argv[2], sys.argv[3:]
with sync_playwright() as p:
    b = p.firefox.launch()
    ctx = b.new_context(viewport={"width": 1600, "height": 1000})
    ctx.request.post(f"http://127.0.0.1:{port}/login")
    pg = ctx.new_page()
    pg.goto(f"http://127.0.0.1:{port}{path}", wait_until="load", timeout=600000)
    i = 0
    while i < len(args):
        a = args[i]
        if a == "-edit":
            pg.evaluate("document.querySelector('.entryArea').classList.add('editMode')")
            i += 1
        elif a == "-js":
            print(json.dumps(pg.evaluate(f"async () => {{ return {args[i + 1]}; }}"), ensure_ascii=False))
            i += 2
        elif a == "-shot":
            pg.locator(args[i + 1]).first.screenshot(path=args[i + 2])
            i += 3
        else:
            sys.exit(f"unknown argument {a}")
    b.close()
