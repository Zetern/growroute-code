package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

const pages = 70

// fakeSite imitates both sites. Every price page has 10 items.
type fakeSite struct {
	*httptest.Server
	unit      atomic.Int64 // WL price of everything
	failPage  atomic.Int64
	layout    atomic.Bool // changed layout
	blocked   atomic.Bool
	hits      atomic.Int64
	inFlight  atomic.Int64
	most      atomic.Int64
	wikiHits  atomic.Int64
	wikiBlock atomic.Bool
	agent     atomic.Value
}

func newFakeSite(t *testing.T) *fakeSite {
	f := &fakeSite{}
	f.unit.Store(5)
	mux := http.NewServeMux()
	mux.HandleFunc("/items", func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		f.agent.Store(r.UserAgent())
		if n := f.inFlight.Add(1); n > f.most.Load() {
			f.most.Store(n)
		}
		defer f.inFlight.Add(-1)
		var p int
		fmt.Sscan(r.URL.Query().Get("page"), &p)
		if f.blocked.Load() {
			w.WriteHeader(429)
			return
		}
		if int64(p) == f.failPage.Load() {
			w.WriteHeader(500)
			return
		}
		fmt.Fprintf(w, "<nav><span>Page %d of %d</span></nav>", p, pages)
		class := "quote-row"
		if f.layout.Load() && p > 1 {
			class = "new-row"
		}
		for i := range 10 {
			fmt.Fprintf(w, `<a class="%s" href="/items/item-%d-%d"><span class="q-name">Item %d %d</span><span class="q-shouts">1,%03d</span><span class="q-price" title="9 price entries · 9 posting accounts · 7 days"><span class="price-amount">%d WL</span></span><time datetime="%s"></time></a>`,
				class, p, i, p, i, p, f.unit.Load(), time.Now().UTC().Format(time.RFC3339))
		}
		if p == 1 {
			for _, row := range [][2]string{{"Cactus Seed", "8/WL"}, {"Plumbing Seed", "2/WL"}, {"Cyclopean Visor", "2 WL"}, {"Checkpoint", "4/WL"}, {"Portcullis", "4/WL"}} {
				fmt.Fprintf(w, `<a class="%s" href="/items/x"><span class="q-name">%s</span><span class="q-price" title="9 price entries · 9 posting accounts · 7 days"><span class="price-amount">%s</span></span></a>`, class, row[0], row[1])
			}
		}
	})
	guide, _ := os.ReadFile("../fixtures/wiki_recipe_guide.html")
	boxes, _ := os.ReadFile("../fixtures/wiki_boxes.html")
	mux.HandleFunc("/w/", func(w http.ResponseWriter, r *http.Request) {
		f.wikiHits.Add(1)
		if f.wikiBlock.Load() {
			w.WriteHeader(403)
			return
		}
		name := strings.ReplaceAll(strings.TrimPrefix(r.URL.Path, "/w/"), "_", " ")
		if strings.HasPrefix(name, "Guide:") {
			w.Write(guide)
			return
		}
		for _, part := range strings.Split(string(boxes), "<!-- =====") {
			if strings.Contains(part, `data-article="`+name+`"`) {
				_, body, _ := strings.Cut(part, "-->")
				w.Write([]byte(body))
				return
			}
		}
		http.NotFound(w, r)
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

var testData = fstest.MapFS{
	"items.json": {Data: []byte(`[{"name":"Acid","id":726,"rarity":35,"clothing":false,"max_drop":4,"obtain":""},
		{"name":"Acid Pants","id":null,"rarity":null,"clothing":true,"max_drop":4,"obtain":""},
		{"name":"Cactus","id":330,"rarity":13,"clothing":false,"max_drop":4,"obtain":""},
		{"name":"Laser Grid","id":1000,"rarity":null,"clothing":false,"max_drop":4,"obtain":""},
		{"name":"World Lock","id":242,"rarity":null,"clothing":false,"max_drop":4,"obtain":""}]`)},
	"recipes.json": {Data: []byte(`[{"result":"Cactus","a":"Item 1 1","b":"Item 1 2","a_is_seed":true,"b_is_seed":true,"note":"","source":"wiki"}]`)},
}

func newTestApp(t *testing.T, f *fakeSite, dir string, change ...func(*Config)) *App {
	t.Helper()
	cfg := Config{DataFS: testData, UIFS: fstest.MapFS{"index.html": {Data: []byte(`<meta name="token" content="__TOKEN__">`)}, "app.js": {Data: []byte("1")}},
		CacheDir: dir, Token: "secret", Version: "test"}
	if f != nil {
		cfg.PriceBase, cfg.WikiBase = f.URL, f.URL
	}
	for _, c := range change {
		c(&cfg)
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a.fetch.spacing, a.fetch.backoff = 0, time.Millisecond
	return a
}

func call(t *testing.T, a *App, method, path, body string, out any) int {
	t.Helper()
	r := httptest.NewRequest(method, "http://127.0.0.1:5000"+path, strings.NewReader(body))
	r.Header.Set("X-Token", "secret")
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatalf("%s: %v in %s", path, err, w.Body)
		}
	}
	return w.Code
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 1000 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out: ", what)
}

func start(t *testing.T, a *App) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	a.Start(ctx)
}

