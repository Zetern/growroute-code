package core

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

type kind uint8

const (
	kindItem kind = iota
	kindSeed
)

func (k kind) String() string {
	if k == kindSeed {
		return "seed"
	}
	return "item"
}

const (
	sourceWiki    = "wiki"
	sourceOlder   = "older data"
	sourceArticle = "wiki article"
	freeNote      = "free: break it in any new world"
)

type itemRow struct {
	Name     string `json:"name"`
	ID       *int   `json:"id"`
	Rarity   *int   `json:"rarity"`
	Clothing bool   `json:"clothing"`
	MaxDrop  int    `json:"max_drop"`
	Obtain   string `json:"obtain"`
}

type recipeRow struct {
	Result  string `json:"result"`
	A       string `json:"a"`
	B       string `json:"b"`
	AIsSeed bool   `json:"a_is_seed"`
	BIsSeed bool   `json:"b_is_seed"`
	Note    string `json:"note"`
	Source  string `json:"source"`
}

type bundle struct {
	items   []itemRow
	recipes []recipeRow
}

func loadBundle(fsys fs.FS) (*bundle, error) {
	b := &bundle{}
	for name, dst := range map[string]any{"items.json": &b.items, "recipes.json": &b.recipes} {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			data, err = fs.ReadFile(fsys, "data/"+name)
		}
		if err != nil {
			return nil, fmt.Errorf("item data: %w", err)
		}
		if err := json.Unmarshal(data, dst); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return b, nil
}

// ---- names ----

var letterFold = map[rune]rune{
	'à': 'a', 'á': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a', 'å': 'a', 'ç': 'c', 'è': 'e', 'é': 'e', 'ê': 'e', 'ë': 'e',
	'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i', 'ñ': 'n', 'ò': 'o', 'ó': 'o', 'ô': 'o', 'õ': 'o', 'ö': 'o', 'ø': 'o',
	'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u', 'ý': 'y',
}

func isApostrophe(r rune) bool { return r == '\'' || r == '’' || r == '‘' || r == '`' || r == '´' }

// exactKey ignores case, spacing and the style of apostrophes.
func exactKey(s string) string {
	return strings.Map(func(r rune) rune {
		if isApostrophe(r) {
			return '\''
		}
		return unicode.ToLower(r)
	}, squash(s))
}

