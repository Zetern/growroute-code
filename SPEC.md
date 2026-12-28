# GrowRoute: small Windows app: "cheapest way to get any Growtopia item, right now"
Single .exe (Go, cross-compiled from Linux, no cgo). Go core runs an HTTP server on 127.0.0.1:random and shows it in a
native WebView2 window. Same server runs on Linux with `-serve :PORT` for tests. UI = plain HTML/CSS/JS embedded with go:embed (no CDN, no framework).
Layout: package main in root; `core/` (Go pkg: all logic + HTTP handlers); `data/` (generated JSON + builder); `ui/`; `fixtures/`.
Module name `growroute`. Dependencies ONLY from ./vendor_src via `replace` (golang.org is blocked here): 
golang.org/x/net => ./vendor_src/net, golang.org/x/sys => ./vendor_src/sys, github.com/jchv/go-webview2 => ./vendor_src/go-webview2, github.com/jchv/go-winloader => ./vendor_src/go-winloader.
Set GOFLAGS=-mod=mod GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local. Prefer the standard library where easy. Do NOT try to reach tradetopia/wiki from here: blocked. Use fixtures.

## Live sources (called by the app on the user's PC)
UA: `GrowRoute/1.0 (personal desktop price helper)`. Never use /api.php on the wiki (robots disallow). Never bypass 403/429: back off, keep cache, say so in status.
1. Prices: https://www.tradetopia.net/items?page=N (about 70 pages, 100 rows each; "Page 1 of 70" gives the count). Max 3 concurrent, ~150ms spacing, retry x2 with backoff.
   Row markup: see fixtures/tradetopia_rows.html. Price strings seen: `27.5 WL`, `2/WL` (items per WL => unit = 1/2 WL), `≈18.4/WL`, `≈130 WL`,
   `29 DL` + secondary `2,900 WL / item`, `380 DL` + `3 BGL + 80 DL` + `38,000 WL / item`, `20 BGL` + `2,000 DL` + `200,000 WL / item`. 
   Prefer the "WL / item" secondary when present. 1 DL=100 WL, 1 BGL=10,000 WL. title attr: `46 price entries · 46 posting accounts · 7 days` (window = 7 days | 30 days | all history). `<time datetime>` = last offer. Seeds are separate rows named "<Item> Seed".
   Prices are the median SELL ask. A page that fails => keep the older cached rows of it. Disk cache in %LOCALAPPDATA%/GrowRoute (os.UserCacheDir) written atomically; on start serve cache immediately, refresh in background if older than 30 min; auto refresh every 30 min while open.
   If a refresh parses < 60% of the previously known item count, treat it as a layout change: keep the cache and report an error.
2. Recipes: bundled data/recipes.json, plus refresh (at most once per day) from three normal wiki pages:
   https://growtopiawiki.com/w/Guide:Splice/Recipe_T1 , _T6 , _T11. Table rows: `<td>…<a title="Afro">Afro</a></td><td>Splicing <a>Bush</a> Seed + <a>Black Block</a> Seed.</td>`.
   Variants: `Splicing Magic Egg + Bricks Seed.` (Magic Egg itself is used, not a seed), missing final dot, `Seed +Checker Wallpaper Seed`, `Barrel + Seed Painting: Yerfdog Seed` (typo => Barrel Seed), trailing note `→ Requires Growch heart size 6.` Use the anchors, not the text, for the names. Row sprite `sprites/72.png` gives the item ID. Non-"Splicing" rows give an "obtain" text for base items (e.g. Dirt: "In a newly-created world.").
   Wiki recipes override bundled ones for the same result.
3. On demand for one opened item: wiki article https://growtopiawiki.com/w/<Name_with_underscores> (cache 7 days): `div.recipebox` elements (may be nested; an outer box such as "No Longer Available" or "During Mutant Kitchen" is a condition for the inner ones). See fixtures/wiki_boxes.html. Header th = type: Splicing / Combination / Growtopia Store / others (keep others as plain text). If the item has no known recipe but the article has a Splicing box, add that recipe (source "wiki article") and re-solve. Also `(Rarity: 35)` and grow time `b.timer` (12h 12m 5s).

