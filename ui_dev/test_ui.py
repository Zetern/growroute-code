"""python3 test_ui.py [out_dir] : starts the mock server, checks behaviour, saves screenshots."""
import json, os, subprocess, sys, time, urllib.request
from playwright.sync_api import sync_playwright
OUT = sys.argv[1] if len(sys.argv) > 1 else '/tmp/shots'
os.makedirs(OUT, exist_ok=True)
B = 'http://127.0.0.1:8099'
srv = subprocess.Popen([sys.executable, os.path.join(os.path.dirname(os.path.abspath(__file__)), 'mock_server.py'), '8099'])
def mock(q): return json.load(urllib.request.build_opener(urllib.request.ProxyHandler({})).open(B + '/mock/set?' + q))
LONG = "Extraordinarily"
OVERFLOW = """() => { const bad=[]; const d=document.getElementById('detail'); if(d.scrollWidth>d.clientWidth+1) bad.push('detail scrolls sideways');
 if(document.documentElement.scrollWidth>innerWidth) bad.push('page scrolls sideways');
 for(const e of document.querySelectorAll('.route,.ticket,.head,.shop li,.controls,.status,.row')){ if(e.checkVisibility()&&e.scrollWidth>e.clientWidth+1) bad.push('overflow '+e.className+' '+e.textContent.slice(0,40)); }
 return bad; }"""
fails, logs = [], []
def ok(c, m):
    if not c: fails.append(m)