func idle(a *App) func() bool {
	return func() bool { s := a.status(); return !s.Refreshing && s.Phase != "loading" }
}

// refresh runs one refresh to its end, whatever the time since the last one.
func refresh(t *testing.T, a *App) Status {
	t.Helper()
	a.refreshPrices(context.Background(), a.book)
	return a.status()
}

func TestRefreshLifecycle(t *testing.T) {
	f, dir := newFakeSite(t), t.TempDir()
	a := newTestApp(t, f, dir)
	if s := a.status(); s.Phase != "loading" || s.PricesAt != nil {
		t.Errorf("%+v", s)
	}
	start(t, a)
	waitFor(t, "first load", idle(a))
	s := a.status()
	if s.Phase != "ready" || s.PricedItems != 705 || s.PagesDone != 70 || s.PagesTotal != 70 || s.PricesAt == nil || s.Message != "" {
		t.Errorf("%+v", s)
	}
	waitFor(t, "recipes", func() bool { return a.status().RecipesAt != nil && f.wikiHits.Load() >= 3 })
	if f.most.Load() > 3 {
		t.Errorf("%d requests at once", f.most.Load())
	}
	if f.agent.Load() != userAgent {
		t.Error(f.agent.Load())
	}
	var res struct {
		Started bool
		Reason  string
	}
	if call(t, a, "POST", "/api/refresh", "", &res); res.Started || res.Reason == "" {
		t.Errorf("%+v", res)
	}

	unit := func(name string) float64 {
		var it Item
		if code := call(t, a, "GET", "/api/item?name="+strings.ReplaceAll(name, " ", "+"), "", &it); code != 200 || it.Market == nil {
			t.Fatalf("%s: %d %+v", name, code, it)
		}
		return it.Market.UnitWL
	}
	// One page fails: its rows keep their old price, the others are new.
	f.unit.Store(6)
	f.failPage.Store(7)
	before := f.hits.Load()
	s = refresh(t, a)
	if s.Phase != "ready" || !strings.Contains(s.Message, "1 of 70") || s.PricedItems != 705 {
		t.Errorf("%+v", s)
	}
	if got := f.hits.Load() - before; got != 72 {
		t.Errorf("%d requests, want 70 and 2 retries", got)
	}
	if unit("Item 7 3") != 5 || unit("Item 8 3") != 6 {
		t.Error("prices after a failed page")
	}
	// The layout changes: everything is kept and the user is told.
	f.failPage.Store(0)
	f.unit.Store(9)
	f.layout.Store(true)
	s = refresh(t, a)
	if s.Phase != "ready" || !strings.Contains(s.Message, "layout") || s.PricedItems != 705 || unit("Item 8 3") != 6 {
		t.Errorf("%+v", s)
	}
	f.layout.Store(false)
	// Being blocked stops at once and pauses.
	f.blocked.Store(true)
	before = f.hits.Load()
	s = refresh(t, a)
	if !strings.Contains(s.Message, "429") || f.hits.Load()-before != 1 || unit("Item 8 3") != 6 {
		t.Errorf("%+v, %d requests", s, f.hits.Load()-before)
	}
	if reason := a.startRefresh(true); !strings.Contains(reason, "slow down") {
		t.Error(reason)
	}

	// A new start shows the saved prices at once, without the network.
	b := newTestApp(t, nil, dir, func(c *Config) { c.Offline = true })
	if s := b.status(); s.Phase != "ready" || s.PricedItems != 705 || s.RecipesAt == nil || !strings.Contains(s.Message, "Offline") {
		t.Errorf("%+v", s)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) > 0 {
		t.Error(left)
	}
	// A damaged cache is ignored.
	os.WriteFile(filepath.Join(dir, "prices.json"), []byte(`{"version":1,"pages":`), 0o644)
	if s := newTestApp(t, nil, dir, func(c *Config) { c.Offline = true }).status(); s.Phase != "error" || s.PricedItems != 0 {
		t.Errorf("%+v", s)
	}
}

