package core

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxQty = 1_000_000

func init() {
	// Windows takes these from the registry, where they are sometimes wrong.
	for ext, t := range map[string]string{".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
		".html": "text/html; charset=utf-8", ".svg": "image/svg+xml", ".json": "application/json", ".woff2": "font/woff2"} {
		_ = mime.AddExtensionType(ext, t)
	}
}

// Market is the current offer price of an item.
type Market struct {
	UnitWL     float64    `json:"unit_wl"`
	PriceText  string     `json:"price_text"`
	StackWL    int64      `json:"stack_wl"`
	Window     string     `json:"window"`
	Accounts   int        `json:"accounts"`
	Entries    int        `json:"entries"`
	Listings   int        `json:"listings"`
	LastOffer  *time.Time `json:"last_offer"`
	Confidence string     `json:"confidence"`
	URL        string     `json:"url"`
}

// RecipeInfo is the splicing recipe of an item; A and B are item names without "Seed".
type RecipeInfo struct {
	A       string `json:"a"`
	B       string `json:"b"`
	AIsSeed bool   `json:"a_is_seed"`
	BIsSeed bool   `json:"b_is_seed"`
	Note    string `json:"note"`
	Source  string `json:"source"`
}

// Use is a recipe the item is an ingredient of.
type Use struct {
	Name    string `json:"name"`
	Partner string `json:"partner"`
	Icon    string `json:"icon"`
}

// Item is the full answer for one item.
type Item struct {
	Name        string      `json:"name"`
	Base        string      `json:"base"`
	Kind        string      `json:"kind"`
	ID          *int        `json:"id"`
	Icon        string      `json:"icon"`
	Rarity      *int        `json:"rarity"`
	GrowSeconds *int64      `json:"grow_seconds"`
	Qty         int64       `json:"qty"`
	Market      *Market     `json:"market"`
	Recommended int         `json:"recommended"`
	Verdict     Verdict     `json:"verdict"`
	Routes      []*Route    `json:"routes"`
	Recipe      *RecipeInfo `json:"recipe"`
	UsedIn      []Use       `json:"used_in"`
	Obtain      *string     `json:"obtain"`
	WikiURL     string      `json:"wiki_url"`
}

// Extra is another way to get the item, from its wiki article.
type Extra struct {
	Type      string       `json:"type"`
	Text      string       `json:"text"`
	Condition *string      `json:"condition"`
	Gems      *int         `json:"gems"`
	Combine   []Ingredient `json:"combine"`
	Yields    *int         `json:"yields"`
	TotalWL   *int64       `json:"total_wl"`
}

func (a *App) currentSettings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings
}

func (a *App) item(st *state, i int, k kind, qty int64) *Item {
	it := &st.items[i]
	out := &Item{Name: st.fullName(i, k), Base: it.name, Kind: k.String(), Icon: st.icon(i, k), Qty: qty,
		UsedIn: []Use{}, WikiURL: defaultWikiBase + wikiPath(it.name)}
	if it.id >= 0 {
		out.ID = ptr(it.id + int(k))
	}
	if it.rarity > 0 {
		out.Rarity = ptr(it.rarity)
	}
	if it.grow > 0 {
		out.GrowSeconds = ptr(it.grow)
	}
	if it.obtain != "" {
		out.Obtain = ptr(it.obtain)
	}
	if p := st.prices[i][k]; p != nil {
		out.Market = &Market{UnitWL: round6(p.Unit), PriceText: priceText(p.Unit), StackWL: ceilWL(200 * p.Unit), Window: p.Window,
			Accounts: p.Accounts, Entries: p.Entries, Listings: p.Listings, Confidence: confName(p.conf), URL: p.url()}
		if !p.LastOffer.IsZero() {
			out.Market.LastOffer = ptr(p.LastOffer)
		}
	}
	if rs := st.recipes[i]; len(rs) > 0 {
		r := rs[0]
		out.Recipe = &RecipeInfo{st.items[r.a].name, st.items[r.b].name, r.aKind == kindSeed, r.bKind == kindSeed, r.note, r.source}
	}
	for _, r := range st.usedIn[i] {
		o, ok := r.b, r.bKind
		if r.b == i {
			o, ok = r.a, r.aKind
		}
		out.UsedIn = append(out.UsedIn, Use{st.items[r.result].name, st.fullName(o, ok), st.icon(r.result, kindItem)})
	}
	out.Routes, out.Recommended, out.Verdict = solve(st, a.currentSettings(), i, k, qty)
	return out
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, message string) {
	writeJSON(w, code, map[string]string{"error": message})
}

func localHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	return host == "127.0.0.1" || strings.EqualFold(host, "localhost")
}

// Handler serves the user interface and the API.
func (a *App) Handler() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, a.status()) })
	api.HandleFunc("POST /api/refresh", func(w http.ResponseWriter, r *http.Request) {
		if reason := a.startRefresh(true); reason != "" {
			writeJSON(w, 200, map[string]any{"started": false, "reason": reason})
			return
		}
		writeJSON(w, 200, map[string]any{"started": true})
	})
	api.HandleFunc("GET /api/search", a.handleSearch)
	api.HandleFunc("GET /api/item", a.handleItem)
	api.HandleFunc("GET /api/live", a.handleLive)
	api.HandleFunc("GET /api/worlds", a.handleWorlds)
	api.HandleFunc("GET /api/surgery", a.handleHelp)
	api.HandleFunc("POST /api/surgery", a.handleHelp)
	api.HandleFunc("GET /api/help/{id}", a.handleHelper)
	api.HandleFunc("POST /api/help/{id}", a.handleHelper)
	api.HandleFunc("GET /api/today", a.handleToday)
	api.HandleFunc("POST /api/today", a.handleToday)
	api.HandleFunc("POST /api/world", a.handleWorld)
	api.HandleFunc("GET /api/tools", a.handleTools)
	api.HandleFunc("POST /api/tools", a.handleTools)
	api.HandleFunc("POST /api/worth", a.handleWorth)
	api.HandleFunc("GET /api/profit", a.handleProfit)
	api.HandleFunc("GET /api/crystals", a.handleCrystals)
	api.HandleFunc("GET /api/pets", a.handlePets)
	api.HandleFunc("GET /api/cooking", a.handleCooking)
	api.HandleFunc("GET /api/auto", a.handleAuto)
	api.HandleFunc("GET /api/farm", a.handleFarm)
	api.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, a.currentSettings()) })
	api.HandleFunc("POST /api/settings", a.handleSaveSettings)
	api.HandleFunc("POST /api/phone", a.handlePhoneTest)
	api.HandleFunc("POST /api/open", a.handleOpen)
	api.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "unknown request") })
	files := http.FileServerFS(a.cfg.UIFS)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !localHost(r.Host) {
			fail(w, http.StatusForbidden, "this address is not allowed")
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Token")), []byte(a.cfg.Token)) != 1 {
				fail(w, http.StatusForbidden, "missing or wrong token")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			api.ServeHTTP(w, r)
			return
		}
		h.Set("Cache-Control", "no-store")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https://cdn.growtopiawiki.com; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			page, err := fs.ReadFile(a.cfg.UIFS, "index.html")
			if err != nil {
				http.Error(w, "index.html is missing", http.StatusInternalServerError)
				return
			}
			h.Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(strings.ReplaceAll(string(page), "__TOKEN__", a.cfg.Token)))
			return
		}
		files.ServeHTTP(w, r)
	})
}

func (a *App) handleSearch(w http.ResponseWriter, r *http.Request) {
	limit := 40
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil {
		limit = min(max(v, 1), 200)
	}
	q := []rune(r.URL.Query().Get("q"))
	writeJSON(w, 200, a.st.Load().Search(string(q[:min(len(q), 100)]), limit))
}

// wanted reads the name and qty parameters.
func (a *App) wanted(w http.ResponseWriter, r *http.Request) (st *state, i int, k kind, qty int64, ok bool) {
	q := r.URL.Query()
	qty = 1
	if s := q.Get("qty"); s != "" {
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil || v < 1 || v > maxQty {
			fail(w, 400, fmt.Sprintf("the quantity must be a whole number from 1 to %s", count(maxQty)))
			return
		}
		qty = v
	}
	st = a.st.Load()
	i, k, ok = st.resolve(q.Get("name"))
	if !ok {
		fail(w, 404, "no item with that name")
	}
	return
}