try:
    time.sleep(.7)
    with sync_playwright() as p:
        try: br = p.chromium.launch()
        except Exception: br = p.chromium.launch(executable_path='/opt/pw-browsers/chromium')
        def page(w, hh):
            pg = br.new_page(viewport=dict(width=w, height=hh)); pg.set_default_timeout(5000)
            pg.route('https://cdn.growtopiawiki.com/**', lambda r: r.fulfill(status=200, body=''))
            pg.on('console', lambda m: logs.append(m.text) if m.type in ('error', 'warning') else None)
            pg.on('pageerror', lambda e: logs.append('PAGEERROR ' + str(e)))
            pg.goto(B); pg.wait_for_selector('.row'); return pg
        def find(pg, t):
            pg.keyboard.press('Control+k'); pg.keyboard.type(t); pg.keyboard.press('Enter'); pg.wait_for_selector('.ticket'); pg.wait_for_timeout(450)
        for theme in ('dark', 'light'):
            mock('phase=ready&live=ok&theme=' + theme)
            for w, hh in ((980, 700), (720, 520), (1500, 900)):
                pg = page(w, hh); tag = f'{theme}_{w}'
                def shot(n): 
                    pg.wait_for_timeout(260); pg.screenshot(path=f'{OUT}/{tag}_{n}.png'); b = pg.evaluate(OVERFLOW); ok(not b, f'{tag} {n}: {b}')
                ok(pg.evaluate("document.activeElement.id") == 'q', 'search focused')
                shot('0home')
                find(pg, 'chemical'); pg.click('text="200"'); pg.wait_for_timeout(300); shot('1deep')
                pg.click('.treebox > summary'); pg.locator('.treebox').scroll_into_view_if_needed(); pg.evaluate("document.querySelector('.treebox').scrollIntoView()"); shot('2tree')
                find(pg, LONG); shot('3long')
                find(pg, 'alaskan'); shot('4crab')
                find(pg, 'phantom'); pg.click('[data-k=routesplice_simple]'); shot('5missing')
                find(pg, 'relic'); shot('6noprice')
                pg.click('#settings-btn'); shot('7settings'); pg.keyboard.press('Escape')
                pg.click('#how-btn'); shot('8how'); pg.close()
        # behaviour
        mock('phase=ready&live=ok&theme=dark'); pg = page(980, 700)
        find(pg, 'chemical'); pg.fill('[data-k=qty]', '37'); pg.wait_for_timeout(500)
        ok('for 37' in pg.inner_text('.ticket'), 'qty applied')
        pg.click('[data-k=routesplice_deep]'); pg.evaluate("document.getElementById('detail').scrollTop=150"); pg.focus('[data-k=shop0]')
        before = pg.inner_text('.route-total >> nth=0')
        mock('bump=1.5'); pg.evaluate("document.dispatchEvent(new Event('visibilitychange'))"); pg.wait_for_timeout(700)
        ok(pg.inner_text('.route-total >> nth=0') != before, 'prices re-rendered')
        ok(pg.evaluate("document.getElementById('detail').scrollTop") == 150, 'scroll kept')
        ok(pg.input_value('[data-k=qty]') == '37', 'qty kept')
        ok(pg.get_attribute('#route-splice_deep', 'aria-selected') == 'true', 'route kept')
        ok(pg.evaluate("document.activeElement.dataset.k") == 'shop0', 'focus kept')
        name = pg.inner_text('.shop-name >> nth=0').split('× ')[1]; pg.click('.shop-go >> nth=0'); pg.wait_for_timeout(300)
        ok(pg.inner_text('h1 >> nth=1') == name, 'shopping line opens item'); pg.keyboard.press('Alt+ArrowLeft'); pg.wait_for_timeout(300)
        ok(pg.input_value('[data-k=qty]') == '37', 'back restores qty')
        pg.click('[data-k=formSeed]'); pg.wait_for_timeout(300); ok(pg.inner_text('h1 >> nth=1').endswith(' Seed'), 'seed switch'); pg.screenshot(path=f'{OUT}/x_seed.png')
        pg.click('text="Tradetopia"'); pg.wait_for_timeout(100); ok(len(mock('')['opened']) == 1, 'open link')
        pg.fill('[data-k=qty]', '99999'); pg.keyboard.press('Enter'); pg.wait_for_timeout(300); ok(pg.input_value('[data-k=qty]') == '10000', 'qty clamp')
        pg.click('[data-k=routebuy]'); pg.keyboard.press('ArrowDown'); ok(pg.evaluate("document.activeElement.getAttribute('aria-selected')") == 'true', 'route arrows')
        pg.keyboard.press('/'); ok(pg.evaluate("document.activeElement.id") == 'q', 'slash focuses'); pg.keyboard.type('zzzz'); pg.wait_for_timeout(300); pg.screenshot(path=f'{OUT}/x_nomatch.png')
        pg.keyboard.press('Escape'); pg.wait_for_timeout(300); ok(pg.locator('.row').count() > 5, 'esc clears')
        find(pg, 'dirt'); ok('Free' not in '' and pg.locator('.chip').count() >= 14, 'chips'); pg.click('[data-k=uall]'); ok(pg.locator('#p-used .chip').count() > 25, 'all chips')
        ok(pg.locator('#p-ways b b').count() == 0 and '<b>' in pg.inner_text('#p-ways'), 'api text not parsed as html')
        pg.evaluate("document.querySelector('#p-ways').scrollIntoView()"); pg.screenshot(path=f'{OUT}/x_ways.png')
        pg.click('#settings-btn'); pg.click('text="Light"'); pg.fill('#s-bps', '5'); pg.wait_for_timeout(600); ok(pg.inner_text('#s-note') == 'Saved', 'settings saved'); pg.keyboard.press('Escape')
        pg.click('#refresh'); pg.wait_for_timeout(200); ok('2 minutes' in pg.inner_text('#status-text'), 'refresh reason')
        mock('live=slow&theme=dark'); find(pg, 'acid'); ok('Checking' in pg.inner_text('#p-ways'), 'live lazy'); find(pg, 'lava'); pg.wait_for_timeout(2300); ok('Lava' in pg.inner_text('h1 >> nth=1'), 'stale live ignored')
        logs_ok = len(logs)
        mock('live=fail'); find(pg, 'rock'); ok('could not be reached' in pg.inner_text('#p-ways'), 'live error')
        del logs[logs_ok:]  # a deliberate 502 is logged by the browser itself
        pg.close()
        for w, hh in ((980, 700), (720, 520)):
            mock('phase=loading&live=ok&theme=dark'); pg = page(w, hh); pg.wait_for_timeout(500); pg.screenshot(path=f'{OUT}/x_loading_{w}.png')
            find(pg, 'chemical'); ok('still loading' in pg.inner_text('.ticket'), 'loading verdict'); pg.screenshot(path=f'{OUT}/x_loading_item_{w}.png')
            mock('phase=ready&bump=1'); pg.wait_for_timeout(1700); ok('No price' not in pg.inner_text('.ticket'), 'fills in after loading')
            pg.close(); mock('phase=error&msg=' + 'Tradetopia%20asked%20for%20fewer%20requests%20(429).'); pg = page(w, hh); find(pg, 'acid'); pg.screenshot(path=f'{OUT}/x_error_{w}.png'); pg.close()
            mock('phase=ready&msg='); 
        pg = page(980, 700); n = len(logs); srv.kill(); pg.evaluate("document.dispatchEvent(new Event('visibilitychange'))"); pg.wait_for_timeout(500); ok('stopped answering' in pg.inner_text('#banner'), 'down banner'); del logs[n:]
        br.close()
finally:
    srv.kill()
real = [l for l in logs if '404' not in l and 'ERR' not in l]
print('FAILS', fails); print('CONSOLE', len(logs), 'total;', 'unexpected:', real[:10]); print('404s', len([l for l in logs if '404' in l]))
sys.exit(bool(fails or real))
