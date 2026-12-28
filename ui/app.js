'use strict';
(() => {
  const $ = (id) => document.getElementById(id);
  const token = document.querySelector('meta[name=token]').content;
  const MAX_QTY = 10000;
  const LIMIT = 40;
  const CHIPS = 14;

  const S = {
    list: [], active: -1, item: null, want: null, routeId: null, back: [],
    treeOpen: false, treeToggled: new Map(), allUsed: false, hasOther: new Map(),
    live: new Map(), status: null, down: false, settings: null,
  };
  let searchSeq = 0, itemSeq = 0;

  /* ---------- small helpers ---------- */
  async function api(path, body) {
    const opt = { headers: { 'X-Token': token }, cache: 'no-store' };
    if (body !== undefined) {
      opt.method = 'POST';
      opt.headers['Content-Type'] = 'application/json';
      opt.body = JSON.stringify(body);
    }
    const res = await fetch('/api/' + path, opt);
    let data = null;
    try { data = await res.json(); } catch { /* empty body */ }
    if (!res.ok) {
      const err = new Error((data && data.error) || 'Request failed (' + res.status + ')');
      err.status = res.status;
      throw err;
    }
    return data;
  }

  // Every string from the API ends up in a text node or an attribute, never in markup.
  function h(tag, props, ...kids) {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(props || {})) {
      if (v === null || v === undefined || v === false) continue;
      if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
      else if (k === 'class') el.className = v;
      else if (k === 'value') el.value = v;
      else el.setAttribute(k, v === true ? '' : v);
    }
    for (const kid of kids.flat()) if (kid !== null && kid !== undefined && kid !== false && kid !== '') el.append(kid);
    return el;
  }
  const PATHS = {
    out: 'M9 3h4v4M13 3 7.5 8.5M11 9.5V13H3V5h3.5',
    back: 'M9.5 3.5 5 8l4.5 4.5',
    minus: 'M4 8h8', plus: 'M4 8h8M8 4v8',
  };
  function svg(name) {
    const ns = 'http://www.w3.org/2000/svg';
    const s = document.createElementNS(ns, 'svg');
    s.setAttribute('viewBox', '0 0 16 16'); s.setAttribute('class', 'ic'); s.setAttribute('aria-hidden', 'true');
    const p = document.createElementNS(ns, 'path');
    p.setAttribute('d', PATHS[name]);
    s.append(p);
    return s;
  }
  function tile(url, name, size) {
    const label = String(name || '?');
    let n = 0;
    for (const c of label.replace(/ Seed$/, '')) n = (n * 31 + c.codePointAt(0)) >>> 0;
    const letter = (label.match(/[\p{L}\p{N}]/u) || ['?'])[0].toUpperCase();
    const box = h('span', { class: 'tile t' + (n % 6) + (size ? ' s' + size : ''), 'aria-hidden': 'true' }, h('span', null, letter));
    if (url) {
      const img = h('img', { alt: '', loading: 'lazy', decoding: 'async', draggable: 'false',
        onload: () => box.classList.add('ok'), onerror: () => img.remove() });
      img.src = url;
      box.append(img);
    }
    return box;
  }

  const num = (n) => Number(n).toLocaleString('en-US');
  const arr = (v) => (Array.isArray(v) ? v : []);
  const isNum = (v) => typeof v === 'number' && Number.isFinite(v);
  const plural = (n, one, many) => num(n) + ' ' + (n === 1 ? one : many || one + 's');

  // [[3,'BGL'],[80,'DL']] ; anything of 10 BGL or more is rounded up to whole DL
  function wlParts(v) {
    if (v <= 0) return [['Free', '']];
    if (v < 100) return [[num(Math.ceil(v * 10 - 1e-6) / 10), 'WL']];
    let n = Math.ceil(v - 1e-6);
    if (n >= 100000) n = Math.ceil(n / 100) * 100;
    const bgl = Math.floor(n / 10000), dl = Math.floor((n % 10000) / 100), wl = n % 100;
    return [[bgl, 'BGL'], [dl, 'DL'], [wl, 'WL']].filter((p) => p[0] > 0).map((p) => [num(p[0]), p[1]]);
  }
  const wl = (v) => (isNum(v) ? wlParts(v).map((p) => p.join(' ').trim()).join(' ') : 'No price');
  const each = (v) => {
    if (!isNum(v) || v <= 0) return v === 0 ? 'free' : '';
    return v < 1 ? num(Math.round(10 / v) / 10) + ' per WL' : wl(v) + ' each';
  };
  function dur(s) {
    if (!isNum(s) || s <= 0) return '';
    s = Math.round(s);
    if (s < 60) return s + 's';
    const m = Math.round(s / 60), d = Math.floor(m / 1440), hr = Math.floor((m % 1440) / 60), mn = m % 60;
    if (d >= 5) return plural(Math.round(m / 1440), 'day');
    if (d) return plural(d, 'day') + (hr ? ' ' + hr + ' h' : '');
    if (hr) return hr + ' h' + (mn ? ' ' + mn + ' min' : '');
    return mn + ' min';
  }
  function ago(iso) {
    const t = Date.parse(iso);
    if (!t) return '';
    const m = Math.max(0, Math.floor((Date.now() - t) / 60000));
    if (m < 1) return 'just now';
    if (m < 60) return m + ' min ago';
    const hr = Math.floor(m / 60);
    if (hr < 48) return plural(hr, 'hour') + ' ago';
    return plural(Math.floor(hr / 24), 'day') + ' ago';
  }
  const CONF = { low: 'Rough price, check in game' };
  const conf = (c) => (CONF[c] ? h('span', { class: 'conf' }, h('span', { class: 'dot ' + c, 'aria-hidden': 'true' }), CONF[c]) : null);
  // "4/WL" reads as "4 for 1 WL".
  const nice = (t) => String(t || '').replace(/^([\d.,]+)\/WL$/, '$1 for 1 WL');
  const say = (t) => { $('say').textContent = t; };

  let toastTimer;
  function toast(text) {
    const t = $('toast');
    t.textContent = text; t.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { t.hidden = true; }, 4500);
  }
  async function openLink(url) {
    try { await api('open', { url }); } catch (e) { toast('Could not open the page: ' + e.message); }
  }

  /* ---------- search ---------- */
  const q = $('q');
  let searchTimer;
  async function runSearch(keepActive) {
    const seq = ++searchSeq, text = q.value.trim();
    let list;
    try { list = arr(await api('search?q=' + encodeURIComponent(text) + '&limit=' + LIMIT)); } catch (e) {
      if (seq === searchSeq && !S.down) emptyList('Search did not work: ' + e.message);
      return;
    }
    if (seq !== searchSeq) return;
    const prev = keepActive && S.list[S.active] && S.list[S.active].name;
    S.list = list; S.searched = text;
    S.active = prev ? list.findIndex((r) => r.name === prev) : (text && list.length ? 0 : -1);
    $('list-title').textContent = text ? (list.length >= LIMIT ? 'Best ' + LIMIT + ' matches' : plural(list.length, 'match', 'matches')) : 'Popular items';
    renderList(keepActive);
    if (!list.length) emptyList(text ? 'Nothing matches "' + text + '". Check the spelling or try one word of the name.' : 'Items appear here once prices have loaded.');
  }
  function emptyList(text) {
    S.list = []; S.active = -1;
    $('results').replaceChildren();
    $('list-empty').textContent = text;
    $('list-empty').hidden = false;
    q.removeAttribute('aria-activedescendant');
  }
  function renderList(keepScroll) {
    const ul = $('results'), top = ul.scrollTop;
    $('list-empty').hidden = true;
    ul.replaceChildren(...S.list.map((r, i) => {
      return h('li', { class: 'row', role: 'option', id: 'opt' + i, 'aria-selected': 'false', onclick: () => { S.active = i; pick(); } },
        tile(r.icon, r.name),
        h('span', { class: 'row-name' }, r.name),
        h('span', { class: 'row-end' },
          isNum(r.unit_wl) || r.price_text ? h('span', { class: 'row-price' }, nice(r.price_text) || wl(r.unit_wl))
            : h('span', { class: 'row-price none' }, r.has_recipe ? 'Make it' : 'No price')));
    }));
    ul.scrollTop = keepScroll ? top : 0;
    markList(!keepScroll);
  }
  function markList(scroll) {
    [...$('results').children].forEach((el, i) => {
      const on = i === S.active;
      el.classList.toggle('active', on);
      el.setAttribute('aria-selected', String(!!S.want && S.list[i].name === S.want.name));
      if (on) {
        q.setAttribute('aria-activedescendant', el.id);
        if (scroll) el.scrollIntoView({ block: 'nearest' });
      }
    });
    if (S.active < 0) q.removeAttribute('aria-activedescendant');
  }
  function pick() {
    const r = S.list[S.active];
    if (!r) return;
    openItem(r.name, 1);
    q.select();
  }
  function queryChanged() {
    $('q-clear').hidden = !q.value; $('q-hint').hidden = !!q.value;
    clearTimeout(searchTimer);
    searchTimer = setTimeout(runSearch, 80);
  }
  q.addEventListener('input', queryChanged);
  q.addEventListener('keydown', async (e) => {
    const n = S.list.length;
    const move = { ArrowDown: S.active + 1, ArrowUp: S.active - 1, PageDown: Math.min(n - 1, S.active + 8), PageUp: Math.max(0, S.active - 8) }[e.key];
    if (move !== undefined && n) {
      e.preventDefault();
      S.active = (move + n) % n;
      markList(true);
    } else if (e.key === 'Enter' && !e.isComposing) {
      e.preventDefault();
      clearTimeout(searchTimer);
      // A fast typist can hit Enter before the debounce ran: search first, then pick.
      if (S.searched !== q.value.trim()) await runSearch();
      pick();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      if (q.value) { q.value = ''; queryChanged(); }
    }
  });
  $('q-clear').addEventListener('click', () => { q.value = ''; queryChanged(); q.focus(); });
  document.addEventListener('keydown', (e) => {
    const typing = /^(INPUT|TEXTAREA)$/.test(document.activeElement && document.activeElement.tagName);
    if ((e.key.toLowerCase() === 'k' && (e.ctrlKey || e.metaKey)) || (e.key === '/' && !typing)) {
      e.preventDefault();
      document.querySelectorAll('.pop:popover-open').forEach((p) => p.hidePopover());
      q.focus(); q.select();
    } else if (e.key === 'ArrowLeft' && e.altKey && S.back.length) {
      e.preventDefault(); goBack();
    }
  });

  /* ---------- opening an item ---------- */
  function clampQty(n) { return Math.min(MAX_QTY, Math.max(1, Math.round(n) || 1)); }
  function openItem(name, qty, noHistory) {
    if (S.want && !noHistory && S.want.name !== name) {
      S.back.push({ name: S.want.name, qty: S.want.qty });
      if (S.back.length > 50) S.back.shift();
    }
    if (!S.want || S.want.name !== name) {
      S.routeId = null; S.treeToggled = new Map(); S.allUsed = false;
      S.freshOpen = true;
    }
    S.want = { name, qty: clampQty(qty) };
    markList();
    return loadItem();
  }
  function goBack() {
    const b = S.back.pop();
    if (b) openItem(b.name, b.qty, true);
  }
  const itemUrl = (path, w) => path + '?name=' + encodeURIComponent(w.name) + '&qty=' + w.qty;

  async function loadItem() {
    const seq = ++itemSeq, want = S.want, fresh = S.freshOpen;
    $('item').setAttribute('aria-busy', 'true');
    let item;
    try { item = await api(itemUrl('item', want)); } catch (e) {
      if (seq !== itemSeq) return;
      $('item').removeAttribute('aria-busy');
      if (e.status === 404 || !S.item || fresh) {
        S.item = null; S.freshOpen = false;
        showMessage(want.name, e.status === 404 ? 'There is no data for this item yet. Pick another one, or refresh the prices.' : 'This item did not load: ' + e.message);
      } else toast('This item did not update: ' + e.message);
      return;
    }
    if (seq !== itemSeq) return;
    S.item = item; S.freshOpen = false;
    render(fresh);
    if (fresh) {
      const r = recommended(item);
      say(item.name + '. ' + ((item.verdict && item.verdict.headline) || '') + (r ? ', ' + wl(r.total_wl) : ''));
    }
    findOther(item);
    loadLive(item.name);
  }
  function showMessage(title, text) {
    $('welcome').hidden = true;
    const el = $('item');
    el.hidden = false;
    el.replaceChildren(...[backButton(), h('h1', { class: 'msg-title' }, title), h('p', { class: 'note' }, text)].filter(Boolean));
  }

  const otherName = (it) => (it.kind === 'seed' ? it.base : it.base + ' Seed');
  async function findOther(it) {
    const name = otherName(it);
    if (S.hasOther.has(name)) return;
    let ok;
    try { await api(itemUrl('item', { name, qty: 1 })); ok = true; } catch (e) {
      if (e.status !== 404) return;
      ok = false;
    }
    S.hasOther.set(name, ok);
    S.hasOther.set(it.name, true);
    if (ok && S.item && S.item.base === it.base) keepFocus(renderControls);
  }

  // The wiki lookup can be slow, so it only ever adds to what is already on screen.
  async function loadLive(name, retry) {
    const had = S.live.get(name);
    if (had && !(retry && had.state === 'error')) return;
    S.live.set(name, { state: 'loading' });
    keepFocus(renderWays);
    const seq = itemSeq, want = S.want;
    let out;
    try {
      const res = await api(itemUrl('live', want));
      out = { state: 'done', extra: arr(res && res.extra), item: res && res.item };
    } catch (e) { out = { state: 'error', error: e.message }; }
    const fresh = out.item;
    delete out.item;
    S.live.set(name, out);
    if (!S.item || S.want.name !== name) return;
    if (fresh && fresh.name === name) {
      if (seq !== itemSeq) { loadItem(); return; } // quantity or prices moved on while we waited
      if (JSON.stringify(fresh) !== JSON.stringify(S.item)) { S.item = fresh; render(); return; }
    }
    keepFocus(renderWays);
  }

  /* ---------- rendering the item ---------- */
  const recommended = (it) => (it.recommended >= 0 ? arr(it.routes)[it.recommended] : null) || null;
  function currentRoute() {
    const rs = arr(S.item.routes);
    return rs.find((r) => r.id === S.routeId) || recommended(S.item) || rs[0] || null;
  }

  // Rebuild parts of the page while keeping keyboard focus and half-typed quantities.
  function keepFocus(fn) {
    const a = document.activeElement, box = $('item');
    const key = a && box.contains(a) && a.dataset.k;
    const typed = key === 'qty' ? { v: a.value, s: a.selectionStart, e: a.selectionEnd } : null;
    fn();
    if (!key) return;
    const el = [...box.querySelectorAll('[data-k]')].find((n) => n.dataset.k === key);
    if (!el || el === document.activeElement) return;
    if (typed) el.value = typed.v;
    el.focus({ preventScroll: true });
    if (typed) el.setSelectionRange(typed.s, typed.e);
  }
  const SECTIONS = ['head', 'controls', 'verdict', 'worlds', 'routes', 'plan', 'worlds2'];
  function render(toTop) {
    const box = $('item'), scroller = $('detail'), top = scroller.scrollTop;
    keepFocus(() => {
      $('welcome').hidden = true;
      box.hidden = false;
      box.removeAttribute('aria-busy');
      if (!$('p-head')) box.replaceChildren(...SECTIONS.map((s) => h('div', { id: 'p-' + s })),
        h('details', { class: 'fold', id: 'more' }, h('summary', { 'data-k': 'moreinfo' }, 'More about this item'),
          ['facts', 'recipe', 'used', 'ways'].map((s) => h('div', { id: 'p-' + s }))));
      renderHead(); renderControls(); renderVerdict(); renderWorlds(); renderRoutes(); renderPlan(); renderRecipe(); renderUsed(); renderWays();
    });
    scroller.scrollTop = toTop ? 0 : top;
  }
  const put = (id, ...kids) => { const el = $('p-' + id); if (el) el.replaceChildren(...kids.flat().filter(Boolean)); };
  function backButton() {
    const b = S.back[S.back.length - 1];
    return b ? h('button', { class: 'flat back', type: 'button', 'data-k': 'back', title: 'Alt+Left', onclick: goBack }, svg('back'), h('span', null, 'Back to ' + b.name)) : null;
  }
  const outButton = (label, url, aria) => h('button', { class: 'flat', type: 'button', 'data-k': 'out' + label, 'aria-label': aria, onclick: () => openLink(url) }, label, svg('out'));

  function renderHead() {
    const it = S.item, facts = [];
    if (isNum(it.rarity)) facts.push('Rarity ' + num(it.rarity));
    if (dur(it.grow_seconds)) facts.push('its tree grows in ' + dur(it.grow_seconds));
    put('head', backButton(), h('header', { class: 'head' },
      tile(it.icon, it.name, 64),
      h('div', null,
        h('h1', null, it.name),
        it.obtain && h('p', { class: 'obtain' }, 'Found: ' + it.obtain))));
    put('facts', facts.length > 0 && h('p', { class: 'facts' }, facts.map((f) => h('span', null, f))),
      h('div', { class: 'links' },
        it.market && it.market.url && outButton('Price page', it.market.url, 'Open the price page on Tradetopia'),
        it.wiki_url && outButton('Wiki page', it.wiki_url, 'Open on the wiki')));
  }

  let qtyTimer;
  function setQty(n, wait) {
    clearTimeout(qtyTimer);
    const name = S.want.name, v = clampQty(n);
    qtyTimer = setTimeout(() => {
      if (S.want.name !== name || S.want.qty === v) return;
      S.want = { name, qty: v };
      loadItem();
    }, wait || 0);
  }
  function renderControls() {
    const it = S.item, other = otherName(it), seed = it.kind === 'seed', qty = S.want.qty;
    const input = h('input', { type: 'text', inputmode: 'numeric', 'aria-label': 'How many', maxlength: 6, 'data-k': 'qty', value: String(qty) });
    const read = () => (/^\s*\d[\d,]*\s*$/.test(input.value) ? Number(input.value.replace(/,/g, '')) : NaN);
    input.addEventListener('input', () => {
      const n = read(), ok = n >= 1 && n <= MAX_QTY;
      input.setAttribute('aria-invalid', String(!ok));
      clearTimeout(qtyTimer);
      if (ok) setQty(n, 220);
    });
    const settle = () => {
      const n = read();
      const v = Number.isNaN(n) ? S.want.qty : clampQty(n);
      if (n > MAX_QTY) toast('The most you can enter is ' + num(MAX_QTY) + '.');
      input.value = String(v); input.removeAttribute('aria-invalid');
      setQty(v);
    };
    const bump = (d) => { input.value = String(clampQty((read() || S.want.qty) + d)); presets(); setQty(read(), 160); };
    input.addEventListener('blur', () => { if (input.isConnected) settle(); });
    input.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') settle();
      else if (e.key === 'ArrowUp') { e.preventDefault(); bump(1); } else if (e.key === 'ArrowDown') { e.preventDefault(); bump(-1); }
    });
    const quick = [1, 10, 200].map((n) => h('button', { type: 'button', 'data-k': 'q' + n, 'data-n': n, onclick: () => { input.value = String(n); presets(); setQty(n); } }, String(n)));
    const presets = () => quick.forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.n === input.value)));
    presets();
    const form = (label, name, on) => h('button', { type: 'button', 'data-k': 'form' + label, 'aria-pressed': String(on), onclick: () => { if (!on) openItem(name, S.want.qty, true); } }, label);
    put('controls', h('div', { class: 'controls' },
      h('div', { class: 'group', role: 'group', 'aria-label': 'Quantity' }, h('span', { class: 'lab' }, 'How many?'),
        h('div', { class: 'stepper' },
          h('button', { type: 'button', 'aria-label': 'One fewer', 'data-k': 'less', onclick: () => bump(-1) }, svg('minus')), input,
          h('button', { type: 'button', 'aria-label': 'One more', 'data-k': 'more', onclick: () => bump(1) }, svg('plus'))),
        h('div', { class: 'seg' }, quick)),
      S.hasOther.get(other) && h('div', { class: 'group' }, h('span', { class: 'lab' }, 'I want the'),
        h('div', { class: 'seg', role: 'group', 'aria-label': 'Item or seed' }, form('Item', it.base, !seed), form('Seed', it.base + ' Seed', seed)))));
  }

  function bigPrice(v) {
    return h('div', { class: 'big' }, wlParts(v).flatMap(([n, u]) => [n, u && h('small', null, u)]));
  }
  const WAY = { buy: 'Buy it', plant: 'Buy its seeds and grow it', break: 'Buy blocks and break them for seeds',
    splice_simple: 'Make it: splice two seeds', splice_deep: 'Make it from cheaper seeds', splice_lowest: 'Make it for the least WL (most work)' };
  const wayName = (r) => (r.tree && r.tree.method === 'free' ? 'Get it for free' : WAY[r.id] || r.title);
  const complete = (r) => isNum(r.total_wl) && !arr(r.missing).length;
  const effort = (r) => [r.trees > 0 && plural(r.trees, 'tree'), dur(r.grow_seconds) && 'about ' + dur(r.grow_seconds) + ' of growing'].filter(Boolean).join(', ');

  // The answer in plain words: what to do, what it costs, why.
  function renderVerdict() {
    const it = S.item, r = recommended(it), ok = r && isNum(r.total_wl);
    const waiting = !ok && S.status && S.status.phase === 'loading' && !S.status.prices_at;
    if (!ok) {
      const v = waiting ? { headline: 'Prices are still loading', reason: 'The answer appears here by itself in a moment.' } : it.verdict || {};
      put('verdict', h('section', { class: 'ticket none', 'aria-label': 'Answer' },
        h('div', null, h('h2', null, v.headline || 'No price found'), v.reason && h('p', { class: 'why' }, v.reason))));
      return;
    }
    const why = [], others = arr(it.routes).filter((x) => x !== r && complete(x)), buy = arr(it.routes).find((x) => x.id === 'buy');
    if (r.id === 'buy') {
      if (it.market && it.market.price_text) why.push('Sellers usually ask ' + nice(it.market.price_text) + '.');
      const least = Math.min(...others.map((x) => x.total_wl));
      why.push(!others.length ? 'No other way has a known price.' : least < r.total_wl ? 'Making it could save ' + wl(r.total_wl - least) + ', but takes more work.' : 'No other way is cheaper.');
    } else if (r.total_wl > 0) {
      why.push(buy && r.saving_wl > 0 ? 'Saves ' + wl(r.saving_wl) + '. Buying it costs ' + wl(buy.total_wl) + '.' : 'Nobody seems to be selling it right now.');
      if (effort(r)) why.push('Takes ' + effort(r) + '.');
    }
    if (r.confidence === 'low') why.push('This is a rough price, so check it in game.');
    put('verdict', h('section', { class: 'ticket' + (wlParts(r.total_wl).length > 1 ? ' long' : ''), 'aria-label': 'Answer' },
      h('div', null, h('p', { class: 'kicker' }, 'Best way to get ' + num(it.qty)), h('h2', null, wayName(r)), h('p', { class: 'why' }, why.join(' '))),
      h('div', { class: 'cost' }, h('p', { class: 'kicker' }, 'You pay about'), bigPrice(r.total_wl))));
  }

  // Folded away: most of the time the answer above is enough.
  function renderRoutes() {
    const it = S.item, rs = arr(it.routes), cur = currentRoute(), best = recommended(it);
    if (rs.length < 2) { put('routes'); return; }
    const choose = (r) => { S.routeId = r.id; keepFocus(() => { renderRoutes(); renderPlan(); renderWorlds(); }); };
    const box = h('details', { class: 'fold', open: S.cmpOpen }, h('summary', { 'data-k': 'cmp' }, 'Compare all ' + rs.length + ' ways'),
      h('p', { class: 'note' }, 'Pick one to see how to do it.'),
      h('div', { class: 'routes', role: 'group', 'aria-label': 'Ways to get it' }, rs.map((r) => {
        const full = complete(r), d = full && r.id !== 'buy' && isNum(r.saving_wl) ? r.saving_wl : 0;
        return h('button', { type: 'button', 'data-k': 'route' + r.id, class: 'route', 'aria-pressed': String(r === cur), onclick: () => choose(r) },
          h('span', { class: 'route-title' }, wayName(r), r === best && h('span', { class: 'besttag' }, 'Best')),
          h('span', { class: 'route-total' + (full ? '' : ' none') }, full ? wl(r.total_wl) : 'Price missing'),
          h('span', { class: 'route-meta' }, r.id === 'buy' ? 'No waiting' : effort(r) || 'No waiting'),
          h('span', { class: 'route-save' + (d > 0 ? ' good' : '') }, d > 0 ? 'Saves ' + wl(d) : d < 0 ? wl(-d) + ' more than buying' : ''));
      })));
    box.addEventListener('toggle', () => { S.cmpOpen = box.open; });
    put('routes', box);
  }

  // One step per tree you plant; its harvest and seeds are part of the same step.
  function groupSteps(steps) {
    const out = [];
    let open = null;
    for (const s of steps) {
      if (s.action === 'buy') continue;
      const text = String(s.text).replace(/ \([^()]*on average\)/, '')
        .replace(/(about [\d,]+)\.\d+/g, '$1');
      if (open && (s.action === 'harvest' || s.action === 'break')) open.more.push(text);
      else {
        const step = { icon: s.icon, text, seconds: s.seconds, more: [] };
        out.push(step);
        open = s.action === 'splice' || s.action === 'plant' ? step : null;
      }
    }
    return out;
  }
  function renderPlan() {
    const it = S.item, r = currentRoute();
    if (!r) { put('plan'); return; }
    const missing = arr(r.missing), shop = arr(r.shopping), full = complete(r), m = it.market;
    const warns = arr(r.warnings).filter((w) => !/^(No price found|Harvests and seed drops)/.test(w));
    if (missing.length) warns.unshift('No price or recipe found for ' + missing.join(', ') + ', so the real total is higher.');
    const warnList = warns.length > 0 && h('ul', { class: 'warns' }, warns.map((w) => h('li', null, w)));
    if (r.id === 'buy') {
      put('plan', h('div', { class: 'plan' }, warnList, m && h('p', { class: 'note' },
        'Price from ' + plural(m.accounts || 0, 'seller') + (ago(m.last_offer) ? ', last seen ' + ago(m.last_offer) : '') + '.' +
        (isNum(m.stack_wl) && it.qty !== 200 ? ' 200 of them cost about ' + wl(m.stack_wl) + '.' : ''))));
      return;
    }
    const shopping = shop.length > 0 && h('section', null, h('h3', null, '1. Buy these'),
      h('ul', { class: 'shop' }, shop.map((l, i) => h('li', null,
        h('button', { class: 'shop-go', type: 'button', 'data-k': 'shop' + i, title: 'Open ' + l.name + ' to find worlds selling it', onclick: () => openItem(l.name, l.qty) },
          tile(l.icon, l.name, 24),
          h('span', null, h('span', { class: 'shop-name' }, num(l.qty) + ' × ' + l.name),
            h('span', { class: 'shop-sub' }, l.total_wl !== 0 && l.price_text && h('span', null, nice(l.price_text)), conf(l.confidence))),
          h('span', { class: 'shop-total' + (isNum(l.total_wl) ? '' : ' none') }, l.total_wl === 0 ? 'Free' : wl(l.total_wl)))))),
      shop.length > 1 && full && h('p', { class: 'sum' }, h('span', null, 'Total'), h('span', null, wl(r.total_wl))),
      h('p', { class: 'note' }, 'Click an item to find worlds selling it.'));
    const steps = groupSteps(arr(r.steps));
    const names = [...shop.map((l) => l.name), it.name].sort((a, b) => b.length - a.length);
    const subject = (t) => names.find((n) => t.includes(n)) || it.name;
    const doing = steps.length > 0 && h('section', null, h('h3', null, shopping ? '2. Then do this' : 'Do this'),
      h('ol', { class: 'steps' }, steps.map((s) => h('li', null, tile(s.icon, subject(s.text), 24),
        h('span', { class: 'txt' }, h('b', null, s.text), dur(s.seconds) && h('span', { class: 'sub' }, 'Wait ' + dur(s.seconds) + ' for it to grow'),
          s.more.map((t) => h('span', { class: 'sub' }, t)))))),
      h('p', { class: 'note' }, 'Harvests vary, so you may need a few more or fewer.'));
    let tree = null;
    if (r.splices > 1 && r.tree && arr(r.tree.children).length) {
      const holder = h('div', { class: 'treescroll' });
      const fill = () => { if (!holder.firstChild) holder.append(h('ul', { class: 'tree' }, treeNode(r.tree, 0, r.id))); };
      tree = h('details', { class: 'fold', open: S.treeOpen }, h('summary', { 'data-k': 'tree' }, 'Show the full recipe tree'), holder);
      if (S.treeOpen) fill();
      tree.addEventListener('toggle', () => { S.treeOpen = tree.open; if (tree.open) fill(); });
    }
    put('plan', h('div', { class: 'plan' }, h('h2', { class: 'plan-title' }, r === recommended(it) ? 'How to do it' : 'How to do it: ' + wayName(r)), warnList,
      h('div', { class: 'plan-cols' + (shopping && doing ? ' two' : '') }, shopping, doing), tree));
  }

  const METHOD = { buy: 'Buy', splice: 'Splice', plant: 'Plant', break: 'Break blocks', free: 'Free', missing: 'No price' };
  function treeNode(n, depth, path) {
    const kids = arr(n.children);
    const line = () => h('span', { class: 'node' }, tile(n.icon, n.name, 20), h('span', null, num(Math.ceil(n.qty - 1e-6)) + ' × ' + n.name),
      h('span', { class: 'tag ' + (METHOD[n.method] ? n.method : '') }, METHOD[n.method] || n.method),
      isNum(n.total_wl) && n.method !== 'free' && h('span', { class: 'amt' }, wl(n.total_wl)));
    if (!kids.length) return h('li', null, line());
    const open = S.treeToggled.has(path) ? S.treeToggled.get(path) : depth < 3;
    const d = h('details', { open }, h('summary', { 'data-k': 't' + path }, line()));
    const fill = () => { if (d.children.length < 2) d.append(h('ul', null, kids.map((k, i) => treeNode(k, depth + 1, path + '.' + i)))); };
    if (open) fill();
    d.addEventListener('toggle', () => { S.treeToggled.set(path, d.open); if (d.open) fill(); });
    return h('li', null, d);
  }

  const chip = (name, icon, extra, key) => h('button', { class: 'chip', type: 'button', 'data-k': key, onclick: () => openItem(name, 1) },
    tile(icon, name, 24), h('span', null, h('b', null, name), extra && h('small', null, ' ' + extra)));

  function renderRecipe() {
    const c = S.item.recipe;
    if (!c) { put('recipe'); return; }
    const nm = (n, seed) => (seed && !/ Seed$/.test(n) ? n + ' Seed' : n);
    const icons = new Map();
    arr(S.item.routes).forEach((r) => arr(r.shopping).forEach((l) => icons.set(l.name, l.icon)));
    const a = nm(c.a, c.a_is_seed), b = nm(c.b, c.b_is_seed);
    const src = c.source === 'older data' ? 'This recipe comes from an older list. Check it on the wiki before you splice.' : '';
    put('recipe', h('section', { class: 'block' }, h('h3', null, 'Recipe'),
      h('div', { class: 'chips' }, chip(a, icons.get(a), '', 'ra'), h('span', { 'aria-label': 'and' }, '+'), chip(b, icons.get(b), '', 'rb')),
      (c.note || src) && h('p', { class: 'note' }, [c.note, src].filter(Boolean).join(' '))));
  }
  function renderUsed() {
    const u = arr(S.item.used_in);
    if (!u.length) { put('used'); return; }
    const shown = S.allUsed ? u : u.slice(0, CHIPS);
    put('used', h('section', { class: 'block' }, h('h3', null, 'Used to make'),
      h('div', { class: 'chips' }, shown.map((x, i) => chip(x.name, x.icon, x.partner ? 'with ' + x.partner : '', 'u' + i)),
        u.length > shown.length && h('button', { class: 'btn', type: 'button', 'data-k': 'uall', onclick: () => { S.allUsed = true; renderUsed(); } }, 'Show all ' + num(u.length)))));
  }
  // Only runs when the button is pressed, so it costs nothing in the background.
  const worlds = new Map();
  async function findWorlds() {
    const name = S.item.name, had = worlds.get(name);
    if (had && had.loading) return;
    worlds.set(name, { ...had, loading: true });
    keepFocus(renderWorlds);
    let out;
    try { out = await api(itemUrl('worlds', { name, qty: 1 })); } catch (e) { out = { ...had, error: 'The ads could not be read: ' + e.message }; }
    worlds.set(name, { ...out, loading: false });
    if (S.item && S.item.name === name) {
      keepFocus(renderWorlds);
      say(plural(arr(out.offers).length, 'world') + ' found');
    }
  }
  async function copyWorld(world) {
    try { await navigator.clipboard.writeText(world); toast('Copied ' + world); } catch { toast('Could not copy. The world is ' + world); }
  }
  function dayText(day) {
    const t = Date.parse(day + ' UTC');
    if (!t) return day;
    const n = Math.floor(Date.now() / 864e5) - Math.floor(t / 864e5);
    return n <= 0 ? 'Ad from today' : n === 1 ? 'Ad from yesterday' : 'Ad from ' + n + ' days ago';
  }
  function renderWorlds() {
    const it = S.item, cur = currentRoute(), buying = !cur || cur.id === 'buy', slot = buying ? 'worlds' : 'worlds2';
    put(buying ? 'worlds2' : 'worlds');
    const st = worlds.get(it.name), list = arr(st && st.offers);
    const button = h('button', { class: 'btn find' + (st ? '' : ' main'), type: 'button', 'data-k': 'worlds', 'aria-disabled': String(!!(st && st.loading)), onclick: findWorlds },
      st && st.loading ? 'Looking through the ads…' : st ? 'Look again' : 'Find worlds selling ' + it.name);
    if (!st) { put(slot, h('div', { class: 'findrow' }, button, h('span', { class: 'note' }, buying ? 'From recent Discord ads' : 'If you would rather just buy it'))); return; }
    put(slot, h('section', { class: 'block worlds', 'aria-label': 'Worlds selling it' },
      h('div', { class: 'findrow' }, h('h3', null, 'Worlds selling it'), button),
      st.error && h('p', { class: 'note' }, st.error),
      list.length > 0 && h('ul', { class: 'worldlist' }, list.map((o) => h('li', null,
        h('button', { type: 'button', 'data-k': 'wo' + o.world, title: 'Copy the world name', 'aria-label': 'Copy world name ' + o.world + ', ' + o.price_text, onclick: () => copyWorld(o.world) },
          h('b', null, o.world), h('span', { class: 'world-day' }, dayText(o.day)),
          o.suspicious && h('span', { class: 'world-odd' }, 'Suspiciously cheap'),
          h('span', { class: 'shop-total' }, nice(o.price_text)))))),
      !list.length && !st.loading && !st.error && h('p', { class: 'note' }, 'None of the latest sell ads names a world.'),
      st.checked_at && h('p', { class: 'note' }, 'Cheapest first. Click a world to copy its name, then check the price there, as ads can be wrong or out of date.' +
        (st.no_world > 0 ? ' ' + plural(st.no_world, 'more ad') + (st.no_world === 1 ? ' names' : ' name') + ' no world.' : ''))));
  }
  function renderWays() {
    const st = S.item && S.live.get(S.item.name);
    if (!st) { put('ways'); return; }
    let body;
    if (st.state === 'loading') body = h('p', { class: 'note' }, 'Checking the wiki…');
    else if (st.state === 'error') {
      body = h('p', { class: 'note' }, 'The wiki could not be reached: ' + st.error + ' ',
        h('button', { class: 'textlink', type: 'button', 'data-k': 'wretry', onclick: () => loadLive(S.item.name, true) }, 'Try again'));
    } else if (!st.extra.length) body = h('p', { class: 'note' }, 'The wiki lists no other way.');
    else {
      body = h('ul', { class: 'ways' }, st.extra.map((x, i) => {
        const cost = isNum(x.total_wl) ? 'about ' + wl(x.total_wl) : isNum(x.gems) ? plural(x.gems, 'gem') : '';
        const mix = arr(x.combine);
        return h('li', null, h('div', { class: 'way-top' }, h('b', null, x.type || 'Other'), cost && h('span', null, cost)),
          x.condition && h('p', { class: 'note' }, x.condition),
          mix.length ? h('p', null, 'Combine ', mix.flatMap((c, j) => [j > 0 && (j === mix.length - 1 ? ' and ' : ', '), num(c.qty || 1) + ' × ',
            h('button', { class: 'textlink', type: 'button', 'data-k': 'w' + i + '.' + j, onclick: () => openItem(c.name, c.qty || 1) }, c.name)]), isNum(x.yields) && ' to get ' + num(x.yields), '.')
            : x.text && h('p', null, x.text));
      }));
    }
    put('ways', h('section', { class: 'block' }, h('h3', null, 'Other ways to get it'), body));
  }

  /* ---------- status ---------- */
  // Pops up once per start; "Later" leaves a button at the bottom.
  let offered = '';
  function offerUpdate(u, version) {
    $('update-btn').hidden = !u;
    if (!u || offered === u.version) return;
    offered = u.version;
    $('up-text').textContent = 'GrowRoute ' + u.version + ' is out. You have ' + version + '.';
    $('up-notes').replaceChildren(...arr(u.notes).map((n) => h('li', null, String(n))));
    $('up-get').onclick = () => { openLink(u.url); $('update').close(); };
    $('update').showModal();
  }
  $('update-btn').addEventListener('click', () => $('update').showModal());
  $('up-later').addEventListener('click', () => $('update').close());

  let pollTimer, lastPrices, note = '', noteUntil = 0;
  async function poll() {
    clearTimeout(pollTimer);
    let st = null;
    try { st = await api('status'); } catch { /* handled below */ }
    const wasDown = S.down, was = S.status;
    S.down = !st;
    if (st) {
      S.status = st;
      offerUpdate(st.update, st.version);
      const first = lastPrices === undefined, changed = st.prices_at !== lastPrices;
      lastPrices = st.prices_at;
      if ((!first && changed) || wasDown || (was && was.phase === 'loading' && st.phase !== 'loading')) {
        S.hasOther.forEach((ok, k) => { if (!ok) S.hasOther.delete(k); });
        runSearch(true);
        if (S.want) loadItem();
      }
    }
    renderStatus();
    pollTimer = setTimeout(poll, S.down ? 3000 : busy() ? 1000 : 20000);
  }
  const busy = () => !!S.status && (S.status.refreshing || S.status.phase === 'loading');

  function renderStatus() {
    const st = S.status;
    let text = '', alertText = '';
    const b = busy() && !S.down, total = st && st.pages_total, done = (st && st.pages_done) || 0;
    const pct = total ? Math.min(100, (done / total) * 100) : 0;
    const progress = total ? 'page ' + num(done) + ' of ' + num(total) : 'connecting';
    const first = b && !st.prices_at;
    const age = st && st.prices_at ? ago(st.prices_at) : '';
    if (S.down) alertText = 'GrowRoute has stopped answering. Close this window and open it again.';
    else if (st && st.phase === 'error') {
      alertText = (st.message || 'Prices could not be updated. Check your internet connection.') + (age ? ' You are seeing prices from ' + age + '.' : '');
    }
    if (note && Date.now() < noteUntil) text = note;
    else if (!st) text = S.down ? 'Not connected' : 'Starting';
    else if (b) text = (first ? 'Loading prices, ' : 'Updating prices, ') + progress;
    else {
      text = [age ? 'Prices updated ' + age : 'No prices yet', st.priced_items ? num(st.priced_items) + ' items' : '', st.recipes_count ? num(st.recipes_count) + ' recipes' : ''].filter(Boolean).join(' · ');
      if (st.phase === 'ready' && st.message) text += ' · ' + st.message;
    }
    $('status-text').textContent = text;
    $('status-text').title = text + (st && st.version ? '\nGrowRoute ' + st.version : '');
    $('status-bar').hidden = !b;
    $('first-load').hidden = !first;
    if (b) { $('status-bar').value = pct; $('first-bar').value = pct; $('first-text').textContent = 'Loading prices for the first time, ' + progress + '. You can search already.'; }
    $('refresh').disabled = b || S.down;
    const bn = $('banner');
    if ($('banner-text').textContent !== alertText) $('banner-text').textContent = alertText;
    bn.hidden = !alertText;
    $('banner-retry').hidden = S.down;
    $('banner-retry').disabled = b;
  }
  async function refresh() {
    try {
      const r = await api('refresh', {});
      if (r && r.started === false) { note = r.reason || 'Prices were updated a moment ago.'; noteUntil = Date.now() + 5000; setTimeout(renderStatus, 5100); }
    } catch (e) { note = 'Refresh did not start: ' + e.message; noteUntil = Date.now() + 5000; }
    poll();
  }
  $('refresh').addEventListener('click', refresh);
  $('banner-retry').addEventListener('click', refresh);
  setInterval(renderStatus, 15000);
  document.addEventListener('visibilitychange', () => { if (!document.hidden) poll(); });

  /* ---------- settings ---------- */
  const themeOf = (s) => (s && s.theme === 'light' ? 'light' : 'dark');
  function fillSettings() {
    const s = S.settings;
    document.documentElement.dataset.theme = themeOf(s);
    if (!s) return;
    $('s-bps').value = s.blocks_per_seed; $('s-pct').value = s.min_saving_pct; $('s-wl').value = s.min_saving_wl;
    document.querySelectorAll('input[name=theme]').forEach((r) => { r.checked = r.value === themeOf(s); });
    document.querySelectorAll('input[name=goal]').forEach((r) => { r.checked = r.value === (s.goal || 'balanced'); });
  }
  let saveTimer;
  const form = $('settings');
  form.addEventListener('submit', (e) => e.preventDefault());
  form.addEventListener('input', () => {
    const theme = form.querySelector('input[name=theme]:checked');
    if (theme) document.documentElement.dataset.theme = theme.value;
    clearTimeout(saveTimer);
    if (!form.checkValidity()) { $('s-note').textContent = 'One of these numbers is outside its range.'; return; }
    $('s-note').textContent = '';
    saveTimer = setTimeout(async () => {
      const next = { blocks_per_seed: Number($('s-bps').value), min_saving_pct: Number($('s-pct').value), min_saving_wl: Number($('s-wl').value), theme: theme ? theme.value : 'dark',
        goal: (form.querySelector('input[name=goal]:checked') || { value: 'balanced' }).value };
      const old = S.settings;
      try {
        await api('settings', next);
        S.settings = next;
        $('s-note').textContent = 'Saved';
        if (S.want && (!old || ['blocks_per_seed', 'min_saving_pct', 'min_saving_wl', 'goal'].some((k) => old[k] !== next[k]))) loadItem();
      } catch (e) { $('s-note').textContent = 'Not saved: ' + e.message; }
    }, 300);
  });
  form.addEventListener('toggle', (e) => { if (e.newState === 'open') { $('s-note').textContent = ''; fillSettings(); } });

  /* ---------- start ---------- */
  const reveal = () => document.documentElement.classList.remove('booting');
  setTimeout(reveal, 400);
  api('settings').then((s) => { S.settings = s; fillSettings(); }).catch(() => {}).finally(reveal);
  q.focus();
  runSearch();
  poll();
})();