## Game rules used by the solver
- Seed A + Seed B planted together = one tree of C. Harvest gives 1..max blocks (max 4 by default; else TreeFruitMaxDrop). Expected yield = (1+max)/2. (4 -> 2.5, 8 -> 4.5)
- Breaking placed blocks yields about 1 seed per 4 blocks (setting blocks_per_seed, default 4). Clothing cannot be placed, so it cannot be broken for seeds: a clothing seed can only be bought.
- Planting one seed of X gives a tree of X too.
- Grow time seconds = rarity^3 + 30*rarity.
- "Magic Egg" is an ingredient as an item, not a seed.
Need(block X, n) = cheapest of: BUY n; PLANT: trees=ceil(n/yield) seeds of X, *bought on the market only*; SPLICE: trees seeds of A + trees seeds of B (each solved recursively).
Need(seed X, n) = cheapest of: BUY n; BREAK bought blocks: ceil(n*bps) blocks of X; SPLICE: trees=ceil(n*bps/yield), seeds of A and B recursively, then break the harvest (not for clothing).
Recursion guards: ingredient already on the current path => market only (data has a few loops). Memo by (item,kind,n). Depth <=20. All expected values, clearly labelled as estimates.
Money: you cannot pay fractions of a World Lock, so after a plan is chosen, merge equal shopping lines and round each line up to whole WL (total_wl); keep total_exact_wl also. During the search use the rounded cost of a line (ceil) as the cost, then recompute after merging. Compare routes by total_wl then total_exact_wl then fewer splices.
Free: base items with obtain text "In a newly-created world." and no price cost 0 with note "free: break it in any new world". A leaf with neither price nor recipe => route is incomplete: list it in missing[], never recommend it.
Confidence of a price: high = window 7 days and >=8 accounts; medium = 7 days with fewer, or 30 days with >=5; low = everything else, or last offer >30 days old. Route confidence = lowest of its shopping lines.
Recommendation: cheapest complete route, but recommend plain BUY if the saving is < min_saving_pct (15) or < min_saving_wl (1) , and prefer BUY if the winning route is low-confidence while BUY is not and savings < 40%. Give the reason in one plain sentence.

## HTTP API (all JSON; header `X-Token` must match the token the server put in index.html as <meta name="token" content="…">; also check Host is 127.0.0.1/localhost)
GET /api/status -> {phase:"loading"|"ready"|"error", message, refreshing:bool, pages_done, pages_total, priced_items, prices_at (RFC3339|null), recipes_count, recipes_at, version}
POST /api/refresh -> starts a price refresh (ignored if the last one was < 2 min ago -> {started:false, reason})
GET /api/search?q=&limit=40 -> [{name, base, kind:"item"|"seed", icon, unit_wl|null, price_text, has_recipe}]  rank: exact, prefix, word-prefix, substring, small-typo fuzzy; then listings desc. Case- and punctuation-insensitive. Empty q => popular items (most listings).
GET /api/item?name=&qty=1 -> Item (below). 404 {error}
GET /api/live?name=&qty= -> fetches that item's wiki article (3) and returns {item: Item, extra:[{type, text, condition|null, gems|null, combine:[{name,qty}]|null, yields|null}]}; combine recipes also get total_wl from market when all ingredients are priced.
GET /api/settings, POST /api/settings {blocks_per_seed:4, min_saving_pct:15, min_saving_wl:1, theme:"dark"|"light"}
POST /api/open {url} -> opens an https://www.tradetopia.net/ or https://growtopiawiki.com/ link in the default browser (only those two hosts).
Item = {name, base, kind, id, icon, rarity|null, grow_seconds|null, qty, market:{unit_wl, price_text, stack_wl(200x, ceil), window, accounts, entries, listings, last_offer, confidence, url}|null,
 recommended:int|-1, verdict:{headline, reason}, routes:[Route], recipe:{a,b,a_is_seed,b_is_seed,note,source:"wiki"|"older data"|"wiki article"}|null,
 used_in:[{name,partner,icon}], obtain:string|null, wiki_url}
Route = {id:"buy"|"plant"|"break"|"splice_simple"|"splice_deep", title, total_wl, total_exact_wl, unit_wl, saving_wl, saving_pct (vs buy, null if no buy), splices, trees, grow_seconds (longest chain), confidence,
 shopping:[{name, icon, qty, unit_wl|null, price_text, total_wl, confidence, url, note}], steps:[{action:"buy"|"splice"|"plant"|"harvest"|"break", text, icon, seconds|null}], tree:Node, missing:[name], warnings:[text]}
Node = {name, kind, icon, qty, method:"buy"|"splice"|"plant"|"break"|"free"|"missing", unit_wl|null, total_wl|null, children:[Node]}
 splice_simple = splice once, BUY both seeds. splice_deep = the fully optimised splice route; omit if identical to splice_simple. Routes sorted with incomplete ones last, else by total.
icon = "https://cdn.growtopiawiki.com/sprites/<id>.png" (seed = item id + 1) or "" if the ID is unknown.
price_text: shown the way players write it: unit<1 => "8/WL"; <100 "27.5 WL"; >=100 "32.5 DL"; >=10000 "3.8 BGL".

## data/ files
data/recipes.json: [{"result","a","b","a_is_seed":true,"b_is_seed":true,"note":"","source":"wiki"|"older data"}]
data/items.json: [{"name","id"|null,"rarity"|null,"clothing":bool,"max_drop":4,"obtain":""}]  one row per BASE item (no "… Seed" rows)