func TestFirstLoadFails(t *testing.T) {
	f := newFakeSite(t)
	f.failPage.Store(1)
	a := newTestApp(t, f, "")
	start(t, a)
	waitFor(t, "failure", func() bool { return a.status().Phase == "error" })
	if s := a.status(); !strings.Contains(s.Message, "Could not get prices") {
		t.Errorf("%+v", s)
	}
}

func TestAccess(t *testing.T) {
	a := newTestApp(t, nil, "")
	try := func(host, path, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "http://"+host+path, nil)
		if token != "" {
			r.Header.Set("X-Token", token)
		}
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		return w
	}
	for _, c := range []struct {
		host, path, token string
		want              int
	}{
		{"127.0.0.1:99", "/api/status", "secret", 200}, {"localhost:99", "/api/status", "secret", 200},
		{"127.0.0.1:99", "/api/status", "", 403}, {"127.0.0.1:99", "/api/status", "wrong", 403},
		{"evil.example:99", "/api/status", "secret", 403}, {"evil.example", "/", "", 403},
		{"127.0.0.1:99", "/", "", 200}, {"127.0.0.1:99", "/app.js", "", 200}, {"127.0.0.1:99", "/api/nothing", "secret", 404},
		{"127.0.0.1:99", "/nothing.js", "", 404},
	} {
		if w := try(c.host, c.path, c.token); w.Code != c.want {
			t.Errorf("%+v: %d", c, w.Code)
		}
	}
	if body := try("localhost", "/", "").Body.String(); body != `<meta name="token" content="secret">` {
		t.Error(body)
	}
	if ct := try("localhost", "/app.js", "").Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Error(ct)
	}
	if b := newTestApp(t, nil, "", func(c *Config) { c.Token = "" }); len(b.Token()) != 48 {
		t.Error(b.Token())
	}
}

func TestSearchAndItemAPI(t *testing.T) {
	f := newFakeSite(t)
	a := newTestApp(t, f, "")
	refresh(t, a)
	names := func(q string) (out []string) {
		var hits []SearchHit
		call(t, a, "GET", "/api/search?"+q, "", &hits)
		for _, h := range hits {
			out = append(out, h.Name)
		}
		return
	}
	if got := names("q=ACID"); len(got) < 2 || got[0] != "Acid" || got[1] != "Acid Pants" {
		t.Error(got)
	}
	if got := names("q=cyclopaen+visor"); len(got) == 0 || got[0] != "Cyclopean Visor" {
		t.Error(got)
	}
	if got := names("q=grid"); len(got) == 0 || got[0] != "Laser Grid" {
		t.Error(got)
	}
	if got := names("q=&limit=3"); len(got) != 3 || !strings.HasPrefix(got[0], "Item 70") {
		t.Error(got)
	}
	if got := names("q=zzzzqqqq"); len(got) != 0 {
		t.Error(got)
	}
	var e struct{ Error string }
	if code := call(t, a, "GET", "/api/item?name=Nope", "", &e); code != 404 || e.Error == "" {
		t.Error(code, e)
	}
	for _, q := range []string{"0", "-1", "x", "1.5", "99999999"} {
		if code := call(t, a, "GET", "/api/item?name=Acid&qty="+q, "", &e); code != 400 {
			t.Error(q, code)
		}
	}
	var seed Item
	call(t, a, "GET", "/api/item?name=cactus+seed&qty=8", "", &seed)
	if seed.Name != "Cactus Seed" || seed.Base != "Cactus" || seed.Kind != "seed" || *seed.ID != 331 || seed.Market.PriceText != "8/WL" || seed.Market.StackWL != 25 || seed.Verdict.Headline != "Buy it for 1 WL" {
		t.Errorf("%+v", seed)
	}
}

