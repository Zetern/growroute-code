// Package core holds all of GrowRoute's logic: prices, recipes, the route solver and the local HTTP API.
package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Config configures New. Only DataFS and UIFS are required.
type Config struct {
	DataFS, UIFS        fs.FS  // items.json and recipes.json; index.html and friends
	CacheDir            string // "" keeps nothing on disk
	PriceBase, WikiBase string // default to the real sites
	Version             string
	UpdateURL           string // default to the public page
	OpenURL             func(string) error
	Token               string      // random if empty
	Offline             bool        // never use the network
	Surgery             SurgeryTool // nil where it does not exist
}

type guideCache struct {
	Version int                   `json:"version"`
	Pages   map[string][]GuideRow `json:"pages"`
	At      map[string]time.Time  `json:"at"`
}

type articleCache struct {
	Version  int                 `json:"version"`
	Articles map[string]*Article `json:"articles"`
}

// App is the running program. All methods may be used from several goroutines.
type App struct {
	cfg    Config
	bundle *bundle
	fetch  *fetcher
	now    func() time.Time

	st      atomic.Pointer[state] // what requests read
	saveMu  sync.Mutex            // one writer of cache files at a time
	wikiMu  sync.Mutex            // one article download at a time
	buildMu sync.Mutex            // one rebuild at a time, so that the newest sources win

	mu       sync.Mutex // guards everything below
	settings Settings

	update *Update // a newer version, if there is one

	quests questHelp
	box    toolbox

	worldsMu     sync.Mutex
	worldAds     map[string]worldList // looked up on demand, guarded by worldsMu
	phone        phone
	book         *priceBook
	guide        guideCache
	articles     map[string]*Article // by exactKey of the item name
	ctx          context.Context     // of Start; nil before
	refreshing   bool
	lastTry      time.Time
	pausedUntil  time.Time
	pagesDone    int
	pagesTotal   int
	priceProblem string
	wikiProblem  string
	wikiPaused   time.Time            // the wiki asked for a break
	guideRetry   map[string]time.Time // when to try a failed recipe page again
}

// New loads the bundled data and the caches. It does not use the network.
func New(cfg Config) (*App, error) {
	if cfg.DataFS == nil || cfg.UIFS == nil {
		return nil, errors.New("core: DataFS and UIFS are required")
	}
	if cfg.PriceBase == "" {
		cfg.PriceBase = defaultPriceBase
	}
	if cfg.WikiBase == "" {
		cfg.WikiBase = defaultWikiBase
	}
	cfg.PriceBase, cfg.WikiBase = strings.TrimRight(cfg.PriceBase, "/"), strings.TrimRight(cfg.WikiBase, "/")
	if cfg.Token == "" {
		var b [24]byte
		rand.Read(b[:])
		cfg.Token = hex.EncodeToString(b[:])
	}
	if cfg.UpdateURL == "" {
		cfg.UpdateURL = defaultUpdateURL
	}
	data, err := loadBundle(cfg.DataFS)
	if err != nil {
		return nil, err
	}
	a := &App{cfg: cfg, bundle: data, fetch: newFetcher(), now: time.Now, settings: defaultSettings(), worldAds: map[string]worldList{},
		guide:    guideCache{Version: 1, Pages: map[string][]GuideRow{}, At: map[string]time.Time{}},
		articles: map[string]*Article{}, guideRetry: map[string]time.Time{}}
	a.loadCaches()
	a.rebuild()
	return a, nil
}

// Token is the secret every API call must carry.
func (a *App) Token() string { return a.cfg.Token }

func (a *App) file(name string) string { return filepath.Join(a.cfg.CacheDir, name) }

func (a *App) loadCaches() {
	if a.cfg.CacheDir == "" {
		return
	}
	// A missing or damaged file simply counts as "nothing cached".
	set := defaultSettings()
	if readJSONFile(a.file("settings.json"), &set) == nil && set.check() == nil {
		a.settings = set
	}
	var book priceBook
	if readJSONFile(a.file("prices.json"), &book) == nil && book.Version == 1 && len(book.rows()) > 0 {
		a.book = &book
	}
	var guide guideCache
	if readJSONFile(a.file("recipes.json"), &guide) == nil && guide.Version == 1 && guide.Pages != nil && guide.At != nil {
		a.guide = guide
	}
	var board questBoard
	if readJSONFile(a.file("quests.json"), &board) == nil && board.Version == 1 {
		a.quests.board = board
	}
	var own toolboxData
	if readJSONFile(a.file("tools.json"), &own) == nil && own.Version == 1 {
		a.box.data = own
	}
	var arts articleCache
	if readJSONFile(a.file("articles.json"), &arts) == nil && arts.Version == 1 {
		for k, v := range arts.Articles {
			if v != nil {
				a.articles[k] = v
			}
		}
	}
}

func (a *App) save(name string, v any) {
	if a.cfg.CacheDir == "" {
		return
	}
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	// The app works without its cache; the next save tries again.
	_ = writeJSONFile(a.file(name), v)
}

