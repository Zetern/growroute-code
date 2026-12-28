"""Dev-only stand-in for the Go server. python3 mock_server.py [port]
Scenario switch: GET /mock/set?phase=ready|loading|error&bump=1&live=ok|slow|fail&theme=dark&msg=..."""
import base64, json, math, os, struct, sys, time, zlib
from datetime import datetime, timedelta, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, quote, urlparse

UI = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'ui')
TOKEN = 'mock-token'
CSP = "default-src 'self'; img-src 'self' data: https://cdn.growtopiawiki.com"
iso = lambda **k: (datetime.now(timezone.utc) - timedelta(**k)).strftime('%Y-%m-%dT%H:%M:%SZ')
ST = dict(phase='ready', refreshing=False, done=70, total=70, prices_at=iso(minutes=4), msg='', live='ok', opened=[], factor=1.0)
SET = dict(blocks_per_seed=4, min_saving_pct=15, min_saving_wl=1, theme='dark')

# name: (rarity, unit WL, seed unit WL, window, accounts, clothing, obtain)
I = {
 'Dirt': (1, None, 1/200, '7 days', 20, 0, 'In a newly-created world.'),
 'Rock': (1, None, 1/200, '7 days', 14, 0, 'In a newly-created world.'),
 'Cave Background': (1, None, 1/200, '7 days', 12, 0, 'In a newly-created world.'),
 'Lava': (1, 1/40, 1/50, '7 days', 9, 0, 'In a newly-created world.'),
 'Wooden Platform': (4, 1/60, 1/80, '7 days', 11, 0, None),
 'Bricks': (5, 1/50, 1/90, '7 days', 18, 0, None),
 'Glass Pane': (9, 1/30, 1/40, '7 days', 22, 0, None),
 'Toxic Waste Barrel': (32, 1/6, 1/9, '30 days', 7, 0, None),
 'Acid': (22, 1/3, 1/2, '7 days', 46, 0, None),
 'Chemical Science Station Laboratory': (71, 14, 9, '7 days', 31, 0, None),
 'Justice Lens': (None, 130, None, '7 days', 109, 1, None),
 'Alaskan King Crab Crown': (None, 38000, None, '7 days', 32, 1, None),
 "The Extraordinarily Long Winded Grandmaster's Ceremonial Wallpaper": (99, 12050, 11800, 'all history', 3, 0, None),
 'Phantom Lattice': (54, 6, None, '30 days', 3, 0, None),
 'Unpriced Relic': (None, None, None, '', 0, 1, None),
}
R = {'Bricks': ('Dirt', 'Lava'), 'Wooden Platform': ('Dirt', 'Rock'), 'Glass Pane': ('Rock', 'Lava'),
 'Toxic Waste Barrel': ('Bricks', 'Wooden Platform'), 'Acid': ('Toxic Waste Barrel', 'Glass Pane'),
 'Chemical Science Station Laboratory': ('Acid', 'Glass Pane'), 'Phantom Lattice': ('Unpriced Relic', 'Bricks'),
 "The Extraordinarily Long Winded Grandmaster's Ceremonial Wallpaper": ('Chemical Science Station Laboratory', 'Acid')}

def png(px):
    raw = b''.join(b'\0' + b''.join(bytes(p) for p in row) for row in px)
    c = lambda t, d: struct.pack('>I', len(d)) + t + d + struct.pack('>I', zlib.crc32(t + d))
    return 'data:image/png;base64,' + base64.b64encode(b'\x89PNG\r\n\x1a\n' + c(b'IHDR', struct.pack('>IIBBBBB', 32, 32, 8, 6, 0, 0, 0)) + c(b'IDAT', zlib.compress(raw)) + c(b'IEND', b'')).decode()