func TestLive(t *testing.T) {
	f, dir := newFakeSite(t), t.TempDir()
	a := newTestApp(t, f, dir)
	refresh(t, a)
	type live struct {
		Item  Item
		Extra []Extra
		Error string
	}
	var it Item
	if call(t, a, "GET", "/api/item?name=Acid", "", &it); it.Recipe != nil || it.Recommended != -1 {
		t.Errorf("%+v", it)
	}
	// The article brings the recipe: 4 trees, 0.5 -> 1 WL and 2 WL.
	var l live
	if call(t, a, "GET", "/api/live?name=Acid&qty=10", "", &l); l.Item.Recipe == nil || l.Item.Recipe.Source != "wiki article" || l.Item.Routes[0].TotalWL != 3 || len(l.Extra) != 0 {
		t.Errorf("%+v", l)
	}
	before := f.wikiHits.Load()
	call(t, a, "GET", "/api/live?name=Acid&qty=10", "", &l)
	if f.wikiHits.Load() != before {
		t.Error("the article was fetched twice")
	}
	// 10 visors x 2 + 0.25 -> 1 + 0.25 -> 1.
	l = live{}
	if call(t, a, "GET", "/api/live?name=Laser+Grid", "", &l); len(l.Extra) != 1 || l.Extra[0].TotalWL == nil || *l.Extra[0].TotalWL != 22 || *l.Extra[0].Yields != 1 || l.Extra[0].Condition != nil {
		t.Errorf("%+v", l)
	}
	l = live{}
	if call(t, a, "GET", "/api/live?name=World+Lock", "", &l); len(l.Extra) != 1 || *l.Extra[0].Gems != 2000 || l.Item.Market == nil {
		t.Errorf("%+v", l)
	}
	// An item without an article is fine.
	l = live{}
	if code := call(t, a, "GET", "/api/live?name=Cactus", "", &l); code != 200 || l.Error != "" || len(l.Extra) != 0 {
		t.Errorf("%d %+v", code, l)
	}
	// Blocked: say so, and do not ask again.
	f.wikiBlock.Store(true)
	call(t, a, "GET", "/api/live?name=Checkpoint", "", &l)
	before = f.wikiHits.Load()
	l = live{}
	call(t, a, "GET", "/api/live?name=Portcullis", "", &l)
	if l.Error == "" || f.wikiHits.Load() != before {
		t.Errorf("%+v", l)
	}
	// The recipe survives a restart.
	b := newTestApp(t, nil, dir, func(c *Config) { c.Offline = true })
	if call(t, b, "GET", "/api/item?name=Acid", "", &it); it.Recipe == nil {
		t.Error("article cache")
	}
}

func TestSettingsAndOpen(t *testing.T) {
	dir := t.TempDir()
	var opened []string
	a := newTestApp(t, nil, dir, func(c *Config) { c.OpenURL = func(u string) error { opened = append(opened, u); return nil } })
	var set Settings
	if call(t, a, "GET", "/api/settings", "", &set); !reflect.DeepEqual(set, defaultSettings()) {
		t.Error(set)
	}
	if code := call(t, a, "POST", "/api/settings", `{"blocks_per_seed":5,"theme":"light"}`, &set); code != 200 || set.BlocksPerSeed != 5 || set.MinSavingPct != 15 {
		t.Error(code, set)
	}
	for _, bad := range []string{`{"blocks_per_seed":0}`, `{"theme":"pink"}`, `{"min_saving_pct":-1}`, `nope`} {
		if code := call(t, a, "POST", "/api/settings", bad, nil); code != 400 {
			t.Error(bad, code)
		}
	}
	if b := newTestApp(t, nil, dir); b.currentSettings().BlocksPerSeed != 5 {
		t.Error("settings were not saved")
	}
	for link, want := range map[string]int{
		"https://www.tradetopia.net/items/acid": 200, "https://growtopiawiki.com/w/Acid": 200,
		"http://growtopiawiki.com/w/Acid": 400, "https://evil.example/": 400, "https://growtopiawiki.com.evil.example/": 400,
		"https://growtopiawiki.com@evil.example/": 400, "https://x@growtopiawiki.com/": 400, "file:///c:/x.exe": 400, "": 400,
	} {
		if code := call(t, a, "POST", "/api/open", `{"url":"`+link+`"}`, nil); code != want {
			t.Error(link, code)
		}
	}
	if len(opened) != 2 {
		t.Error(opened)
	}
}