// rebuild makes a new immutable state from the current sources.
func (a *App) rebuild() {
	a.buildMu.Lock()
	defer a.buildMu.Unlock()
	a.mu.Lock()
	src := sources{bundle: a.bundle, book: a.book, articles: make(map[string]*Article, len(a.articles)), now: a.now()}
	for _, p := range guidePages {
		src.guide = append(src.guide, a.guide.Pages[p]...)
	}
	for k, v := range a.articles {
		src.articles[k] = v
	}
	a.mu.Unlock()
	a.st.Store(buildState(src))
}

// Start begins loading in the background and keeps prices fresh until ctx ends.
func (a *App) Start(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	a.mu.Unlock()
	go a.watchToolbox(ctx)
	a.applyAuto()
	if a.cfg.Offline {
		return
	}
	go a.watchUpdates(ctx)
	go func() {
		if a.pricesDue() {
			a.startRefresh(false)
		}
		a.refreshGuide(ctx)
		tick := time.NewTicker(time.Minute)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if a.pricesDue() {
					a.startRefresh(false)
				}
				a.refreshGuide(ctx)
			}
		}
	}()
}

func (a *App) pricesDue() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if a.refreshing || now.Before(a.pausedUntil) {
		return false
	}
	wait := refreshEvery
	if a.priceProblem != "" {
		wait = 5 * time.Minute
	}
	if now.Sub(a.lastTry) < wait {
		return false
	}
	return a.book == nil || a.priceProblem != "" || older(now, a.book.FetchedAt, refreshEvery)
}

// startRefresh begins a price refresh unless there is a reason not to, which it returns.
func (a *App) startRefresh(manual bool) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	last := a.lastTry
	if a.book != nil && a.book.FetchedAt.After(last) {
		last = a.book.FetchedAt
	}
	switch {
	case a.cfg.Offline:
		return "Offline mode: prices are not updated."
	case a.ctx == nil:
		return "The program is still starting."
	case a.refreshing:
		return "Prices are already being updated."
	case now.Before(a.pausedUntil):
		return fmt.Sprintf("Tradetopia asked us to slow down. Try again in %d min.", int(a.pausedUntil.Sub(now).Minutes())+1)
	case manual && now.Sub(last) >= 0 && now.Sub(last) < manualGap:
		return "Prices were updated less than 2 minutes ago."
	}
	a.refreshing, a.lastTry, a.pagesDone, a.pagesTotal = true, now, 0, 0
	go a.refreshPrices(a.ctx, a.book)
	return ""
}

func (a *App) refreshPrices(ctx context.Context, old *priceBook) {
	res := fetchPrices(ctx, a.fetch, a.cfg.PriceBase, old, a.now(), func(done, total int) {
		a.mu.Lock()
		a.pagesDone, a.pagesTotal = done, total
		a.mu.Unlock()
	})
	a.mu.Lock()
	a.priceProblem = res.message
	if res.pause > 0 {
		a.pausedUntil = a.now().Add(res.pause)
	}
	if !res.failed {
		a.book = res.book
	}
	a.mu.Unlock()
	if !res.failed {
		a.rebuild()
		a.save("prices.json", res.book)
	}
	a.mu.Lock()
	a.refreshing = false
	a.mu.Unlock()
}

// refreshGuide updates the wiki recipe tables, each at most once per day.
func (a *App) refreshGuide(ctx context.Context) {
	changed := false
	for _, page := range guidePages {
		a.mu.Lock()
		now := a.now()
		due := older(now, a.guide.At[page], guideEvery) && now.After(a.guideRetry[page]) && now.After(a.wikiPaused)
		known := len(a.guide.Pages[page])
		a.mu.Unlock()
		if !due {
			continue
		}
		body, err := a.fetch.get(ctx, a.cfg.WikiBase+"/w/"+page)
		var rows []GuideRow
		if err == nil {
			rows, err = parseGuidePage(strings.NewReader(string(body)))
		}
		if err == nil && (len(rows) == 0 || float64(len(rows)) < layoutMinShare*float64(known)) {
			err = errors.New("the page layout seems to have changed")
		}
		if ctx.Err() != nil {
			return
		}
		a.mu.Lock()
		if err != nil {
			a.wikiProblem = "Recipes could not be updated from the wiki: " + err.Error() + "."
			// The known recipes stay in use meanwhile.
			a.guideRetry[page] = a.now().Add(time.Hour)
			a.pauseWiki(err)
		} else {
			a.wikiProblem = ""
			a.guide.Pages[page], a.guide.At[page] = rows, a.now()
			changed = true
		}
		a.mu.Unlock()
	}
	if changed {
		a.rebuild()
		a.mu.Lock()
		snapshot := guideCache{Version: 1, Pages: map[string][]GuideRow{}, At: map[string]time.Time{}}
		for k, v := range a.guide.Pages {
			snapshot.Pages[k], snapshot.At[k] = v, a.guide.At[k]
		}
		a.mu.Unlock()
		a.save("recipes.json", snapshot)
	}
}