def icon(name):
    base, seed = split(name)
    if base == 'Unpriced Relic': return ''
    if base == 'Justice Lens': return 'https://cdn.growtopiawiki.com/sprites/999999.png'  # tests the fallback
    n = zlib.crc32(base.encode()); r, g, b = 90 + n % 150, 90 + (n >> 8) % 150, 90 + (n >> 16) % 150
    px = []
    for y in range(32):
        row = []
        for x in range(32):
            v = ((n >> ((x // 8 + y // 8 * 3) % 24)) & 1) * 28 - 14 - (24 if y > 27 or x > 27 else 0)
            a = 255 if not seed or (x - 16) ** 2 * 1.6 + (y - 17) ** 2 < 130 else 0
            row.append((max(0, min(255, r + v)), max(0, min(255, g + v)), max(0, min(255, b + v)), a))
        px.append(row)
    return png(px)
ICONS = {}
def ic(n): return ICONS.setdefault(n, icon(n))
def split(n): return (n[:-5], True) if n.endswith(' Seed') else (n, False)
def text(u):
    if u is None: return ''
    f = lambda v: ('%.1f' % v).rstrip('0').rstrip('.')
    return f(1/u) + '/WL' if u < 1 else f(u) + ' WL' if u < 100 else f(u/100) + ' DL' if u < 10000 else f(u/10000) + ' BGL'
def unit(n):
    b, s = split(n)
    if b not in I or ST['phase'] == 'loading': return None
    u = I[b][2 if s else 1]
    return u and u * ST['factor']
def confd(b): w, a = I[b][3], I[b][4]; return 'high' if w == '7 days' and a >= 8 else 'medium' if w == '7 days' or (w == '30 days' and a >= 5) else 'low'
def grow(r): return r and r**3 + 30*r
url = lambda n: 'https://www.tradetopia.net/items/' + quote(n.lower().replace("'", '').replace(' ', '-'))
def node(n, q, m, kids=()):
    u = unit(n); return dict(name=n, kind='seed' if split(n)[1] else 'item', icon=ic(n), qty=q, method=m, unit_wl=u, total_wl=math.ceil(u*q) if u and m == 'buy' else None, children=list(kids))
def buy(n, q): return node(n, q, 'free' if I[split(n)[0]][6] and not split(n)[1] else 'buy' if unit(n) else 'missing')
def deep(n, q, top=False):
    b, s = split(n)
    if b not in R: return buy(n, q)
    t = math.ceil(q * SET['blocks_per_seed'] / 2.5) if s else math.ceil(q / 2.5)
    k = [deep(x + ' Seed', t) for x in R[b]]
    if not top and unit(n) and unit(n) * q < 2: return buy(n, q)
    return node(n, q, 'splice', k)
def leaves(t): return [t] if not t['children'] else [l for c in t['children'] for l in leaves(c)]
def splices(t): return bool(t['children']) + sum(splices(c) for c in t['children'])
def route(id, title, tree, q, b, buy_total):
    sh = {}
    for l in leaves(tree): sh[l['name']] = sh.get(l['name'], 0) + l['qty']
    lines, miss = [], []
    for n, k in sh.items():
        u, base = unit(n), split(n)[0]
        if not u: miss.append(n)
        lines.append(dict(name=n, icon=ic(n), qty=k, unit_wl=u, price_text=text(u), total_wl=math.ceil(k*u) if u else None, confidence=confd(base) if u else 'low', url=url(n) if u else '', note='' if u else 'nobody is selling this'))
    tot = None if miss else sum(l['total_wl'] for l in lines)
    ex = None if miss else sum(l['qty']*l['unit_wl'] for l in lines)
    steps = [dict(action='buy', text=f"Buy {l['qty']:,} {l['name']}", icon=l['icon'], seconds=None) for l in lines]
    def walk(t):
        for c in t['children']: walk(c)
        if t['children']:
            a, c = t['children'][0], t['children'][-1]; g = grow(I[split(t['name'])[0]][0])
            steps.append(dict(action='splice', text=f"Plant {a['name']}{' and ' + c['name'] + ' on the same tile' if a is not c else ''}, {a['qty']:,} times", icon=t['icon'], seconds=g))
            steps.append(dict(action='break' if split(t['name'])[1] else 'harvest', text=f"Harvest the trees{' and break the blocks' if split(t['name'])[1] else ''} for about {t['qty']:,} {t['name']}", icon=t['icon'], seconds=None))
    walk(tree)
    order = ['low', 'medium', 'high']
    sv = buy_total - tot if buy_total is not None and tot is not None else None
    warn = ['This takes several rounds of growing. Seeds you break out of blocks vary a lot at small amounts.'] if id == 'splice_deep' else []
    return dict(id=id, title=title, total_wl=tot, total_exact_wl=ex, unit_wl=ex/q if ex else None, saving_wl=sv, saving_pct=100*sv/buy_total if sv is not None and buy_total else None, splices=splices(tree) if id.startswith('splice') else 0, trees=sum(1 for _ in steps), grow_seconds=sum(s['seconds'] or 0 for s in steps) or None,
        confidence=min((l['confidence'] for l in lines), key=order.index), shopping=lines, steps=steps, tree=tree, missing=miss, warnings=warn)
def item(name, q):
    b, s = split(name)
    if b not in I or (s and I[b][5]): return None
    r, u = I[b][0], unit(name)
    rs, bt = [], math.ceil(u*q) if u else None
    if u: rs.append(route('buy', 'Buy it', buy(name, q), q, b, bt))
    if b in R:
        t = math.ceil(q * SET['blocks_per_seed'] / 2.5) if s else math.ceil(q / 2.5)
        rs.append(route('splice_simple', 'Splice once', node(name, q, 'splice', [buy(x + ' Seed', t) for x in R[b]]), q, b, bt))
        d = route('splice_deep', 'Deep splice', deep(name, q, True), q, b, bt)
        if d['splices'] > 1: rs.append(d)
    if u and s and unit(b): rs.append(route('break', 'Break blocks', node(name, q, 'break', [buy(b, math.ceil(q*SET['blocks_per_seed']))]), q, b, bt))
    if unit(b + ' Seed') and not s: rs.append(route('plant', 'Plant its seed', node(name, q, 'plant', [buy(b + ' Seed', math.ceil(q/2.5))]), q, b, bt))
    rs.sort(key=lambda x: (bool(x['missing']), x['total_wl'] or 0))
    rec = 0 if rs and not rs[0]['missing'] else -1
    v = dict(headline='No price found yet', reason='Nobody has posted a price for this lately and no complete recipe is known.')
    if rec == 0:
        w = rs[0]
        if w['id'] != 'buy' and w['saving_pct'] is not None and (w['saving_pct'] < SET['min_saving_pct'] or w['saving_wl'] < SET['min_saving_wl']):
            rec = next(i for i, x in enumerate(rs) if x['id'] == 'buy'); w = rs[rec]
        v = dict(headline='Just buy it', reason='Making it yourself would not save enough to be worth the wait.') if w['id'] == 'buy' else dict(headline=w['title'] + ' instead of buying', reason=f"Buying costs {bt:,} WL. This way saves {w['saving_wl'] or 0:,} WL if you can wait for the trees." if bt else 'Nobody is selling it, but you can make it.')
    if not s and b == 'Justice Lens': v['reason'] = 'It cannot be spliced, so buying is the only known way.'
    used = [dict(name=k, partner=(p[1] if p[0] == b else p[0]), icon=ic(k)) for k, p in R.items() if b in p]
    if b == 'Dirt': used += [dict(name=f'Dirt Thing {i}', partner='Rock', icon='') for i in range(30)]
    return dict(name=name, base=b, kind='seed' if s else 'item', id=2, icon=ic(name), rarity=r, grow_seconds=grow(r), qty=q,
        market=dict(unit_wl=u, price_text=text(u), stack_wl=math.ceil(200*u), window=I[b][3], accounts=I[b][4], entries=I[b][4], listings=2453, last_offer=iso(hours=3), confidence=confd(b), url=url(name)) if u else None,
        recommended=rec, verdict=v, routes=rs, recipe=dict(a=R[b][0], b=R[b][1], a_is_seed=True, b_is_seed=True, note='', source='older data' if b == 'Phantom Lattice' else 'wiki') if b in R else None,
        used_in=used, obtain=I[b][6], wiki_url='https://growtopiawiki.com/w/' + quote(b.replace(' ', '_')))
def search(q, lim):
    names = [n for b in I for n in ([b, b + ' Seed'] if I[b][2] else [b])]
    k = q.lower()
    hit = sorted((n for n in names if k in n.lower()), key=lambda n: (n.lower() != k, not n.lower().startswith(k), 0 if k else -(unit(n) or 0)))
    return [dict(name=n, base=split(n)[0], kind='seed' if split(n)[1] else 'item', icon=ic(n), unit_wl=unit(n), price_text=text(unit(n)), has_recipe=split(n)[0] in R) for n in hit[:lim]]

class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def send(self, code, body, ct='application/json'):
        b = body if isinstance(body, bytes) else json.dumps(body).encode()
        self.send_response(code); self.send_header('Content-Type', ct); self.send_header('Content-Length', str(len(b))); self.send_header('Content-Security-Policy', CSP); self.end_headers(); self.wfile.write(b)
    def do_GET(self):
        u = urlparse(self.path); a = {k: v[0] for k, v in parse_qs(u.query).items()}; p = u.path
        if p == '/mock/set':
            for k in ('phase', 'live', 'msg'): ST[k] = a.get(k, ST[k])
            if 'theme' in a: SET['theme'] = a['theme']
            ST['refreshing'] = ST['phase'] == 'loading' or a.get('refreshing') == '1'
            ST['done'] = 12 if ST['refreshing'] else 70
            ST['prices_at'] = None if ST['phase'] == 'loading' else iso(hours=5) if ST['phase'] == 'error' else ST['prices_at'] or iso(minutes=4)
            if 'bump' in a: ST['prices_at'] = iso(seconds=1); ST['factor'] = float(a['bump'])
            return self.send(200, ST)
        if p.startswith('/api/'):
            if self.headers.get('X-Token') != TOKEN: return self.send(403, dict(error='bad token'))
            q = max(1, int(a.get('qty', 1)))
            if p == '/api/status': return self.send(200, dict(phase=ST['phase'], message=ST['msg'], refreshing=ST['refreshing'], pages_done=ST['done'], pages_total=ST['total'], priced_items=0 if ST['phase'] == 'loading' else 6910, prices_at=ST['prices_at'], recipes_count=902, recipes_at=iso(hours=9), version='1.0.0'))
            if p == '/api/search': return self.send(200, search(a.get('q', ''), int(a.get('limit', 40))))
            if p == '/api/settings': return self.send(200, SET)
            if p in ('/api/item', '/api/live'):
                it = item(a.get('name', ''), q)
                if not it: return self.send(404, dict(error='unknown item'))
                if p == '/api/item': return self.send(200, it)
                if ST['live'] == 'slow': time.sleep(2)
                if ST['live'] == 'fail': return self.send(502, dict(error='the wiki did not answer in time'))
                ex = [] if it['base'] in ('Bricks', 'Lava') else [
                    dict(type='Growtopia Store', text='Sold in the store as part of a pack.', condition='No longer available', gems=15000, combine=None, yields=None),
                    dict(type='Combination', text='', condition='During Mutant Kitchen', gems=None, combine=[dict(name='Acid', qty=20), dict(name='Glass Pane', qty=5), dict(name='Justice Lens', qty=1)], yields=2, total_wl=138),
                    dict(type='Event', text='<b>Rare drop</b> from the summer clash prize list.', condition=None, gems=None, combine=None, yields=None)]
                return self.send(200, dict(item=it, extra=ex))
            return self.send(404, dict(error='no such call'))
        f = {'/': 'index.html'}.get(p, p.lstrip('/'))
        if f not in ('index.html', 'style.css', 'app.js'): return self.send(404, b'', 'text/plain')
        b = open(os.path.join(UI, f), 'rb').read()
        if f == 'index.html': b = b.replace(b'__TOKEN__', TOKEN.encode())
        self.send(200, b, {'html': 'text/html', 'css': 'text/css', 'js': 'text/javascript'}[f.split('.')[-1]] + '; charset=utf-8')
    def do_POST(self):
        d = json.loads(self.rfile.read(int(self.headers.get('Content-Length') or 0)) or b'{}')
        if self.headers.get('X-Token') != TOKEN: return self.send(403, dict(error='bad token'))
        if self.path == '/api/settings': SET.update(d); return self.send(200, SET)
        if self.path == '/api/open': ST['opened'].append(d['url']); return self.send(200, dict(ok=True))
        if self.path == '/api/refresh': return self.send(200, dict(started=False, reason='Prices were refreshed less than 2 minutes ago.'))
        self.send(404, dict(error='no such call'))

if __name__ == '__main__':
    ThreadingHTTPServer(('127.0.0.1', int(sys.argv[1]) if len(sys.argv) > 1 else 8099), H).serve_forever()