func (a *App) handleItem(w http.ResponseWriter, r *http.Request) {
	if st, i, k, qty, ok := a.wanted(w, r); ok {
		writeJSON(w, 200, a.item(st, i, k, qty))
	}
}

func (a *App) handleLive(w http.ResponseWriter, r *http.Request) {
	st, i, k, qty, ok := a.wanted(w, r)
	if !ok {
		return
	}
	name, base := st.fullName(i, k), st.items[i].name
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	art, err := a.article(ctx, base)
	// The article may have added a recipe: use the newest state.
	st = a.st.Load()
	if i, k, ok = st.resolve(name); !ok {
		fail(w, 404, "no item with that name")
		return
	}
	out := struct {
		Item  *Item   `json:"item"`
		Extra []Extra `json:"extra"`
		Error string  `json:"error,omitempty"`
	}{Item: a.item(st, i, k, qty), Extra: []Extra{}}
	if err != nil {
		out.Error = capital(err.Error()) + "."
	}
	if art != nil {
		for n := range art.Boxes {
			if e, show := st.extra(i, &art.Boxes[n]); show {
				out.Extra = append(out.Extra, e)
			}
		}
	}
	writeJSON(w, 200, out)
}

// extra turns a wiki box into an answer; the plain splicing recipe the solver already uses is not repeated.
func (s *state) extra(i int, b *RecipeBox) (Extra, bool) {
	e := Extra{Type: b.Type, Text: b.Text, Combine: b.Combine}
	if b.Condition != "" {
		e.Condition = ptr(b.Condition)
	}
	if b.Gems > 0 {
		e.Gems = ptr(b.Gems)
	}
	if b.Yields > 0 {
		e.Yields = ptr(b.Yields)
	}
	if b.A != "" && b.Condition == "" {
		x, okX := s.find(b.A)
		y, okY := s.find(b.B)
		for _, r := range s.recipes[i] {
			if okX && okY && ((r.a == x && r.b == y) || (r.a == y && r.b == x)) {
				return e, false
			}
		}
	}
	total := int64(0)
	for _, c := range b.Combine {
		j, k, ok := s.resolve(c.Name)
		if !ok || s.prices[j][k] == nil {
			return e, true
		}
		total += ceilWL(float64(c.Qty) * s.prices[j][k].Unit)
	}
	if len(b.Combine) > 0 && total < math.MaxInt32 {
		e.TotalWL = &total
	}
	return e, true
}

func (a *App) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	set := a.settings // fields that are not sent keep their value
	a.mu.Unlock()
	if err := json.NewDecoder(r.Body).Decode(&set); err != nil {
		fail(w, 400, "the settings could not be read")
		return
	}
	if err := set.check(); err != nil {
		fail(w, 400, err.Error())
		return
	}
	a.mu.Lock()
	a.settings = set
	a.mu.Unlock()
	a.save("settings.json", set)
	a.applyAuto()
	writeJSON(w, 200, set)
}

func (a *App) handleOpen(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		fail(w, 400, "the link could not be read")
		return
	}
	u, err := url.Parse(body.URL)
	if err != nil || !AllowedLink(u) {
		fail(w, 400, "this link is not allowed")
		return
	}
	if a.cfg.OpenURL == nil {
		fail(w, 501, "opening links is not available here")
		return
	}
	if err := a.cfg.OpenURL(u.String()); err != nil {
		fail(w, 500, "the browser could not be opened")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleHelp reports on the surgery help, and switches it on or off with POST.
func (a *App) handleHelp(w http.ResponseWriter, r *http.Request) {
	tool := a.cfg.Surgery
	if tool == nil {
		fail(w, 501, "this help only works on Windows")
		return
	}
	if r.Method == http.MethodPost {
		var body struct {
			On     bool   `json:"on"`
			Corner string `json:"corner"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || (body.Corner != "" && !SurgeryCorner(body.Corner)) {
			fail(w, 400, "the setting could not be read")
			return
		}
		if err := tool.Set(body.On, body.Corner); err != nil {
			fail(w, 500, "the help could not start: "+err.Error())
			return
		}
	}
	on, game, corner, view := tool.State()
	writeJSON(w, 200, map[string]any{"on": on, "game": game, "corner": corner, "view": view})
}