// pauseWiki leaves the wiki alone for a while if it said so. The caller holds a.mu.
func (a *App) pauseWiki(err error) {
	if b, ok := errors.AsType[*blockedError](err); ok {
		a.wikiPaused = a.now().Add(b.after)
	}
}

// older reports whether t is at least d ago; times in the future (a changed clock) count as old.
func older(now, t time.Time, d time.Duration) bool {
	age := now.Sub(t)
	return age >= d || age < -time.Minute
}

// article returns the wiki article of an item, from the cache when it is younger than a week.
// With an error the article may still be set: an older copy.
func (a *App) article(ctx context.Context, name string) (*Article, error) {
	key := exactKey(name)
	cached := func() (*Article, bool) {
		a.mu.Lock()
		defer a.mu.Unlock()
		art := a.articles[key]
		return art, art != nil && !older(a.now(), art.FetchedAt, articleTTL)
	}
	if art, fresh := cached(); fresh {
		return art, nil
	}
	a.wikiMu.Lock()
	defer a.wikiMu.Unlock()
	old, fresh := cached() // another request may have fetched it meanwhile
	if fresh {
		return old, nil
	}
	if a.cfg.Offline {
		return old, errors.New("offline mode: the wiki was not checked")
	}
	a.mu.Lock()
	paused := a.now().Before(a.wikiPaused)
	a.mu.Unlock()
	if paused {
		return old, errors.New("the wiki asked us to slow down; try again later")
	}
	body, err := a.fetch.get(ctx, a.cfg.WikiBase+wikiPath(name))
	var art *Article
	switch {
	case errors.Is(err, errNotFound):
		art = &Article{Boxes: []RecipeBox{}}
	case err != nil:
		a.mu.Lock()
		a.pauseWiki(err)
		a.mu.Unlock()
		return old, fmt.Errorf("the wiki could not be reached: %w", err)
	default:
		if art, err = parseArticle(strings.NewReader(string(body))); err != nil {
			return old, err
		}
	}
	art.Name, art.FetchedAt = name, a.now()
	a.mu.Lock()
	a.articles[key] = art
	snapshot := articleCache{Version: 1, Articles: make(map[string]*Article, len(a.articles))}
	for k, v := range a.articles {
		snapshot.Articles[k] = v
	}
	a.mu.Unlock()
	a.rebuild()
	a.save("articles.json", snapshot)
	return art, nil
}

// Status is the answer of /api/status.
type Status struct {
	Update       *Update    `json:"update"`
	Ready        int        `json:"ready"` // timers that rang and prices that were reached
	Phase        string     `json:"phase"`
	Message      string     `json:"message"`
	Refreshing   bool       `json:"refreshing"`
	PagesDone    int        `json:"pages_done"`
	PagesTotal   int        `json:"pages_total"`
	PricedItems  int        `json:"priced_items"`
	PricesAt     *time.Time `json:"prices_at"`
	RecipesCount int        `json:"recipes_count"`
	RecipesAt    *time.Time `json:"recipes_at"`
	Version      string     `json:"version"`
}

func (a *App) status() Status {
	st := a.st.Load()
	ready := a.toolsReady()
	a.mu.Lock()
	defer a.mu.Unlock()
	out := Status{Ready: ready, Phase: "ready", Refreshing: a.refreshing, PagesDone: a.pagesDone, PagesTotal: a.pagesTotal,
		PricedItems: st.pricedCount, RecipesCount: st.recipeCount, Version: a.cfg.Version, Update: a.update}
	if a.book != nil {
		out.PricesAt = ptr(a.book.FetchedAt.UTC().Truncate(time.Second))
	}
	for page := range a.guide.Pages {
		if at := a.guide.At[page].UTC().Truncate(time.Second); out.RecipesAt == nil || at.After(*out.RecipesAt) {
			out.RecipesAt = &at
		}
	}
	var notes []string
	if !a.refreshing && a.priceProblem != "" {
		notes = append(notes, a.priceProblem)
	}
	if a.wikiProblem != "" {
		notes = append(notes, a.wikiProblem)
	}
	switch {
	case a.book != nil:
		if a.cfg.Offline {
			notes = append(notes, "Offline mode: showing saved prices.")
		}
	case a.cfg.Offline:
		out.Phase = "error"
		notes = append(notes, "Offline mode: there are no saved prices.")
	case a.priceProblem != "" && !a.refreshing:
		out.Phase = "error"
	default:
		out.Phase = "loading"
		notes = append(notes, "Loading prices from Tradetopia...")
	}
	for i, n := range notes {
		if n != "" && !strings.ContainsAny(n[len(n)-1:], ".!?") {
			notes[i] = n + "."
		}
	}
	out.Message = strings.Join(notes, " ")
	return out
}
