#!/usr/bin/env python3
"""Local stand-in for the price site and wiki, filled with REAL prices captured 2026-12-28. Usage: fake_sites.py PORT
 /items?page=N  (tradetopia-shaped)   /w/... (wiki-shaped, from fixtures)"""
import sys, html, re, pathlib, json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlparse, parse_qs, unquote
H = pathlib.Path(__file__).parent
rows = []
W = {"": "7 days", "m": "30 days", "a": "all history"}
def add(name, tok):
    if not tok: return
    m = re.match(r"([\d.e+-]+)([ma]?)$", tok); u = float(m[1]); w = W[m[2]]; acc = 40 if w == "7 days" else 6
    if u < 1: p, sec = f"{1/u:.3g}/WL", ""
    elif u < 100: p, sec = f"{u:g} WL", ""
    else: p, sec = f"{u/100:g} DL", f'<small class="price-secondary"><span>{u:,.0f} WL / item</span></small>'
    slug = re.sub(r"[^a-z0-9]+", "-", name.lower().replace("'", "")).strip("-")
    rows.append((name, f'<a class="quote-row" href="/items/{slug}"><span class="q-item"><span class="q-name">{html.escape(name)}</span></span><span class="q-shouts">1,234</span><span class="q-price" title="{acc} price entries · {acc} posting accounts · {w}"><span class="price-display"><span class="price-primary"><span class="price-amount">{p}</span></span>{sec}</span><small class="market-account-evidence">x</small></span><span class="q-trend"><time datetime="2026-12-27T23:00:00Z">1h ago</time></span></a>'))
for part in (H/"real_prices_2026-12-28.txt").read_text().strip().split("|"):
    n, b, s = part.split("~"); add(n, b); add(n + " Seed", s)
rows.sort(); PAGES = max(1, -(-len(rows)//100))
class S(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def send(self, code, body):
        b = body.encode(); self.send_response(code); self.send_header("Content-Type", "text/html; charset=utf-8"); self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_GET(self):
        u = urlparse(self.path); q = parse_qs(u.query)
        if u.path == "/items":
            p = int(q.get("page", ["1"])[0]); chunk = "".join(r for _, r in rows[(p-1)*100:p*100])
            return self.send(200, f'<html><body><nav><span>Page {p} of {PAGES}</span></nav><div class="item-stack">{chunk}</div></body></html>')
        if u.path.startswith("/w/"):
            t = unquote(u.path[3:]).replace("_", " ")
            if t.startswith("Guide:Splice/Recipe T"): return self.send(200, (H/"wiki_recipe_guide.html").read_text())
            for blk in (H/"wiki_boxes.html").read_text().split("<!-- =====")[1:]:
                if f'data-article="{t}"' in blk: return self.send(200, "<html><body>" + blk.split("-->", 1)[1] + "</body></html>")
        self.send(404, "not found")
ThreadingHTTPServer(("127.0.0.1", int(sys.argv[1])), S).serve_forever()