// looseKey also ignores punctuation and accents: "Acid-Washed" and "acid washed" are equal.
func looseKey(s string) string {
	var sb strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		if isApostrophe(r) {
			continue
		}
		if f, ok := letterFold[r]; ok {
			r = f
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			space = sb.Len() > 0
			continue
		}
		if space {
			sb.WriteByte(' ')
			space = false
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

// ---- the immutable state used by search and the solver ----

type item struct {
	name     string
	id       int // -1 if unknown
	rarity   int // -1 if unknown
	grow     int64
	clothing bool
	// listed is false for names met only in market rows or recipes: whether they can be placed is unknown.
	listed  bool
	maxDrop int
	obtain  string
	free    bool
}

// breakable: blocks that can be placed and broken for seeds.
func (it *item) breakable() bool { return it.listed && !it.clothing && !it.isSeedItself() }
func (it *item) yield() float64  { return float64(1+it.maxDrop) / 2 }

type recipe struct {
	result, a, b int
	aKind, bKind kind
	note, source string
	odds         int64 // the tree is this item only once in so many tries; 1 for a normal recipe
}

// reOdds finds the chance in a note such as "Random: gives 1 of 10 superhero outfit pieces."
var reOdds = regexp.MustCompile(`(?i)\b(?:1|one) of (\d{1,3})\b`)

type price struct {
	PriceRow
	conf  int
	fixed bool // a lock with its built-in value
}

const (
	confLow = iota
	confMedium
	confHigh
)

func confName(c int) string { return [...]string{"low", "medium", "high"}[c] }

func confidence(r *PriceRow, now time.Time) int {
	switch {
	case !r.LastOffer.IsZero() && now.Sub(r.LastOffer) > 30*24*time.Hour:
		return confLow
	case r.Window == "7 days" && r.Accounts >= 8:
		return confHigh
	case r.Window == "7 days", r.Window == "30 days" && r.Accounts >= 5:
		return confMedium
	}
	return confLow
}

type state struct {
	items   []item
	exact   map[string]int
	loose   map[string]int
	prices  [][2]*price
	recipes [][]*recipe
	usedIn  [][]*recipe

	// Loop information for the solver.
	scc     []int // strongly connected component of every item
	sccSize []int
	height  []int // upper bound of the recipe depth below an item

	recipeCount int
	pricedCount int
	search      []searchEntry
}

type sources struct {
	bundle   *bundle
	book     *priceBook
	guide    []GuideRow
	articles map[string]*Article
	now      time.Time
}

func (s *state) find(name string) (int, bool) {
	if i, ok := s.exact[exactKey(name)]; ok {
		return i, true
	}
	if k := looseKey(name); k != "" {
		if i, ok := s.loose[k]; ok {
			return i, true
		}
	}
	return 0, false
}

// resolve finds an item or the seed of an item ("Acid Seed").
func (s *state) resolve(name string) (int, kind, bool) {
	if i, ok := s.find(name); ok {
		return i, kindItem, true
	}
	if base, ok := seedBase(name); ok {
		if i, ok := s.find(base); ok {
			if s.items[i].isSeedItself() {
				return i, kindItem, true
			}
			return i, kindSeed, true
		}
	}
	return 0, 0, false
}

func seedBase(name string) (string, bool) {
	name = squash(name)
	if len(name) > 5 && strings.EqualFold(name[len(name)-5:], " seed") {
		return name[:len(name)-5], true
	}
	return "", false
}

func (s *state) add(name string) int {
	if i, ok := s.find(name); ok {
		return i
	}
	return s.addNew(name)
}

func (s *state) addNew(name string) int {
	i := len(s.items)
	s.items = append(s.items, item{name: squash(name), id: -1, rarity: -1, maxDrop: 4})
	s.exact[exactKey(name)] = i
	if k := looseKey(name); k != "" {
		if _, taken := s.loose[k]; !taken {
			s.loose[k] = i
		}
	}
	return i
}

func buildState(src sources) *state {
	s := &state{exact: map[string]int{}, loose: map[string]int{}}
	for _, r := range src.bundle.items {
		if squash(r.Name) == "" {
			continue
		}
		if _, dup := s.exact[exactKey(r.Name)]; dup {
			continue
		}
		it := &s.items[s.addNew(r.Name)]
		it.listed, it.clothing, it.obtain = true, r.Clothing, r.Obtain
		if r.ID != nil && *r.ID >= 0 {
			it.id = *r.ID
		}
		if r.Rarity != nil && *r.Rarity > 0 {
			it.rarity = *r.Rarity
		}
		if r.MaxDrop > 0 {
			it.maxDrop = r.MaxDrop
		}
	}

	// Recipes, best source first. The first source that knows a result wins.
	byResult := map[int]string{}
	put := func(r recipeRow, tier string) {
		if squash(r.Result) == "" || squash(r.A) == "" || squash(r.B) == "" {
			return
		}
		res, a, b := s.add(r.Result), s.add(r.A), s.add(r.B)
		if t, ok := byResult[res]; ok && t != tier {
			// The better source may leave out what the other one says about the same recipe.
			for _, o := range s.recipes[res] {
				if o.odds == 1 && ((o.a == a && o.b == b) || (o.a == b && o.b == a)) {
					if m := reOdds.FindStringSubmatch(r.Note); m != nil || o.note == "" {
						o.note = strings.TrimSpace(r.Note + " " + o.note)
						if m != nil {
							o.odds = int64(max(parseInt(m[1]), 1))
						}
					}
				}
			}
			return
		}
		byResult[res] = tier
		for len(s.recipes) < len(s.items) {
			s.recipes = append(s.recipes, nil)
		}
		rec := &recipe{result: res, a: a, b: b, note: strings.TrimSpace(r.Note), source: r.Source, odds: 1}
		if m := reOdds.FindStringSubmatch(rec.note); m != nil {
			rec.odds = int64(max(parseInt(m[1]), 1))
		}
		if r.AIsSeed && !s.items[a].isSeedItself() {
			rec.aKind = kindSeed
		}
		if r.BIsSeed && !s.items[b].isSeedItself() {
			rec.bKind = kindSeed
		}
		for _, o := range s.recipes[res] {
			if (o.a == a && o.b == b && o.aKind == rec.aKind && o.bKind == rec.bKind) ||
				(o.a == b && o.b == a && o.aKind == rec.bKind && o.bKind == rec.aKind) {
				return
			}
		}
		s.recipes[res] = append(s.recipes[res], rec)
		s.recipeCount++
	}
	for _, g := range src.guide {
		if g.A != "" {
			put(recipeRow{g.Name, g.A, g.B, !isMagicEgg(g.A), !isMagicEgg(g.B), g.Note, sourceWiki}, "guide")
		}
	}
	for _, tier := range []string{sourceWiki, sourceOlder} {
		for _, r := range src.bundle.recipes {
			if (r.Source == sourceWiki) == (tier == sourceWiki) {
				if r.Source != sourceWiki {
					r.Source = sourceOlder
				}
				r.AIsSeed = r.AIsSeed && !isMagicEgg(r.A)
				r.BIsSeed = r.BIsSeed && !isMagicEgg(r.B)
				put(r, tier)
			}
		}
	}
	for _, name := range sortedKeys(src.articles) {
		art := src.articles[name]
		for _, b := range art.Boxes {
			if b.A != "" && !b.unavailable() {
				put(recipeRow{art.Name, b.A, b.B, b.AIsSeed, b.BIsSeed, b.Condition, sourceArticle}, sourceArticle)
			}
		}
	}

	// Facts that fill gaps in the bundled table.
	fillID := func(i, id int) {
		if id > 0 && s.items[i].id < 0 {
			s.items[i].id = id
		}
	}
	for _, g := range src.guide {
		i := s.add(g.Name)
		fillID(i, g.ID)
		if g.Obtain != "" {
			s.items[i].obtain = g.Obtain
		}
	}
	for _, name := range sortedKeys(src.articles) {
		art := src.articles[name]
		i, ok := s.find(art.Name)
		if !ok {
			continue
		}
		fillID(i, art.ID)
		if s.items[i].rarity < 0 && art.Rarity > 0 {
			s.items[i].rarity = art.Rarity
		}
		if s.items[i].rarity < 0 {
			s.items[i].grow = art.GrowSeconds
		}
		for _, b := range art.Boxes {
			for _, p := range []struct {
				name string
				id   int
			}{{b.A, b.AID}, {b.B, b.BID}} {
				if j, ok := s.find(p.name); ok && p.name != "" && p.id > 0 {
					fillID(j, p.id&^1)
				}
			}
		}
	}

	// Market rows.
	rows := src.book.rows()
	type placed struct {
		i int
		k kind
	}
	where := make([]placed, len(rows))
	for n, r := range rows {
		i, k, ok := s.resolve(r.Name)
		if !ok {
			// "X Seed" of an unknown X still names the item X.
			if base, isSeed := seedBase(r.Name); isSeed {
				i, k = s.addNew(base), kindSeed
			} else {
				i, k = s.addNew(r.Name), kindItem
			}
		}
		where[n] = placed{i, k}
	}
	for _, l := range lockPrices {
		s.add(l.Name)
	}
	s.prices = make([][2]*price, len(s.items))
	for n := range rows {
		p := &price{PriceRow: rows[n], conf: confidence(&rows[n], src.now)}
		if at := &s.prices[where[n].i][where[n].k]; *at == nil {
			*at = p
			s.pricedCount++
		}
	}
	for _, l := range lockPrices {
		i, _ := s.find(l.Name)
		if s.prices[i][kindItem] == nil {
			s.prices[i][kindItem] = &price{PriceRow: l, conf: confHigh, fixed: true}
		}
	}

	for len(s.recipes) < len(s.items) {
		s.recipes = append(s.recipes, nil)
	}
	s.usedIn = make([][]*recipe, len(s.items))
	for i := range s.items {
		it := &s.items[i]
		it.free = looseKey(it.obtain) == "in a newly created world"
		if r := int64(it.rarity); r > 0 {
			it.grow = r*r*r + 30*r
		}
		for _, r := range s.recipes[i] {
			s.usedIn[r.a] = append(s.usedIn[r.a], r)
			if r.b != r.a {
				s.usedIn[r.b] = append(s.usedIn[r.b], r)
			}
		}
	}
	s.findLoops()
	s.buildSearch()
	return s
}

// lockPrices are used when the market does not list the locks themselves.
var lockPrices = []PriceRow{
	{Name: "World Lock", Unit: 1, Window: "fixed value"},
	{Name: "Diamond Lock", Unit: 100, Window: "fixed value"},
	{Name: "Blue Gem Lock", Unit: 10000, Window: "fixed value"},
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// findLoops computes the strongly connected components of the recipe graph (Tarjan). Components come
// out ingredients first, which also gives the height of every item.
func (s *state) findLoops() {
	n := len(s.items)
	s.scc, s.height = make([]int, n), make([]int, n)
	s.sccSize = nil
	var sccHeight []int
	index, low, onStack := make([]int, n), make([]int, n), make([]bool, n)
	var stack []int
	next := 1
	var visit func(v int)
	visit = func(v int) {
		index[v], low[v] = next, next
		next++
		stack = append(stack, v)
		onStack[v] = true
		for _, r := range s.recipes[v] {
			for _, w := range [2]int{r.a, r.b} {
				if index[w] == 0 {
					visit(w)
					low[v] = min(low[v], low[w])
				} else if onStack[w] {
					low[v] = min(low[v], index[w])
				}
			}
		}
		if low[v] != index[v] {
			return
		}
		id, below := len(s.sccSize), 0
		start := len(stack) - 1
		for stack[start] != v {
			start--
		}
		members := stack[start:]
		stack = stack[:start]
		for _, w := range members {
			onStack[w] = false
			s.scc[w] = id
		}
		for _, w := range members {
			for _, r := range s.recipes[w] {
				for _, c := range [2]int{r.a, r.b} {
					if s.scc[c] != id {
						below = max(below, sccHeight[s.scc[c]])
					}
				}
			}
		}
		s.sccSize = append(s.sccSize, len(members))
		sccHeight = append(sccHeight, len(members)+below)
	}
	for v := range n {
		if index[v] == 0 {
			visit(v)
		}
	}
	for v := range n {
		s.height[v] = sccHeight[s.scc[v]]
	}
}

func (s *state) fullName(i int, k kind) string { return fullName(s.items[i].name, k == kindSeed) }

func (s *state) icon(i int, k kind) string {
	id := s.items[i].id
	if id < 0 {
		return ""
	}
	return fmt.Sprintf("https://cdn.growtopiawiki.com/sprites/%d.png", id+int(k))
}

func (p *price) url() string {
	if p.Slug == "" {
		return defaultPriceBase + "/items"
	}
	return defaultPriceBase + "/items/" + p.Slug
}

// isSeedItself: some items, like Starseed, are seeds in their own right. Seeds have odd item numbers.
func (it *item) isSeedItself() bool { return it.listed && it.id > 0 && it.id%2 == 1 }
