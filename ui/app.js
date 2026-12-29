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
    close: 'm4 4 8 8M12 4l-8 8', minus: 'M4 8h8', plus: 'M4 8h8M8 4v8',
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
    list = withExtras(text, list);
    const prev = keepActive && S.list[S.active] && S.list[S.active].name;
    S.list = list; S.searched = text;
    S.active = prev ? list.findIndex((r) => r.name === prev) : (text && list.length ? 0 : -1);
    $('list-title').textContent = text ? (list.length >= LIMIT ? 'Best ' + LIMIT + ' matches' : plural(list.length, 'match', 'matches')) : 'Popular items';
    renderList(keepActive);
    if (!list.length) emptyList(text ? 'Nothing matches "' + text + '". Check the spelling or try one word of the name.' : 'Items appear here once prices have loaded.');
  }
  // Besides items, the search finds the app's own pages and tools, and offers to go to a world.
  const PAGES = [
    ['tab-today', 'Today', 'Daily quests and what to do today'], ['tab-guides', 'Guides', 'How to do quests and events'],
    ['tab-help', 'Game help', 'Help over the game: surgery, villains, trades and more'], ['tab-pets', 'Pet battles', 'Battle pets, abilities, elements and cooldowns'],
  ];
  function places() {
    const tool = (k, title, sub) => ({ extra: 'page', name: title, sub, go: () => { $('tab-more').click(); openTool(k); } });
    return [...PAGES.map(([id, title, sub]) => ({ extra: 'page', name: title, sub, go: () => $(id).click() })),
      ...HELP.map(([k, title, sub]) => ({ extra: 'page', name: title, sub, go: () => { showTool('help'); openHelp(k); } })), ...KIT.map(([k, title, sub]) => tool(k, title, sub))];
  }
  function withExtras(text, list) {
    const warp = /^\/warp\s+/i.test(text), words = text.toLowerCase().replace(/^\/warp\s+/, '').split(/\s+/).filter(Boolean);
    if (!words.length) return list;
    const name = words.join('').toUpperCase(), world = /^[A-Z0-9]{2,24}$/.test(name) && words.length === 1 && { extra: 'world', name };
    if (warp) return world ? [world] : [];
    const found = places().filter((p) => words.every((w) => (p.name + ' ' + p.sub).toLowerCase().includes(w))).slice(0, 3);
    const out = [...found, ...list];
    if (world) {
      // An item that starts with the text comes first; otherwise the world does.
      if (list.some((r) => r.name.toUpperCase().replace(/\s+/g, '').startsWith(name))) out.push(world); else out.unshift(world);
    }
    return out;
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
      if (r.extra) {
        const world = r.extra === 'world';
        return h('li', { class: 'row extra', role: 'option', id: 'opt' + i, 'aria-selected': 'false', onclick: () => { S.active = i; pick(); } },
          h('span', { class: 'tile mark', 'aria-hidden': 'true' }, world ? '→' : '★'),
          h('span', { class: 'row-name' }, world ? 'Go to world ' + r.name : r.name, h('small', null, world ? (S.settings && S.settings.auto_join ? 'Joins it in Growtopia' : 'Shows /warp ' + r.name + ' over the game') : r.sub)),
          h('span', { class: 'row-end' }));
      }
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
      el.setAttribute('aria-selected', String(!!S.want && !S.list[i].extra && S.list[i].name === S.want.name));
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
    if (r.extra === 'world') { goWorld(r.name); return; }
    if (r.extra) { r.go(); return; }
    openItem(r.name, 1);
    q.select();
  }
  function queryChanged() {
    if (document.querySelector('.columns').hidden) showTool('items');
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
      if (document.querySelector('.columns').hidden) showTool('items');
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
  // Worlds the player found sold out stay hidden for this item for six hours.
  const EMPTY_FOR = 6 * 3600e3;
  function emptyWorlds() {
    let all = {};
    try { all = JSON.parse(localStorage.getItem('gr-empty') || '{}') || {}; } catch (e) { all = {}; }
    const now = Date.now();
    for (const k of Object.keys(all)) if (!(now - all[k] < EMPTY_FOR)) delete all[k];
    return all;
  }
  function markEmpty(item, world) {
    const all = emptyWorlds();
    all[item + '|' + world] = Date.now();
    try { localStorage.setItem('gr-empty', JSON.stringify(all)); } catch (e) { /* private mode */ }
    keepFocus(renderWorlds);
    toast(world + ' hidden for 6 hours.');
  }
  // While the list is on screen, it looks again every minute, so new ads come in by themselves.
  let worldsTimer;
  function keepWorldsFresh() {
    clearTimeout(worldsTimer);
    worldsTimer = setTimeout(() => {
      const st = S.item && worlds.get(S.item.name);
      if (st && !st.loading && document.visibilityState === 'visible' && !document.querySelector('.columns').hidden) findWorlds(true);
      else if (st) keepWorldsFresh();
    }, 60000);
  }
  async function findWorlds(quiet) {
    const name = S.item.name, had = worlds.get(name);
    if (had && had.loading) return;
    worlds.set(name, { ...had, loading: !quiet || !had, refreshing: true });
    keepFocus(renderWorlds);
    let out;
    try { out = await api(itemUrl('worlds', { name, qty: 1 })); } catch (e) { out = { ...had, error: 'The ads could not be read: ' + e.message }; }
    worlds.set(name, { ...out, loading: false, refreshing: false });
    if (S.item && S.item.name === name) {
      keepFocus(renderWorlds);
      if (quiet !== true) say(plural(arr(out.offers).length, 'world') + ' found');
      keepWorldsFresh();
    }
  }
  // The name appears over the game; the player types it. Programs that press keys are against the game's rules.
  let goingTimer;
  function showGoing(world) {
    clearTimeout(goingTimer);
    $('going').hidden = !world;
    $('going-name').textContent = '/warp ' + world;
    $('going-join').hidden = !!(S.settings && S.settings.auto_join);
    if (world) goingTimer = setTimeout(() => showGoing(''), 120000);
  }
  async function goWorld(world) {
    try { const r = await api('world', { name: world }); if (r && r.joined) toast('Going to ' + world + '.'); else showGoing(world); } catch (e) { toast(e.status === 409 ? e.message + '. The world is ' + world : 'Could not show it: ' + e.message); }
  }
  $('going-join').addEventListener('click', () => { showGoing(''); $('risk').showModal(); });
  $('going-hide').addEventListener('click', () => { showGoing(''); api('world', { name: '' }).catch(() => {}); });
  function agoText(o) {
    if (!(o.minutes >= 0)) return dayText(o.day);
    const m = o.minutes;
    return m < 1 ? 'Posted just now' : m < 60 ? 'Posted ' + m + ' min ago' : 'Posted ' + Math.floor(m / 60) + ' h ago';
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
    const st = worlds.get(it.name), hidden = emptyWorlds(), all = arr(st && st.offers), list = all.filter((o) => !hidden[it.name + '|' + o.world]);
    const button = h('button', { class: 'btn find' + (st ? '' : ' main'), type: 'button', 'data-k': 'worlds', 'aria-disabled': String(!!(st && st.loading)), onclick: findWorlds },
      st && st.loading ? 'Looking through the ads…' : st && st.refreshing ? 'Checking…' : st ? 'Look again' : 'Find worlds selling ' + it.name);
    if (!st) { put(slot, h('div', { class: 'findrow' }, button, h('span', { class: 'note' }, buying ? 'From recent Discord ads' : 'If you would rather just buy it'))); return; }
    put(slot, h('section', { class: 'block worlds', 'aria-label': 'Worlds selling it' },
      h('div', { class: 'findrow' }, h('h3', null, 'Worlds selling it'), button),
      st.error && h('p', { class: 'note' }, st.error),
      list.length > 0 && h('ul', { class: 'worldlist' }, list.map((o) => h('li', { class: o.minutes >= 0 && o.minutes < 60 ? 'fresh' : null },
        h('button', { type: 'button', 'data-k': 'wo' + o.world, title: 'Show this name over the game', 'aria-label': 'Go to world ' + o.world + ', ' + o.price_text + ', ' + agoText(o), onclick: () => goWorld(o.world) },
          h('b', null, o.world), h('span', { class: 'world-day' }, agoText(o) + (o.posts > 1 ? ' · ' + o.posts + ' ads in 24 h' : '')),
          o.suspicious && h('span', { class: 'world-odd' }, 'Suspiciously cheap'),
          h('span', { class: 'shop-total' }, nice(o.price_text))),
        h('button', { class: 'textlink world-empty', type: 'button', 'data-k': 'we' + o.world, 'aria-label': o.world + ' is sold out, hide it', onclick: () => markEmpty(it.name, o.world) }, 'Sold out')))),
      !list.length && !st.loading && !st.error && h('p', { class: 'note' }, all.length ? 'You marked every world sold out. New ads come in by themselves.' : 'No sell ad from the last day names a world.'),
      st.checked_at && h('p', { class: 'note' }, 'Newest first, from the last 24 hours; it looks again every minute. Click a world and its name appears over the game. Press Sold out to hide a world for 6 hours.' +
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
  // ---- surgery and villain help ----
  const TOOLS = ['items', 'help', 'more', 'today', 'guides', 'pets', 'surgery', 'villains'];
  function helper(path, p, group, start, shown, root = document) {
    let timer = 0, on = false;
    const el = (n) => root.querySelector('#' + p + '-' + n);
    const corners = [...root.querySelectorAll(`[name=${group}]`)];
    function render(s) {
      on = s.on;
      if (el('dot')) el('dot').hidden = !s.on;
      el('toggle').textContent = s.on ? 'Turn off' : 'Turn on';
      el('toggle').classList.toggle('main', !s.on);
      const v = s.view;
      const live = s.on && v.found;
      const label = (v.label || '').toLowerCase();
      el('card').classList.toggle('live', live);
      el('card').classList.toggle('urgent', live && v.advice.urgent);
      el('label').textContent = !live ? 'Status' : label ? label[0].toUpperCase() + label.slice(1) : v.advice.urgent ? 'Do this now' : 'Next step';
      el('tool').textContent = live ? v.advice.tool : !s.on ? 'Off' : s.game ? 'Ready' : 'Growtopia is not open';
      el('why').textContent = live ? v.advice.why : !s.on ? 'Nothing is being read.'
        : s.game ? start : 'Start the game and I will find it.';
      el('facts').textContent = live ? v.facts : '';
      if (v.text || !s.on) el('text').textContent = v.text || 'Nothing yet.';
      for (const r of corners) r.checked = r.value === s.corner;
    }
    async function poll() {
      clearTimeout(timer);
      if (!shown()) return;
      try { render(await api(path)); } catch (e) { el('why').textContent = e.message; }
      if (on && !document.hidden) timer = setTimeout(poll, 1000);
    }
    async function set(want) {
      try { render(await api(path, { on: want, corner: corners.find((r) => r.checked).value })); } catch (e) { toast(e.message); }
      poll();
    }
    el('toggle').addEventListener('click', () => set(!on));
    for (const r of corners) r.addEventListener('change', () => set(on));
    document.addEventListener('visibilitychange', poll);
    return poll;
  }
  const pollSurgery = helper('surgery', 'sg', 'corner', 'Go to the game and start a surgery.', () => !$('surgery').hidden);
  const pollVillains = helper('help/villains', 'vf', 'vcorner', 'Go to the game and touch a crime.', () => !$('villains').hidden);
  function showTool(name) {
    for (const n of TOOLS) {
      (n === 'items' ? document.querySelector('.columns') : $(n)).hidden = n !== name;
      const tab = $('tab-' + n), mine = n === name || (n === 'help' && (name === 'surgery' || name === 'villains'));
      if (tab) tab.setAttribute('aria-pressed', String(mine));
    }
    if (name === 'help') openHelp('');
    if (name === 'surgery') pollSurgery();
    if (name === 'villains') pollVillains();
    if (name === 'today') pollToday();
    if (name === 'pets') { findPets(); $('pet-q').focus(); }
    if (name === 'guides') openGuide('');
    if (name === 'more') openTool('');
    if (name === 'items') q.focus();
  }
  for (const n of TOOLS) if ($('tab-' + n)) $('tab-' + n).addEventListener('click', () => showTool(n));
  document.querySelectorAll('.to-help').forEach((b) => b.addEventListener('click', () => showTool('help')));
  // ---- pet battles ----
  let petTimer, petSeq = 0;
  async function findPets() {
    const seq = ++petSeq, text = $('pet-q').value.trim();
    let r;
    try { r = await api('pets?q=' + encodeURIComponent(text)); } catch (e) { $('pet-count').textContent = 'Could not load the pets: ' + e.message; return; }
    if (seq !== petSeq) return;
    const pets = arr(r.pets), chart = Object.entries(r.chart || {});
    $('pet-chart').textContent = chart.length ? 'Elements: ' + chart.map(([a, b]) => a + ' beats ' + b).join(', ') + '. Worked out from ability texts, not confirmed.' : '';
    $('pet-count').textContent = text ? (pets.length ? (pets.length >= 60 ? 'Best 60 matches' : plural(pets.length, 'pet', 'pets')) : 'No pet matches "' + text + '".') : 'All ' + (r.total || pets.length) + ' battle pets (showing ' + pets.length + ')';
    $('pet-list').replaceChildren(...pets.map((p) => h('li', null,
      tile(p.icon, p.name),
      h('div', null,
        h('b', null, p.name), ' ', h('span', { class: 'note' }, arr(p.elements).join(', ')),
        ...arr(p.abilities).map((a) => h('p', null, h('b', null, a.name), ' · ' + (a.element || '') + (a.cooldown ? ' · ' + a.cooldown + ' s cooldown' : ' · always on') + (a.effect ? ' · ' + a.effect : ''))),
        p.obtain && h('p', { class: 'note' }, p.obtain)),
      h('span', { class: 'row-price' }, isNum(p.worth) ? (p.rough ? 'about ' : '') + wl(p.worth) : ''))));
  }
  $('pet-q').addEventListener('input', () => { clearTimeout(petTimer); petTimer = setTimeout(findPets, 120); });
  $('vf-guide').addEventListener('click', () => { showTool('guides'); openGuide('villains'); });

  // ---- guides ----
  let guideList = null;
  async function loadGuides() {
    if (!guideList) guideList = await (await fetch('/guides.json')).json();
    return guideList;
  }
  function goItem(name, qty) { showTool('items'); openItem(name, qty || 1); }
  // [[Name]] opens an item; a number right before it is how many.
  function rich(text) {
    return text.split(/\[\[(.*?)\]\]/).map((part, i, all) => {
      if (i % 2 === 0) return part;
      const n = /([\d,]+) $/.exec(all[i - 1]);
      return h('button', { class: 'textlink', type: 'button', onclick: () => goItem(part, n ? Number(n[1].replace(/,/g, '')) : 1) }, part);
    });
  }
  async function openGuide(id) {
    let all;
    try { all = await loadGuides(); } catch { toast('The guides could not be opened.'); return; }
    const g = all.find((x) => x.id === id);
    $('gd-list').hidden = !!g; $('gd-one').hidden = !g;
    if (!g) {
      const groups = [...new Set(all.map((x) => x.group))];
      $('gd-list').replaceChildren(h('h1', null, 'Guides'), ...groups.flatMap((name) => [h('h2', null, name),
        h('ul', { class: 'cards' }, all.filter((x) => x.group === name).map((x) => h('li', null,
          h('button', { type: 'button', onclick: () => openGuide(x.id) }, h('b', null, x.title), h('span', null, x.sum)))))]));
      return;
    }
    $('gd-one').replaceChildren(h('button', { class: 'flat back', type: 'button', onclick: () => openGuide('') }, svg('back'), h('span', null, 'All guides')),
      h('h1', null, g.title), ...g.body.map((b) => b.p ? h('p', null, rich(b.p))
        : b.steps ? h('ol', { class: 'g-steps' }, b.steps.map((s) => h('li', null, rich(s))))
        : b.list ? h('ul', { class: 'g-list' }, b.list.map((s) => h('li', null, rich(s))))
        : h('table', null, h('thead', null, h('tr', null, b.head.map((c) => h('th', { scope: 'col' }, c)))), h('tbody', null, b.rows.map((row) => h('tr', null, row.map((c) => h('td', null, rich(c)))))))),
      g.id === 'villains' && h('button', { class: 'btn find main', type: 'button', onclick: () => showTool('villains') }, 'Open Villain help'),
      g.id === 'crystals' && h('button', { class: 'btn find main', type: 'button', onclick: () => { showTool('more'); openTool('crystals'); } }, 'Open the crystal list'),
      g.id === 'surgery' && h('button', { class: 'btn find main', type: 'button', onclick: () => showTool('surgery') }, 'Open Surgery help'),
      h('p', { class: 'note g-src' }, 'Facts from the Growtopia Wiki, last updated by its writers in February 2026. The game may have changed since.'));
    $('guides').scrollTop = 0;
  }
  const guideButton = (id, text) => h('button', { class: 'btn', type: 'button', onclick: async () => { showTool('guides'); await openGuide(id); } }, text || 'How to');

  // ---- today ----
  const DAILY = [['daily', 'Daily quest', 'Bring two kinds of items to Crazy Jim: 1 Growtoken', 'daily'], ['goals', 'All three life goals', 'Awesomeness and prizes', 'daily'],
    ['role', 'First role quest', 'Type /roles in chat: 1 Growtoken', 'roles'], ['challenge', 'Daily challenge', 'Two hours, one hour later each day', 'challenge']];
  const BONUS = [['Gem bonus', 5, 'gems'], ['Fish bonus', 10, 'fishing'], ['Surgery bonus', 15, 'surgery'], ['Geiger bonus', 20, 'geiger'], ['Villain bonus', 25, 'villains'], ['Growtoken bonus', 30, 'growtokens'],
    ['Lobster bonus', 35, 'lobster'], ['Wolfworld bonus', 40, 'wolfworld'], ['Pet battle bonus', 45, 'bonuses'], ['Chemsynth bonus', 50, 'chemsynth'], ['Cooking bonus', 55, 'cooking'], ['Life goals bonus', 60, 'daily'], ['Mega bonus', 65, 'bonuses']];
  let todayTimer = 0, reading = false, todaySeen = '';
  const costs = new Map();
  async function costOf(name, qty, el) {
    const key = lastPrices + '|' + name + '|' + qty;
    if (!costs.has(key)) costs.set(key, api(itemUrl('item', { name, qty })).then((it) => arr(it.routes)[it.recommended]).catch(() => null));
    const r = await costs.get(key);
    el.textContent = r ? r.title + ', ' + (r.total_wl > 0 ? 'about ' + wl(r.total_wl) : 'free') : 'No price known';
  }
  async function change(body) {
    try { renderToday(await api('today', body)); return true; } catch (e) { toast(e.message.charAt(0).toUpperCase() + e.message.slice(1)); return false; }
  }
  function tick(id, title, sub, guide, on) {
    return h('li', null, h('label', null, h('input', { type: 'checkbox', checked: on, onchange: (e) => change({ do: 'tick', id, on: e.target.checked }) }), h('span', null, h('b', null, title), sub && h('small', null, sub))), guideButton(guide));
  }
  function questRow(x) {
    const cost = x.item && !x.done ? h('span', { class: 'q-cost' }, 'Checking the price') : null;
    const left = Math.max(1, x.need - x.have);
    if (cost) costOf(x.item, clampQty(left), cost);
    return h('li', { class: x.done ? 'done' : '' },
      h('label', null, h('input', { type: 'checkbox', checked: x.done, 'aria-label': 'Done: ' + x.text, onchange: (e) => change({ do: 'done', id: x.id, on: e.target.checked }) }),
        h('span', null, h('b', null, x.text), !x.done && h('small', null, cost || x.tip))),
      h('div', { class: 'q-do' }, x.have > 0 && !x.done && h('span', { class: 'q-num' }, num(x.have) + ' of ' + num(x.need)),
        !x.done && x.item && h('button', { class: 'btn', type: 'button', onclick: () => goItem(x.item, left) }, 'Get it'),
        !x.done && x.guide && guideButton(x.guide),
        h('button', { class: 'iconbtn', type: 'button', title: 'Remove', 'aria-label': 'Remove ' + x.text, onclick: () => change({ do: 'remove', id: x.id }) }, svg('close'))),
      x.have > 0 && !x.done && h('progress', { max: x.need, value: x.have, 'aria-label': 'Progress' }));
  }
  function eventsOn(day) {
    const d = Number(day.slice(8)), m = Number(day.slice(5, 7)), out = [];
    if (d === 28) out.push(['Today', 'Night Of The Comet: Comet Dust appears in worlds']);
    else if (d < 28 && d >= 21) out.push(['In ' + plural(28 - d, 'day'), 'Night Of The Comet']);
    if (d >= 7 && d <= 11) out.push(['Now', 'The Grand Tournament, for pet battlers']);
    else if (d < 7) out.push(['In ' + plural(7 - d, 'day'), 'The Grand Tournament, for pet battlers']);
    const big = { 1: 'Anniversary Week', 2: "Valentine's Week", 3: "St. Patrick's Week", 4: 'Easter Week', 5: 'Cinco De Mayo Week', 6: 'SummerFest', 7: 'SummerFest', 8: 'Player Appreciation Week', 9: 'Harvest Festival', 10: 'Halloween', 11: 'Thanksgiving Week', 12: 'WinterFest' }[m];
    out.push(['Usually this month', big]);
    return out;
  }
  function renderToday(t) {
    reading = t.reading;
    $('td-dot').hidden = !reading;
    $('td-read').textContent = reading ? 'Stop reading' : 'Read my quests';
    $('td-read').classList.toggle('main', !reading);
    $('td-hint').textContent = !reading ? 'Turn this on, then open your quests in the game. They are added here by themselves, with the quickest way for each.'
      : t.game ? 'Reading. Open Crazy Jim (dial 12345), or Goals & Quests on your wrench menu.' : 'Reading. Growtopia is not open yet.';
    const mins = Math.max(0, Math.round((Date.parse(t.next) - Date.now()) / 60000));
    $('td-reset').textContent = 'New day in ' + (mins >= 60 ? Math.floor(mins / 60) + ' h ' : '') + (mins % 60) + ' min';
    const seen = JSON.stringify([t.day, t.quests, t.ticks, lastPrices]);
    if (seen === todaySeen) return; // keeps the focus where it is
    todaySeen = seen;
    $('td-events').replaceChildren(...eventsOn(t.day).map(([when, what]) => h('p', null, h('b', null, when), ' ' + what)));
    $('td-quests').replaceChildren(...[...t.quests].sort((a, b) => a.done - b.done).map(questRow));
    $('td-daily').replaceChildren(...DAILY.map(([id, title, sub, guide]) => tick(id, title, sub, guide, t.ticks[id])));
    $('td-bonus').replaceChildren(...BONUS.map(([title, need, guide]) => tick('b' + need, title, 'From ' + need + '% Awesomeness', guide, t.ticks['b' + need])));
    $('td-bonus-h').textContent = 'Daily bonuses (' + BONUS.filter((b) => t.ticks['b' + b[1]]).length + ' of ' + BONUS.length + ')';
  }
  async function pollToday() {
    clearTimeout(todayTimer);
    if ($('today').hidden || document.hidden) return;
    try { renderToday(await api('today')); } catch { /* the banner tells */ }
    todayTimer = setTimeout(pollToday, reading ? 1500 : 30000);
  }
  $('td-read').addEventListener('click', async () => { await change({ do: 'read', on: !reading }); pollToday(); });
  $('td-add').addEventListener('submit', async (e) => {
    e.preventDefault();
    if ($('td-text').value.trim() && await change({ do: 'add', id: $('td-text').value })) $('td-text').value = '';
  });
  document.addEventListener('visibilitychange', pollToday);

  // ---- tools ----
  // Help over the game that lives on the Tools page: id, title, line in the list, what it does, note, how to begin.
  const LIVE = [
    ['trade', 'Live trade check', 'Is it fair? Shown before you say yes', 'Turn it on, then trade as usual. The first window has only pictures, so there it warns you when the deal changes. On the last screen, before Do The Trade!, it adds up both sides and says if it is fair.', 'It never accepts or presses anything, and it can\'t price worlds. It can misread, so always look at the items yourself.', 'Go to the game and open a trade.'],
    ['synth', 'Chemsynth help', 'Which tool to use on which tank', 'Turn it on, then start a synthesis. Keep all ten tanks on the screen. It shows the next tool and rings the tank; use it when the lid of that tank lights up.', 'It never presses anything. It can misread colours, so check the tank before you use a tool.', 'Go to the game and start a synthesis.'],
    ['star', 'Startopia help', 'Which star tool to use next', 'Turn it on, then start a star voyage. It knows the tool order of every mission and shows the next one, and warns you when the ship, crew or reputation gets low.', 'It never presses anything. It counts the steps from what it reads, so if you turn it on mid-mission, check the step it shows.', 'Go to the game and start a star voyage.'],
    ['cook', 'Cooking help', 'When to add each ingredient', 'Turn it on and cook on Low heat. From the box over the oven it works out the recipe, counts down to the next ingredient and tells you when to punch.', 'It never presses anything. The times are from the wiki for Low heat. If it guesses the wrong recipe, check the list below.', 'Go to the game and put the first ingredient in an oven.'],
    ['shop', 'Shop scanner', 'Is this vending machine a good deal?', 'Turn it on, then stand at a vending machine or open it. It compares the price with what others ask.', 'It never buys anything. The usual price comes from trade ads, so treat it as a guide.', 'Go to the game and stand at a vending machine.'],
  ];
  const livePages = {};
  const secs = (n) => (n >= 60 ? Math.floor(n / 60) + ' min ' + (n % 60 ? Math.round(n % 60) + ' s' : '') : Math.round(n) + ' s').trim();
  async function cookList(el) {
    if (el.querySelector('.recipes')) return;
    let r;
    try { r = await api('cooking'); } catch { return; }
    const list = h('ul', { class: 'petlist' }), find = h('input', { type: 'search', placeholder: 'Find a recipe or ingredient', 'aria-label': 'Find a recipe', maxlength: 40 });
    const show = () => {
      const w = find.value.toLowerCase().split(/\s+/).filter(Boolean);
      list.replaceChildren(...arr(r.recipes).filter((x) => w.every((s) => (x.name + ' ' + x.steps.map((p) => p.item).join(' ')).toLowerCase().includes(s))).map((x) => h('li', null, h('span'), h('div', null,
        h('b', null, x.name),
        ...x.steps.map((p) => h('p', null, (p.at < 0 ? 'Any time' : 'At ' + secs(p.at)) + ': ' + (p.count > 1 ? p.count + ' × ' : '') + p.item + (p.note ? ' (' + p.note + ')' : ''))),
        h('p', null, h('b', null, 'Punch at ' + secs(x.punch))), x.note && h('p', { class: 'note' }, x.note)), h('span'))));
    };
    find.addEventListener('input', show);
    el.append(h('section', { class: 'recipes' }, h('h2', null, 'Recipes (times on Low)'), h('div', { class: 'searchbox' }, find), list));
    show();
  }
  function livePage([id, title, , text, noteText, start]) {
    if (!livePages[id]) {
      const p = 'lv' + id, group = id + 'corner';
      const el = h('div', null, lead(title, text), h('button', { id: p + '-toggle', class: 'btn find main', type: 'button' }, 'Turn on'),
        h('section', { id: p + '-card', class: 'sg-card', 'aria-live': 'polite' }, h('p', { id: p + '-label', class: 'sg-label' }), h('p', { id: p + '-tool', class: 'sg-tool' }), h('p', { id: p + '-why' }), h('p', { id: p + '-facts', class: 'note' })),
        h('fieldset', { class: 'sg-corner' }, h('legend', null, 'Where the box sits in the game'), h('div', { class: 'seg' }, [['top-left', 'Top left'], ['top-right', 'Top right'], ['bottom-left', 'Bottom left'], ['bottom-right', 'Bottom right']].map(([v, t], i) => h('label', null, h('input', { type: 'radio', name: group, value: v, checked: i === 0 }), h('span', null, t))))),
        h('p', { class: 'note' }, 'It only looks at the Growtopia window while it is on. Pictures stay on this PC and are not saved. ' + noteText),
        h('details', { class: 'fold' }, h('summary', null, 'Wrong advice? See what it read'), h('p', { id: p + '-text', class: 'sg-text' })));
      livePages[id] = { el, poll: helper('help/' + id, p, group, start, () => el.isConnected && !$('help').hidden, el) };
    }
    $('hp-body').replaceChildren(livePages[id].el);
    if (id === 'cook') cookList(livePages[id].el);
    livePages[id].poll();
  }
  const KIT = [
    ['profit', 'Profit finder', 'What to grow and sell right now'],
    ['trade', 'Trade check', 'Is this trade fair? Add up both sides'],
    ['alerts', 'Price alerts', 'Get a message when a price is right'],
    ['timers', 'Timers', 'Trees and providers that are ready'],
    ['farm', 'Farm planner', 'Blocks, seeds and XP from your trees'],
    ['crystals', 'Crystals', 'What five crystals make, and if it pays'],
    ['own', 'My stuff', 'What everything you own is worth'],
    ['locks', 'Lock calculator', 'WL, DL and BGL, and price times amount'],
  ];
  let kit = '', kitTimer = 0, readyCount = 0, clockGap = 0;
  const kept = {}; // what was typed, by tool
  const btn = (text, onclick, main) => h('button', { class: 'btn' + (main ? ' find main' : ''), type: 'button', onclick }, text);
  const removeBtn = (name, onclick) => h('button', { class: 'iconbtn', type: 'button', 'aria-label': 'Remove ' + name, title: 'Remove', onclick }, svg('close'));
  const lead = (title, text) => [h('h1', null, title), h('p', { class: 'sg-lead' }, text)];
  const itemLink = (name) => h('button', { class: 'textlink', type: 'button', onclick: () => goItem(name) }, name);
  const body = (...kids) => $('tl-body').replaceChildren(...kids.flat().filter(Boolean));
  const field = (label, input, cls) => h('label', { class: 'tl-field' + (cls ? ' ' + cls : '') }, h('span', null, label), input);
  const numberBox = (value, o) => h('input', Object.assign({ type: 'number', min: '1', max: '1000000', step: '1', value, required: true }, o));
  function choice(options, value, onchange) {
    const s = h('select', { onchange: () => onchange(s.value) }, options.map(([v, t]) => h('option', { value: v }, t)));
    s.value = value;
    return s;
  }
  function showReady(n) {
    readyCount = n || 0;
    $('tl-dot').hidden = !readyCount;
    $('tl-dot').textContent = ' ' + readyCount + ' ready';
  }

  // A text box that finds items while typing. pick gets the full name.
  let pickers = 0;
  function picker(placeholder, pick, value) {
    const id = 'pick' + (++pickers);
    let list = [], at = -1, seq = 0;
    const ul = h('ul', { id, class: 'pickmenu', role: 'listbox', hidden: true });
    const input = h('input', { type: 'text', role: 'combobox', 'aria-expanded': 'false', 'aria-controls': id, 'aria-autocomplete': 'list', 'aria-label': placeholder, placeholder, autocomplete: 'off', spellcheck: 'false', maxlength: '80', value: value || '' });
    const mark = () => {
      [...ul.children].forEach((li, i) => li.setAttribute('aria-selected', String(i === at)));
      if (at >= 0) { input.setAttribute('aria-activedescendant', id + '-' + at); ul.children[at].scrollIntoView({ block: 'nearest' }); } else input.removeAttribute('aria-activedescendant');
    };
    const show = (on) => { ul.hidden = !on; input.setAttribute('aria-expanded', String(on)); };
    const take = (name) => { seq++; input.value = name; show(false); pick(name, input); };
    input.addEventListener('input', async () => {
      const mine = ++seq, text = input.value.trim();
      if (!text) { show(false); return; }
      try { list = await api('search?limit=8&q=' + encodeURIComponent(text)); } catch { return; }
      if (mine !== seq) return;
      at = list.length ? 0 : -1;
      ul.replaceChildren(...list.map((it, i) => h('li', { id: id + '-' + i, role: 'option', onmousedown: (e) => { e.preventDefault(); take(it.name); } }, tile(it.icon, it.name), h('span', null, it.name))));
      show(list.length > 0); mark();
    });
    input.addEventListener('keydown', (e) => {
      if (ul.hidden) return;
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { at = (at + (e.key === 'ArrowDown' ? 1 : list.length - 1)) % list.length; mark(); e.preventDefault(); }
      else if (e.key === 'Enter' && at >= 0) { e.preventDefault(); take(list[at].name); }
      else if (e.key === 'Escape') { show(false); e.stopPropagation(); }
    });
    input.addEventListener('blur', () => show(false));
    return { box: h('div', { class: 'picker' }, input, ul), input };
  }
  async function toolChange(b) {
    try { return await api('tools', b); } catch (e) { toast(e.message[0].toUpperCase() + e.message.slice(1) + '.'); return null; }
  }
  async function toolGet(path) {
    try { return await api(path); } catch (e) { toast(e.message[0].toUpperCase() + e.message.slice(1) + '.'); return null; }
  }

  function openTool(id) {
    clearTimeout(kitTimer);
    kit = id;
    $('tl-list').hidden = !!id; $('tl-one').hidden = !id;
    if (!id) {
      const cards = (list) => h('ul', { class: 'cards' }, list.map(([k, title, sub]) => h('li', null,
        h('button', { type: 'button', onclick: () => openTool(k) }, h('b', null, title), h('span', null, sub)))));
      $('tl-list').replaceChildren(h('h1', null, 'Tools'), h('p', { class: 'sg-lead' }, 'Calculators and lists. For help over the game, see Game help.'), cards(KIT));
      return;
    }
    body();
    SHOW[id]();
    $('more').scrollTop = 0;
  }
  $('tl-back').addEventListener('click', () => openTool(''));

  // ---- game help: everything that helps over the game, and the noticing ----
  const HELP = [
    ['surgery', 'Surgery', 'Which tool to use next'], ['villains', 'Villain fights', 'Which card to pick and play'],
    ['trade', 'Trades', 'Is it fair? Warns when the deal changes'], ['shop', 'Vending machines', 'Is the price good?'],
    ['synth', 'Chemsynth', 'Which tool on which tank'], ['star', 'Startopia', 'Which star tool next'], ['cook', 'Cooking', 'When to add each ingredient'],
  ];
  const STATE = { helping: 'Helping now', asking: 'Asking in the game', muted: 'Quiet for now', watching: '' };
  let helpTimer;
  async function openHelp(id) {
    clearTimeout(helpTimer);
    $('hp-list').hidden = !!id; $('hp-one').hidden = !id;
    if (id === 'surgery' || id === 'villains') { showTool(id); return; }
    if (id) { livePage(LIVE.find((x) => x[0] === id)); $('help').scrollTop = 0; return; }
    let a;
    try { a = await api('auto'); } catch (e) { $('hp-list').replaceChildren(h('h1', null, 'Game help'), h('p', null, e.message)); return; }
    if ($('help').hidden || !$('hp-one').hidden) return;
    const ask = arr(a.ask), save = async (next) => {
      try { S.settings = await api('settings', Object.assign({}, S.settings, next)); } catch (e) { toast('Not saved: ' + e.message); }
      openHelp('');
    };
    const states = a.states || {};
    const busy = HELP.filter(([k]) => states[k] === 'helping' || states[k] === 'asking').length;
    $('hp-dot').hidden = !busy; $('hp-dot').textContent = ' ' + busy + ' on';
    $('hp-list').replaceChildren(
      h('h1', null, 'Game help'),
      h('p', { class: 'sg-lead' }, a.on ? 'GrowRoute watches the Growtopia window. When it sees one of these, it starts helping in a box over the game and beeps at each new step. You still press everything yourself.' : 'Noticing is off. Open one below to turn it on by hand.'),
      h('div', { class: 'hp-switch' }, h('b', null, a.on ? 'Noticing is on' : 'Noticing is off'), a.on && !a.game ? h('span', { class: 'note' }, 'Growtopia is not open') : null,
        h('button', { class: 'btn' + (a.on ? '' : ' main'), type: 'button', onclick: () => save({ no_auto: a.on }) }, a.on ? 'Turn off' : 'Turn on')),
      h('div', { class: 'hp-style' },
        h('span', null, 'Beep at each new step'), h('div', { class: 'seg small', role: 'group', 'aria-label': 'Beep at each new step' },
          h('button', { type: 'button', 'aria-pressed': String(!!a.sound), onclick: () => !a.sound && save({ no_sound: false }) }, 'On'),
          h('button', { type: 'button', 'aria-pressed': String(!a.sound), onclick: () => a.sound && save({ no_sound: true }) }, 'Off')),
        h('span', null, 'Box in the game'), h('div', { class: 'seg small', role: 'group', 'aria-label': 'Box size' },
          h('button', { type: 'button', 'aria-pressed': String(!a.big), onclick: () => a.big && save({ big_box: false }) }, 'Normal'),
          h('button', { type: 'button', 'aria-pressed': String(!!a.big), onclick: () => !a.big && save({ big_box: true }) }, 'Large'))),
      h('ul', { class: 'hp-rows' }, HELP.map(([k, title, sub]) => {
        const on = !ask.includes(k), st = STATE[states[k]] || '';
        return h('li', null,
          h('button', { class: 'hp-open', type: 'button', onclick: () => openHelp(k) }, h('b', null, title), h('span', null, sub)),
          st ? h('span', { class: 'hp-state' + (states[k] === 'helping' ? ' live' : '') }, st) : h('span'),
          a.on ? h('div', { class: 'seg small', role: 'group', 'aria-label': title + ': ask first or help at once' },
            h('button', { type: 'button', 'aria-pressed': String(!on), onclick: () => on && save({ ask: [...ask, k] }) }, 'Ask first'),
            h('button', { type: 'button', 'aria-pressed': String(on), onclick: () => !on && save({ ask: ask.filter((x) => x !== k) }) }, 'Help at once')) : h('span'));
      })),
      h('p', { class: 'note' }, 'It only looks at the game while Growtopia is in front, and pictures are not saved. With Ask first, the box asks Help, Always or Not now; Not now keeps that helper quiet until its screen has been gone for a minute.'));
    helpTimer = setTimeout(() => { if (!$('help').hidden && $('hp-one').hidden) openHelp(''); }, 2000);
  }
  $('hp-back').addEventListener('click', () => openHelp(''));

  const SHOW = {
    profit() {
      const v = kept.profit = kept.profit || { trees: 100, budget: '', hours: '168' };
      const out = h('div', { 'aria-live': 'polite' });
      let seq = 0;
      const load = async () => {
        const mine = ++seq, trees = Number(v.trees);
        if (!(trees >= 1 && trees <= 10000) || Number(v.budget) < 0) return;
        const list = await toolGet('profit?trees=' + Math.round(trees) + '&budget=' + Math.round(Number(v.budget) || 0) + '&hours=' + v.hours);
        if (!list || mine !== seq) return;
        out.replaceChildren(list.length ? h('ol', { class: 'tl-rows' }, list.map((p) => h('li', null, tile(p.icon, p.name),
          h('div', null, h('b', null, itemLink(p.name)), h('span', null, p.how), h('span', { class: 'note' }, 'Costs ' + wl(p.cost) + ' · about ' + num(p.blocks) + ' to sell · grows ' + dur(p.grow) + ' · ' + p.sellers + ' people sell it')),
          h('strong', { class: 'gain' }, '+' + wl(p.profit))))) : h('p', { class: 'note' }, S.status && !S.status.prices_at ? 'Prices are still loading.' : 'Nothing pays with these limits. Allow a longer wait or a higher budget.'));
      };
      let wait;
      const soon = () => { clearTimeout(wait); wait = setTimeout(load, 300); };
      body(lead('Profit finder', 'Buy the seeds, grow the trees, sell the harvest. It counts on selling 20% under the asking price.'),
        h('div', { class: 'tl-form' },
          field('Trees', numberBox(v.trees, { max: '10000', oninput: (e) => { v.trees = e.target.value; soon(); } })),
          field('Most to spend, in WL', numberBox(v.budget, { placeholder: 'No limit', required: false, oninput: (e) => { v.budget = e.target.value; soon(); } })),
          field('Longest wait', choice([['1', '1 hour'], ['24', '1 day'], ['72', '3 days'], ['168', '1 week'], ['720', '30 days'], ['0', 'Any']], v.hours, (x) => { v.hours = x; load(); }))),
        out, h('p', { class: 'note' }, 'Harvests are averages, and prices come from trade ads. Sell a few first to see if people really buy. Clothes are left out.'));
      load();
    },

    trade() {
      const sides = kept.trade = kept.trade || [[], []];
      const out = h('p', { class: 'verdict', role: 'status' });
      const boxes = [0, 1].map((s) => {
        const list = h('ul', { class: 'tl-rows' }), sum = h('p', { class: 'tl-sum' });
        const p = picker(s ? 'Add what you get' : 'Add what you give', (name, input) => {
          const old = sides[s].find((x) => x.name === name);
          if (old) old.qty++; else sides[s].push({ name, qty: 1 });
          input.value = ''; load();
        });
        return { s, list, sum, el: h('section', null, h('h2', null, s ? 'You get' : 'You give'), p.box, list, sum) };
      });
      let seq = 0;
      async function load(only) {
        const mine = ++seq;
        const ask = (s) => api('worth', { items: sides[s].map((x) => ({ name: x.name, qty: Math.min(1e6, Math.max(1, Math.round(Number(x.qty)) || 1)) })) });
        let both;
        try { both = await Promise.all([ask(0), ask(1)]); } catch (e) { toast(e.message); return; }
        if (mine !== seq) return;
        boxes.forEach((b, s) => {
          b.sum.textContent = sides[s].length ? 'Together ' + (both[s].total ? wl(both[s].total) : '0 WL') + (both[s].unknown ? ' + ' + plural(both[s].unknown, 'item') + ' without a price' : '') : 'Nothing yet';
          if (only) { [...b.list.children].forEach((li, i) => { li.lastChild.previousSibling.textContent = isNum(both[s].lines[i].unit) ? wl(both[s].lines[i].total) : 'No price'; }); return; }
          b.list.replaceChildren(...both[s].lines.map((l, i) => h('li', null, tile(l.icon, l.name),
            h('div', null, h('b', null, l.name), h('span', { class: 'note' }, (isNum(l.unit) ? each(l.unit) : 'Not in recent ads') + (l.rough ? ' · rough price' : ''))),
            numberBox(l.qty, { 'aria-label': 'How many ' + l.name, oninput: (e) => { sides[s][i].qty = e.target.value; load(true); } }),
            h('strong', null, isNum(l.unit) ? wl(l.total) : 'No price'),
            removeBtn(l.name, () => { sides[s].splice(i, 1); load(); }))));
        });
        const [give, get] = both.map((x) => x.total), diff = get - give, most = Math.max(give, get);
        const empty = !sides[0].length || !sides[1].length, unknown = both[0].unknown + both[1].unknown;
        out.className = 'verdict' + (empty || unknown ? '' : Math.abs(diff) <= most * 0.1 ? ' ok' : diff > 0 ? ' good' : ' bad');
        out.textContent = empty ? 'Add something to both sides.' : unknown ? 'I can’t judge this: ' + plural(unknown, 'item') + ' without a price.'
          : Math.abs(diff) <= most * 0.1 ? 'About fair' + (Math.abs(diff) >= 0.5 ? ', ' + wl(Math.abs(diff)) + (diff > 0 ? ' in your favour.' : ' against you.') : '.')
            : diff > 0 ? 'Good for you by ' + wl(diff) + '. If it looks too good, check the items twice.' : 'You lose ' + wl(-diff) + '.';
      }
      body(lead('Trade check', 'Add what both sides put in. Locks count too: add World Lock, Diamond Lock or Blue Gem Lock.'), out, h('div', { class: 'tl-two' }, boxes.map((b) => b.el)),
        btn('Clear both', () => { sides[0].length = sides[1].length = 0; load(); }),
        h('p', { class: 'note' }, 'Prices are what sellers ask in trade ads. Read the items in the game’s trade window again before you accept: scammers swap look-alikes at the last moment.'));
      load();
    },

    async alerts() {
      const v = kept.alerts = kept.alerts || { name: '', wl: '', below: 'below' };
      const now = h('p', { class: 'note' }), list = h('ul', { class: 'tl-rows' });
      const price = numberBox(v.wl, { min: '0.001', step: 'any', oninput: (e) => { v.wl = e.target.value; } });
      const look = async (name) => { const r = await toolGet('item?qty=1&name=' + encodeURIComponent(name)); if (r && v.name === name) now.textContent = r.market ? 'It is ' + nice(r.market.price_text) + ' now.' : 'There is no price for it now. You get a message when one appears.'; };
      const p = picker('Which item?', (name) => { v.name = name; look(name); price.focus(); }, v.name);
      p.input.addEventListener('input', () => { v.name = p.input.value; now.textContent = ''; });
      const draw = (t) => { showReady(countReady(t)); list.replaceChildren(...t.alerts.map((a) => h('li', { class: a.told ? 'ready' : '' }, tile(a.icon, a.name),
        h('div', null, h('b', null, itemLink(a.name)), h('span', { class: 'note' }, (a.below ? 'At or under ' : 'At or over ') + each(a.wl) + ' · now ' + (isNum(a.now) ? each(a.now) : 'no price'))),
        a.told && h('strong', { class: 'gain' }, 'Reached'),
        removeBtn(a.name, async () => { const r = await toolChange({ do: 'unalert', id: a.id }); if (r) draw(r); })))); };
      body(lead('Price alerts', 'Choose an item and a price. When it gets there, a message shows here and over the game.'),
        h('form', { class: 'tl-form', onsubmit: async (e) => {
          e.preventDefault();
          const r = await toolChange({ do: 'alert', name: v.name, wl: Number(v.wl), below: v.below === 'below' });
          if (r) { v.name = v.wl = p.input.value = price.value = now.textContent = ''; draw(r); p.input.focus(); }
        } }, field('Item', p.box, 'wide'), field('Tell me when it is', choice([['below', 'at or under'], ['above', 'at or over']], v.below, (x) => { v.below = x; })), field('WL for one', price), h('button', { class: 'btn find main', type: 'submit' }, 'Add')),
        now, list, h('p', { class: 'note' }, 'For 200 for 1 WL, type 0.005. Prices update by themselves while GrowRoute is open.'));
      p.input.focus();
      again(draw, 15000);
    },

    async timers() {
      const own = h('input', { type: 'text', maxlength: '40', placeholder: 'What is it for?', 'aria-label': 'What is it for?' });
      const hours = numberBox(1, { min: '0', max: '1440', 'aria-label': 'Hours' }), mins = numberBox(0, { min: '0', max: '59', 'aria-label': 'Minutes' });
      const list = h('ul', { class: 'tl-rows' }), prov = h('div', { class: 'chips' });
      let last = '';
      const draw = (t) => {
        clockGap = Date.parse(t.now) - Date.now();
        showReady(countReady(t));
        const key = JSON.stringify([t.timers, t.timers.map((x) => Date.parse(x.at) <= Date.parse(t.now))]);
        if (key !== last) {
          last = key;
          list.replaceChildren(...t.timers.map((x) => {
            const done = Date.parse(x.at) <= Date.parse(t.now);
            return h('li', { class: done ? 'ready' : '' }, tile(x.icon, x.label), h('div', null, h('b', null, x.label), h('span', { class: 'left', 'data-from': x.start, 'data-at': x.at }), !done && h('progress', { max: '1', value: '0', 'aria-label': x.label })),
              done && btn('Start again', async () => act({ do: 'again', id: x.id })), removeBtn(x.label, async () => act({ do: 'untimer', id: x.id })));
          }));
          if (!t.timers.length) list.replaceChildren(h('li', { class: 'note' }, 'No timers yet.'));
        }
        if (!prov.children.length) prov.replaceChildren(...t.providers.map((x) => btn(x.name + ', ' + dur(x.sec), async () => act({ do: 'provider', name: x.name }))));
        clocks();
      };
      const act = async (b) => { const r = await toolChange(b); if (r) draw(r); return r; };
      const p = picker('Which trees did you plant?', async (name, input) => { if (await act({ do: 'trees', name })) input.value = ''; });
      body(lead('Timers', 'Start one when you plant or collect. When it is ready, you hear a sound and a message shows over the game.'), list,
        h('h2', null, 'Trees'), p.box, h('h2', null, 'Providers'), prov, h('h2', null, 'Your own'),
        h('form', { class: 'tl-form', onsubmit: async (e) => { e.preventDefault(); if (await act({ do: 'timer', name: own.value, minutes: Number(hours.value) * 60 + Number(mins.value) })) own.value = ''; } },
          field('Name', own, 'wide'), field('Hours', hours), field('Minutes', mins), h('button', { class: 'btn', type: 'submit' }, 'Start')),
        h('p', { class: 'note' }, 'GrowRoute must be open to ring. If it was closed, it tells you when you open it. Growing times are worked out from rarity, so a few special trees can differ.'));
      again(draw, 1000);
    },

    farm() {
      const v = kept.farm = kept.farm || { name: '', trees: 200 };
      const out = h('div', { 'aria-live': 'polite' });
      let wait;
      const load = async () => {
        if (!v.name || !(v.trees >= 1)) return;
        const f = await toolGet('farm?name=' + encodeURIComponent(v.name) + '&qty=' + Math.round(v.trees));
        if (!f) { out.replaceChildren(); return; }
        const facts = [['Grows in', dur(f.grow)], ['Harvest', 'about ' + num(f.blocks) + ' ' + f.name], ['Seeds back', 'about ' + num(f.seeds) + ' if you break them all'],
          isNum(f.xp) && ['XP', 'about ' + num(f.xp) + ' for harvesting and breaking'], isNum(f.points) && ['Rarity points', num(f.points) + ' for planting or harvesting quests'],
          isNum(f.seed_cost) && ['Seeds cost', wl(f.seed_cost)], isNum(f.block_worth) && ['Harvest is worth', wl(f.block_worth) + ' at asking prices']].filter(Boolean);
        out.replaceChildren(h('dl', { class: 'tl-facts' }, facts.flatMap(([a, b]) => [h('dt', null, a), h('dd', null, b)])),
          btn('Planted them? Start a timer', async () => { if (await toolChange({ do: 'trees', name: f.name })) openTool('timers'); }, true));
      };
      const p = picker('Which tree?', (name) => { v.name = name; load(); }, v.name);
      body(lead('Farm planner', 'See what a round of trees gives before you plant it.'),
        h('div', { class: 'tl-form' }, field('Tree', p.box, 'wide'), field('How many trees', numberBox(v.trees, { max: '10000', oninput: (e) => { v.trees = Number(e.target.value); clearTimeout(wait); wait = setTimeout(load, 300); } }))), out);
      if (v.name) load(); else p.input.focus();
    },

    async crystals() {
      const have = kept.crystals = kept.crystals || [0, 0, 0, 0, 0];
      const r = await toolGet('crystals');
      if (!r || kit !== 'crystals') return;
      const COLOR = ['Red', 'Green', 'Blue', 'White', 'Black'];
      const chosen = h('div', { class: 'gems' }), out = h('ul', { class: 'tl-rows' }), title = h('p', { class: 'tl-sum', role: 'status' });
      const dots = (need) => h('span', { class: 'dots', role: 'img', 'aria-label': need.map((n, i) => n && n + ' ' + COLOR[i]).filter(Boolean).join(', ') }, need.flatMap((n, i) => Array.from({ length: n }, () => h('i', { class: 'g' + i }))));
      const draw = () => {
        const sum = have.reduce((a, b) => a + b, 0);
        chosen.replaceChildren(...COLOR.map((c, i) => h('div', null, h('button', { class: 'btn gem', type: 'button', disabled: sum >= 5, 'aria-label': 'Add a ' + c + ' Crystal', onclick: () => { have[i]++; draw(); } }, h('i', { class: 'g' + i }), c + (have[i] ? ' × ' + have[i] : '')))),
          btn('Clear', () => { have.fill(0); draw(); }));
        const fits = r.recipes.filter((x) => x.need.every((n, i) => n >= have[i]));
        const gain = (x) => (isNum(x.cost) && isNum(x.worth) ? x.worth - x.cost : -1e9);
        fits.sort((a, b) => gain(b) - gain(a));
        title.textContent = !sum ? 'Everything you can make, best profit first' : !fits.length ? 'These crystals make nothing. Take one off.' : sum === 5 ? 'This makes' : 'You can still make ' + plural(fits.length, 'thing');
        out.replaceChildren(...fits.map((x) => h('li', null, tile(x.icon, x.name), h('div', null, h('b', null, itemLink(x.name), x.gives > 1 ? ' × ' + x.gives : ''), dots(x.need),
          h('span', { class: 'note' }, (isNum(x.cost) ? 'Crystals ' + wl(x.cost) : 'No price for the crystals') + ' · ' + (isNum(x.worth) ? 'sells for ' + wl(x.worth) : 'no price to sell') + (x.rough ? ' · rough price' : ''))),
          gain(x) > 0 && h('strong', { class: 'gain' }, '+' + wl(gain(x))))));
      };
      body(lead('Crystals', 'Tap the crystals you have on the tile, in any order, to see what they can become.'), chosen, title, out,
        h('p', { class: 'note' }, 'List from the Growtopia Wiki. You also need blocks with the right chi around the crystals.'), btn('How to do the chi part', async () => { showTool('guides'); await openGuide('crystals'); }));
      draw();
    },

    async own() {
      const sum = h('p', { class: 'big' }), change = h('p', { class: 'note' }), list = h('ul', { class: 'tl-rows' });
      const qty = numberBox(1, { 'aria-label': 'How many' });
      let last = '';
      const draw = (t) => {
        const o = t.own;
        sum.textContent = o.total ? wl(o.total) : '0 WL';
        const before = o.days.length > 1 ? o.days[0] : null, d = before ? o.total - before.wl : 0;
        change.textContent = (o.unknown ? plural(o.unknown, 'item') + ' without a price. ' : '') + (before ? (Math.abs(d) < 0.5 ? 'The same as on ' : (d > 0 ? 'Up ' : 'Down ') + wl(Math.abs(d)) + ' since ') + before.day + '.' : '');
        const key = JSON.stringify(o.lines);
        if (key === last || list.contains(document.activeElement) && document.activeElement.tagName === 'INPUT') return;
        last = key;
        list.replaceChildren(...o.lines.map((l) => h('li', null, tile(l.icon, l.name), h('div', null, h('b', null, itemLink(l.name)), h('span', { class: 'note' }, (isNum(l.unit) ? each(l.unit) : 'Not in recent ads') + (l.rough ? ' · rough price' : ''))),
          numberBox(l.qty, { 'aria-label': 'How many ' + l.name, onchange: async (e) => { e.target.blur(); const r = await toolChange({ do: 'own', name: l.name, qty: Math.round(Number(e.target.value)) || 1 }); last = ''; if (r) draw(r); } }),
          h('strong', null, isNum(l.unit) ? wl(l.total) : 'No price'),
          removeBtn(l.name, async () => { const r = await toolChange({ do: 'own', name: l.name, qty: 0 }); if (r) draw(r); }))));
      };
      const p = picker('Add an item', async (name, input) => { const r = await toolChange({ do: 'own', name, qty: Math.round(Number(qty.value)) || 1 }); if (r) { input.value = ''; qty.value = 1; draw(r); } });
      body(lead('My stuff', 'Add your locks and items. The value follows the prices, and stays on this PC.'), sum, change,
        h('div', { class: 'tl-form' }, field('How many', qty), field('Item', p.box, 'wide')), list);
      again(draw, 15000);
    },

    locks() {
      const v = kept.locks = kept.locks || { bgl: '', dl: '', wl: '', price: '', per: 'wl', qty: '' };
      const all = h('p', { class: 'big' }), more = h('p', { class: 'note' }), cost = h('p', { class: 'big' });
      const draw = () => {
        const n = (Number(v.bgl) || 0) * 10000 + (Number(v.dl) || 0) * 100 + (Number(v.wl) || 0);
        all.textContent = n > 0 ? wl(n) : '0 WL';
        more.textContent = num(n) + ' WL = ' + num(n / 100) + ' DL = ' + num(n / 10000) + ' BGL';
        const q = Number(v.qty) || 0, p = Number(v.price) || 0;
        cost.textContent = q > 0 && p > 0 ? wl(Math.ceil((v.per === 'wl' ? q * p : q / p) - 1e-7)) : '0 WL';
      };
      const box = (k, label) => field(label, numberBox(v[k], { min: '0', max: '1000000000', step: 'any', required: false, placeholder: '0', oninput: (e) => { v[k] = e.target.value; draw(); } }));
      body(lead('Lock calculator', '100 World Locks make a Diamond Lock. 100 Diamond Locks make a Blue Gem Lock.'),
        h('div', { class: 'tl-form' }, box('bgl', 'BGL'), box('dl', 'DL'), box('wl', 'WL')), all, more,
        h('h2', null, 'What do I pay?'), h('div', { class: 'tl-form' }, box('qty', 'How many'), box('price', 'Price'), field('The price is', choice([['wl', 'WL for each'], ['per', 'items per WL']], v.per, (x) => { v.per = x; draw(); }))), cost);
      draw();
    },
  };

  const countReady = (t) => t.timers.filter((x) => Date.parse(x.at) <= Date.parse(t.now)).length + t.alerts.filter((a) => a.told).length;
  function clocks() {
    const now = Date.now() + clockGap;
    for (const el of document.querySelectorAll('#tl-body .left')) {
      const from = Date.parse(el.dataset.from), at = Date.parse(el.dataset.at), left = (at - now) / 1000;
      el.textContent = left <= 0 ? 'Ready' : (left < 60 ? Math.ceil(left) + ' s' : dur(left)) + ' left';
      const bar = el.parentNode.querySelector('progress');
      if (bar) bar.value = Math.min(1, Math.max(0, (now - from) / (at - from)));
    }
  }
  // Reads the lists now and then while a tool is open.
  async function again(draw, every) {
    const mine = kit;
    clearTimeout(kitTimer);
    if (!document.hidden && !$('more').hidden) {
      try { const t = await api('tools'); if (kit === mine) draw(t); } catch { /* the banner tells */ }
    }
    if (kit === mine) { clearTimeout(kitTimer); kitTimer = setTimeout(() => again(draw, every), every); }
  }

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
      showReady(st.ready);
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
    setJoin(!!s.auto_join);
    $('s-phone').value = s.phone || '';
    document.querySelectorAll('input[name=goal]').forEach((r) => { r.checked = r.value === (s.goal || 'balanced'); });
  }
  let saveTimer;
  const form = $('settings');
  form.addEventListener('submit', (e) => e.preventDefault());
  // Typing into the game is a macro, which its rules forbid, so it starts only after the player has read that.
  const setJoin = (type) => { form.querySelector(`input[name=join][value=${type ? 'type' : 'show'}]`).checked = true; };
  document.querySelector('input[name=join][value=type]').addEventListener('input', (e) => {
    if (S.settings && S.settings.auto_join) return;
    e.stopPropagation(); setJoin(false);
    $('risk').showModal();
  });
  $('risk-no').addEventListener('click', () => $('risk').close());
  $('risk-yes').addEventListener('click', async () => {
    $('risk').close();
    const next = Object.assign({}, S.settings, { auto_join: true });
    try { await api('settings', next); S.settings = next; setJoin(true); toast('On. Press a world to go there.'); } catch (e) { toast('Not saved: ' + e.message); }
  });
  form.addEventListener('input', () => {
    const theme = form.querySelector('input[name=theme]:checked');
    if (theme) document.documentElement.dataset.theme = theme.value;
    clearTimeout(saveTimer);
    if (!form.checkValidity()) { $('s-note').textContent = 'One of these numbers is outside its range.'; return; }
    $('s-note').textContent = '';
    saveTimer = setTimeout(async () => {
      const next = { blocks_per_seed: Number($('s-bps').value), min_saving_pct: Number($('s-pct').value), min_saving_wl: Number($('s-wl').value), theme: theme ? theme.value : 'dark',
        auto_join: form.querySelector('input[name=join]:checked').value === 'type', phone: $('s-phone').value.trim(),
        goal: (form.querySelector('input[name=goal]:checked') || { value: 'balanced' }).value };
      const old = S.settings;
      try {
        await api('settings', next);
        S.settings = Object.assign({}, old, next);
        $('s-note').textContent = 'Saved';
        if (S.want && (!old || ['blocks_per_seed', 'min_saving_pct', 'min_saving_wl', 'goal'].some((k) => old[k] !== next[k]))) loadItem();
      } catch (e) { $('s-note').textContent = 'Not saved: ' + e.message; }
    }, 300);
  });
  $('s-phone-new').addEventListener('click', () => {
    const b = new Uint8Array(12); crypto.getRandomValues(b);
    $('s-phone').value = 'growroute-' + Array.from(b, (x) => 'abcdefghijkmnpqrstuvwxyz23456789'[x % 32]).join('');
    form.dispatchEvent(new Event('input'));
  });
  $('s-phone-test').addEventListener('click', async () => {
    const v = $('s-phone').value.trim();
    if (!v) { $('s-note').textContent = 'Make or type a channel name first.'; return; }
    clearTimeout(saveTimer);
    try {
      await api('settings', Object.assign({}, S.settings, { phone: v }));
      S.settings = Object.assign({}, S.settings, { phone: v });
      $('s-note').textContent = 'Sending…';
      await api('phone', {});
      $('s-note').textContent = 'Sent. It should be on your phone in a few seconds.';
    } catch (e) { $('s-note').textContent = 'Not sent: ' + e.message; }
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
