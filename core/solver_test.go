package core

import (
	"fmt"
	"math/rand"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)

// world is a small market for tests.
type world struct {
	goal    string
	items   []itemRow
	recipes []recipeRow
	rows    []PriceRow
	guide   []GuideRow
	arts    map[string]*Article
}

func (w *world) item(name string, id, rarity int) *itemRow {
	w.items = append(w.items, itemRow{Name: name, ID: &id, Rarity: &rarity, MaxDrop: 4})
	return &w.items[len(w.items)-1]
}

func (w *world) price(name string, unit float64) {
	w.rows = append(w.rows, PriceRow{Name: name, Unit: unit, Window: "7 days", Accounts: 20, LastOffer: testNow, Slug: strings.ReplaceAll(looseKey(name), " ", "-")})
}

func (w *world) low(name string, unit float64) {
	w.price(name, unit)
	w.rows[len(w.rows)-1].Window = "all history"
}

func (w *world) recipe(result, a, b string) {
	w.recipes = append(w.recipes, recipeRow{Result: result, A: a, B: b, AIsSeed: true, BIsSeed: true, Source: "wiki"})
}

func (w *world) state() *state {
	return buildState(sources{bundle: &bundle{w.items, w.recipes}, book: &priceBook{Pages: map[int][]PriceRow{1: w.rows}}, guide: w.guide, articles: w.arts, now: testNow})
}

func (w *world) solve(t *testing.T, name string, n int64) ([]*Route, int, Verdict) {
	t.Helper()
	st := w.state()
	i, k, ok := st.resolve(name)
	if !ok {
		t.Fatalf("no item %q", name)
	}
	set := defaultSettings()
	set.Goal = "cheapest" // most tests are about the money alone
	if w.goal != "" {
		set.Goal = w.goal
	}
	return solve(st, set, i, k, n)
}

func byID(t *testing.T, routes []*Route, id string) *Route {
	t.Helper()
	for _, r := range routes {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no route %q in %v", id, ids(routes))
	return nil
}

func ids(routes []*Route) (out []string) {
	for _, r := range routes {
		out = append(out, r.ID)
	}
	return
}

func acidWorld() *world {
	w := &world{}
	w.item("Acid", 726, 35)
	w.item("Cactus", 330, 13)
	w.item("Plumbing", 438, 22)
	w.recipe("Acid", "Cactus", "Plumbing")
	w.price("Cactus Seed", 0.125)
	w.price("Plumbing Seed", 0.5)
	return w
}

func TestSpliceVersusBuy(t *testing.T) {
	w := acidWorld()
	w.price("Acid", 5)
	routes, rec, v := w.solve(t, "acid", 10)
	// 10 Acid = 4 trees of 2.5; 4 Cactus Seed = 0.5 WL -> 1, 4 Plumbing Seed = 2 WL. Together 3 (2.5 exact) against 50.
	if got := ids(routes); !slices.Equal(got, []string{"splice_simple", "buy"}) {
		t.Fatal(got)
	}
	r := routes[0]
	if r.TotalWL != 3 || r.TotalExactWL != 2.5 || r.Trees != 4 || r.Splices != 1 || *r.SavingWL != 47 || *r.SavingPct != 94 || r.Confidence != "high" || r.GrowSeconds != 43925 {
		t.Errorf("%+v", r)
	}
	if rec != 0 || v.Headline != "Splice it yourself for about 3 WL (saves 47 WL)" {
		t.Error(rec, v)
	}
	var texts []string
	for _, s := range r.Steps {
		texts = append(texts, s.Text)
	}
	want := []string{"Buy 4 Cactus Seed (8/WL) for 1 WL", "Buy 4 Plumbing Seed (2/WL) for 2 WL", "Splice Cactus Seed + Plumbing Seed 4 times", "Harvest: about 10 Acid (4 trees x 2.5 on average)"}
	if !slices.Equal(texts, want) {
		t.Errorf("%q", texts)
	}
	if l := r.Shopping[0]; l.Icon != "https://cdn.growtopiawiki.com/sprites/331.png" || l.URL != "https://www.tradetopia.net/items/cactus-seed" || l.Qty != 4 {
		t.Errorf("%+v", l)
	}
	if r.Tree.Method != "splice" || len(r.Tree.Children) != 2 || *r.Tree.TotalWL != 3 {
		t.Errorf("%+v", r.Tree)
	}
}

func TestPlantAndBreak(t *testing.T) {
	w := acidWorld()
	w.price("Acid", 0.01)
	w.price("Acid Seed", 0.5)
	// 10 Acid Seed: buy 5 WL; break 40 blocks = 0.4 -> 1 WL; splice 40/2.5 = 16 trees: 2 + 8 = 10 WL.
	routes, rec, v := w.solve(t, "Acid Seed", 10)
	if b := byID(t, routes, "break"); b.TotalWL != 1 || b.TotalExactWL != 0.4 || b.Shopping[0].Qty != 40 {
		t.Errorf("%+v", b)
	}
	if b := byID(t, routes, "splice_simple"); b.TotalWL != 10 || b.Trees != 16 || b.Steps[len(b.Steps)-1].Text != "Place and break the Acid for about 10 Acid Seed (1 seed per 4 blocks on average)" {
		t.Errorf("%+v", b)
	}
	if rec != 0 || v.Headline != "Buy the blocks and break them for about 1 WL (saves 4 WL)" {
		t.Error(rec, v)
	}
	// 10 Acid at 5 WL: planting 4 seeds costs 2 WL.
	w = acidWorld()
	w.price("Acid", 5)
	w.price("Acid Seed", 0.5)
	routes, _, v = w.solve(t, "Acid", 10)
	if p := byID(t, routes, "plant"); p.TotalWL != 2 || p.Trees != 4 || routes[0] != p || v.Headline != "Grow it from bought seeds for about 2 WL (saves 48 WL)" {
		t.Errorf("%+v %v", p, v)
	}
}

func TestMaxDropAndRounding(t *testing.T) {
	w := acidWorld()
	w.items[0].MaxDrop = 8
	// 10 / 4.5 -> 3 trees. 30 x 0.1 must be 3 WL, not 4.
	routes, _, _ := w.solve(t, "Acid", 10)
	if r := byID(t, routes, "splice_simple"); r.Trees != 3 || r.TotalWL != 1+2 {
		t.Errorf("%+v", r)
	}
	w.price("Thing", 0.1)
	if routes, _, _ = w.solve(t, "Thing", 30); routes[0].TotalWL != 3 {
		t.Errorf("%+v", routes[0])
	}
	if routes, _, _ = w.solve(t, "Thing", 31); routes[0].TotalWL != 4 {
		t.Errorf("%+v", routes[0])
	}
}

func TestDeepRouteMergesLines(t *testing.T) {
	w := &world{}
	for i, n := range []string{"C", "A", "B", "X", "Y", "Z"} {
		w.item(n, 2*i+2, 10-i)
	}
	w.recipe("C", "A", "B")
	w.recipe("A", "X", "Y")
	w.recipe("B", "X", "Z")
	w.price("C", 100)
	w.price("A Seed", 10)
	w.price("B Seed", 10)
	w.price("X Seed", 0.05)
	w.price("Y Seed", 0.1)
	w.price("Z Seed", 0.1)
	routes, _, _ := w.solve(t, "C", 10)
	// 4 trees of C; 4 A Seed = 16 A = 7 trees (7 X + 7 Y), the same for B. X: 14 x 0.05 = 0.7 -> 1.
	r := byID(t, routes, "splice_deep")
	if r.TotalWL != 3 || r.TotalExactWL != 2.1 || r.Splices != 3 || r.Trees != 18 || len(r.Shopping) != 3 {
		t.Errorf("%+v", r)
	}
	if r.Shopping[0].Name != "X Seed" || r.Shopping[0].Qty != 14 || r.Shopping[0].TotalWL != 1 {
		t.Errorf("%+v", r.Shopping[0])
	}
	// Longest chain: C (10) + A (9).
	if want := int64(1000 + 300 + 729 + 270); r.GrowSeconds != want {
		t.Errorf("grow %d, want %d", r.GrowSeconds, want)
	}
	if last := r.Steps[len(r.Steps)-2].Text; last != "Splice A Seed + B Seed 4 times" {
		t.Error(last)
	}
	if s := byID(t, routes, "splice_simple"); s.TotalWL != 80 {
		t.Errorf("%+v", s)
	}
}

func TestClothingAndMagicEgg(t *testing.T) {
	w := acidWorld()
	w.items[0].Clothing = true
	w.price("Acid", 0.01)
	w.price("Acid Seed", 5)
	if routes, _, _ := w.solve(t, "Acid Seed", 1); !slices.Equal(ids(routes), []string{"buy"}) {
		t.Error(ids(routes))
	}
	// Clothing itself can be spliced, but its seed as an ingredient can only be bought.
	w.item("Hat", 900, 50)
	w.recipe("Hat", "Acid", "Cactus")
	routes, _, _ := w.solve(t, "Hat", 1)
	if !slices.Equal(ids(routes), []string{"splice_simple"}) || routes[0].TotalWL != 6 {
		t.Errorf("%v %+v", ids(routes), routes[0])
	}

	w = &world{}
	w.item("Pastel Bricks", 1000, 5)
	w.item("Magic Egg", 611, 0)
	w.item("Bricks", 200, 3)
	w.recipe("Pastel Bricks", "Magic Egg", "Bricks")
	w.price("Magic Egg", 2)
	w.price("Bricks Seed", 0.01)
	routes, _, _ = w.solve(t, "Pastel Bricks", 5)
	r := routes[0]
	if r.TotalWL != 4+1 || r.Shopping[0].Name != "Magic Egg" || r.Steps[2].Text != "Splice Magic Egg + Bricks Seed 2 times" {
		t.Errorf("%+v", r)
	}
}

func TestSeedsThatAreItems(t *testing.T) {
	w := acidWorld()
	w.item("Starseed", 2035, 10)
	w.item("Mutated Seed", 4455, 10)
	w.item("Infected Block", 3000, 20)
	w.recipe("Infected Block", "Starseed", "Mutated Seed")
	w.price("Starseed", 3)
	w.price("Mutated Seed", 4)
	routes, _, _ := w.solve(t, "Infected Block", 1)
	r := routes[0]
	if r.TotalWL != 7 || r.Shopping[0].Name != "Starseed" || r.Shopping[1].Name != "Mutated Seed" ||
		r.Shopping[1].Icon != "https://cdn.growtopiawiki.com/sprites/4455.png" || r.Steps[2].Text != "Splice Starseed + Mutated Seed once" {
		t.Errorf("%+v", r)
	}
	for _, name := range []string{"Starseed", "Mutated Seed", "Mutated Seed Seed"} {
		if routes, _, _ := w.solve(t, name, 1); !slices.Equal(ids(routes), []string{"buy"}) || strings.HasSuffix(routes[0].Shopping[0].Name, "Seed Seed") {
			t.Errorf("%s: %v", name, ids(routes))
		}
	}
	if _, ok := w.state().find("Mutated"); ok {
		t.Error("an item Mutated was made up")
	}
}

func TestRandomResult(t *testing.T) {
	w := acidWorld()
	w.items[0].Clothing = true
	w.recipes[0].Note = "Random: gives 1 of 10 superhero outfit pieces."
	w.price("Acid", 100)
	// One Acid needs one tree, so ten trees are expected: 1.25 -> 2 WL and 5 WL.
	check := func() {
		t.Helper()
		routes, _, _ := w.solve(t, "Acid", 1)
		r := routes[0]
		if r.Trees != 10 || r.TotalWL != 7 || r.Steps[3].Text != "Harvest: about 2.5 Acid (about 1 of the 10 trees x 2.5 on average)" {
			t.Errorf("%+v", r)
		}
		if all := strings.Join(r.Warnings, "|"); !strings.Contains(all, "about 1 in 10") || !strings.Contains(all, "superhero outfit pieces") {
			t.Error(all)
		}
	}
	check()
	// The live wiki table has the same recipe without the note.
	w.guide = []GuideRow{{Name: "Acid", A: "Plumbing", B: "Cactus"}}
	check()
}

func TestLoops(t *testing.T) {
	w := &world{}
	w.item("A", 2, 5)
	w.item("B", 4, 5)
	w.item("X", 6, 5)
	w.recipe("A", "B", "X")
	w.recipe("B", "A", "X")
	w.price("X Seed", 0.1)
	routes, rec, v := w.solve(t, "A", 1)
	r := routes[0]
	if len(routes) != 1 || rec != -1 || len(r.Missing) != 1 || r.Missing[0] != "B Seed" || v.Headline != "No full price found" {
		t.Errorf("%v %+v %+v", rec, v, r)
	}
	// With a price for A Seed, B can be made from it, but that needs more A than it gives: B is bought when sold.
	w.price("B Seed", 7)
	if routes, rec, _ = w.solve(t, "A", 1); rec != 0 || routes[0].TotalWL != 8 {
		t.Errorf("%+v", routes[0])
	}
}

func TestMissingPriceIsNeverRecommended(t *testing.T) {
	w := acidWorld()
	w.rows = w.rows[:1]
	w.price("Acid", 500)
	routes, rec, v := w.solve(t, "Acid", 1)
	if rec != 0 || routes[0].ID != "buy" || !slices.Equal(routes[1].Missing, []string{"Plumbing Seed"}) || routes[1].SavingWL != nil || v.Headline != "Buy it for 5 DL" {
		t.Errorf("%v %v %+v", rec, v, routes[1])
	}
	w = &world{}
	w.item("Ghost", 2, 0)
	if routes, rec, v = w.solve(t, "Ghost", 1); len(routes) != 0 || rec != -1 || v.Headline != "Prices are not loaded yet" {
		t.Error(routes, rec, v)
	}
}

func TestFreeBaseItem(t *testing.T) {
	w := &world{}
	w.item("Dirt", 2, 1).Obtain = "In a newly-created world."
	w.item("Rock", 10, 2)
	w.item("Mud", 20, 3)
	w.recipe("Mud", "Dirt", "Rock")
	w.price("Rock Seed", 1)
	routes, _, _ := w.solve(t, "Mud", 5)
	if r := routes[0]; r.TotalWL != 2 || r.Shopping[0].Note != freeNote || r.Shopping[0].TotalWL != 0 || len(r.Missing) != 0 {
		t.Errorf("%+v", r)
	}
	routes, rec, v := w.solve(t, "Dirt", 5)
	if rec != 0 || routes[0].TotalWL != 0 || routes[0].Tree.Method != "free" || v.Headline != "Get it for free" {
		t.Error(rec, v)
	}
	w.price("Dirt", 0.5)
	if routes, _, _ = w.solve(t, "Dirt", 5); routes[0].TotalWL != 3 {
		t.Errorf("a priced base item is not free: %+v", routes[0])
	}
}

func TestLocks(t *testing.T) {
	w := acidWorld()
	if routes, _, _ := w.solve(t, "World Lock", 3); routes[0].TotalWL != 3 {
		t.Errorf("%+v", routes[0])
	}
	w.price("World Lock", 1.5)
	if routes, _, _ := w.solve(t, "World Lock", 2); routes[0].TotalWL != 3 {
		t.Errorf("%+v", routes[0])
	}
}

func TestRecommendation(t *testing.T) {
	for _, c := range []struct {
		buy, a, b float64
		lowParts  bool
		want      string
		reason    string
	}{
		{100, 40, 44, false, "splice_simple", "about 16% cheaper"},
		{100, 40, 45, false, "splice_simple", "about 15% cheaper"},
		{100, 40, 46, false, "buy", "only 14 WL (14%)"},
		{2, 0.9, 0.9, false, "buy", "just as much"},
		{2.5, 1, 1, false, "splice_simple", ""},
		{100, 30, 31, true, "buy", "few or old offers"},
		{100, 30, 30, true, "splice_simple", ""},
		{1, 1, 1, false, "buy", "cheapest way"}, {2, 1, 1, false, "buy", "just as much"},
	} {
		w := acidWorld()
		w.rows = nil
		w.price("Acid", c.buy)
		add := w.price
		if c.lowParts {
			add = w.low
		}
		add("Cactus Seed", c.a)
		add("Plumbing Seed", c.b)
		routes, rec, v := w.solve(t, "Acid", 1)
		if routes[rec].ID != c.want || !strings.Contains(v.Reason, c.reason) {
			t.Errorf("%+v: %s, %+v", c, routes[rec].ID, v)
		}
		if c.lowParts != (byID(t, routes, "splice_simple").Confidence == "low") {
			t.Errorf("%+v: confidence", c)
		}
	}
}

func TestMergeOrderOfSources(t *testing.T) {
	w := acidWorld()
	w.recipes[0].Source = "older data"
	w.guide = []GuideRow{{Name: "Acid", ID: 726, A: "Cactus", B: "Rock"}, {Name: "Barky", ID: 40, A: "Rock", B: "Cactus"}}
	w.arts = map[string]*Article{
		"acid":   {Name: "Acid", Boxes: []RecipeBox{{Type: "Splicing", A: "Dirt", B: "Rock", AIsSeed: true, BIsSeed: true}}},
		"cactus": {Name: "Cactus", Boxes: []RecipeBox{{Type: "Splicing", A: "Dirt", B: "Rock", AIsSeed: true, BIsSeed: true, AID: 3, Condition: "During Mutant Kitchen"}}},
		"rock":   {Name: "Rock", Boxes: []RecipeBox{{Type: "Splicing", A: "Dirt", B: "Acid", AIsSeed: true, BIsSeed: true, Condition: "No Longer Available"}}},
	}
	st := w.state()
	get := func(n string) []*recipe { i, _ := st.find(n); return st.recipes[i] }
	if r := get("Acid"); len(r) != 1 || st.items[r[0].b].name != "Rock" || r[0].source != "wiki" {
		t.Errorf("%+v", r)
	}
	if r := get("Cactus"); len(r) != 1 || r[0].source != "wiki article" || r[0].note != "During Mutant Kitchen" {
		t.Errorf("%+v", r)
	}
	if len(get("Rock")) != 0 {
		t.Error("an unavailable recipe was used")
	}
	if i, _ := st.find("Barky"); st.items[i].id != 40 {
		t.Error("id from the wiki")
	}
	if i, _ := st.find("Dirt"); st.items[i].id != 2 {
		t.Error("id from a seed sprite")
	}
	i, _ := st.find("Cactus")
	routes, _, _ := solve(st, defaultSettings(), i, kindItem, 1)
	if !strings.Contains(strings.Join(routes[0].Warnings, "|")+strings.Join(byID(t, routes, "splice_simple").Warnings, "|"), "During Mutant Kitchen") {
		t.Error("the event condition is not in the warnings")
	}
}

// naive is the solver without its memo: slow but plainly right.
func (s *solver) naive(i int, k kind, n int64) *plan {
	best := s.market(i, k, n)
	if s.onPath[i] || len(s.path) >= maxDepth {
		return best
	}
	options := []*plan{}
	if k == kindSeed {
		if !s.st.items[i].breakable() {
			return best
		}
		options = append(options, s.breakPlan(i, n))
	} else if s.st.prices[i][kindSeed] != nil {
		options = append(options, s.plantPlan(i, n))
	}
	s.push(i)
	for _, r := range s.st.recipes[i] {
		options = append(options, s.splicePlan(r, k, n, s.naive))
	}
	s.pop()
	for _, p := range options {
		if p.cost.compare(best.cost) < 0 {
			best = p
		}
	}
	return best
}

func TestAgainstNaiveSolver(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for round := range 400 {
		w := &world{}
		size := 4 + rng.Intn(5)
		name := func(i int) string { return fmt.Sprintf("Item %c", 'A'+i) }
		for i := range size {
			it := w.item(name(i), 2*i+2, 1+rng.Intn(9))
			it.MaxDrop = []int{1, 4, 8}[rng.Intn(3)]
			it.Clothing = rng.Intn(6) == 0
			for _, suffix := range []string{"", " Seed"} {
				if rng.Intn(5) < 2 {
					w.price(name(i)+suffix, float64(1+rng.Intn(400))/20)
				}
			}
		}
		for i := range size {
			if rng.Intn(4) > 0 {
				w.recipe(name(i), name(rng.Intn(size)), name(rng.Intn(size))) // loops welcome
			}
		}
		st := w.state()
		fast := newSolver(st, 4)
		for i := range st.items {
			for _, k := range []kind{kindItem, kindSeed} {
				n := int64(1 + rng.Intn(30))
				a, b := fast.need(i, k, n), newSolver(st, 4).naive(i, k, n)
				if a.cost.compare(b.cost) != 0 {
					t.Fatalf("round %d, %s x%d: %+v, naive %+v", round, st.fullName(i, k), n, a.cost, b.cost)
				}
			}
		}
	}
}

func realState(tb testing.TB) *state {
	data, err := loadBundle(os.DirFS("../data"))
	if err != nil {
		tb.Skip("no bundled data: ", err)
	}
	return buildState(sources{bundle: data, now: testNow})
}

// TestRealData solves every bundled item with made-up prices and checks the sums of every route.
func TestRealData(t *testing.T) {
	st := realState(t)
	rng := rand.New(rand.NewSource(2))
	for i := range st.items {
		if rng.Intn(3) > 0 {
			st.prices[i][kindSeed] = &price{PriceRow: PriceRow{Unit: float64(1+rng.Intn(500)) / 100, Window: "7 days"}, conf: confHigh}
		}
		if rng.Intn(3) == 0 {
			st.prices[i][kindItem] = &price{PriceRow: PriceRow{Unit: float64(1+rng.Intn(5000)) / 100, Window: "7 days"}, conf: confHigh}
		}
	}
	biggest, slowest, slowName := slices.Max(st.sccSize), time.Duration(0), ""
	for i := range st.items {
		if len(st.recipes[i]) == 0 {
			continue
		}
		for _, k := range []kind{kindItem, kindSeed} {
			start := time.Now()
			routes, rec, _ := solve(st, defaultSettings(), i, k, 10000)
			if d := time.Since(start); d > slowest {
				slowest, slowName = d, st.fullName(i, k)
			}
			for _, r := range routes {
				var sum int64
				for _, l := range r.Shopping {
					sum += l.TotalWL
				}
				if sum != r.TotalWL || float64(sum) < r.TotalExactWL-1e-3 {
					t.Fatalf("%s %s: lines add up to %d, total %d", st.fullName(i, k), r.ID, sum, r.TotalWL)
				}
			}
			if rec >= 0 && len(routes[rec].Missing) > 0 {
				t.Fatalf("%s: incomplete route recommended", st.fullName(i, k))
			}
		}
	}
	t.Logf("%d items, %d recipes, largest loop %d, tallest %d, slowest %s (%v)", len(st.items), st.recipeCount, biggest, slices.Max(st.height), slowName, slowest)
	if slowest > 500*time.Millisecond { // generous: the race detector is slow
		t.Errorf("%s took %v", slowName, slowest)
	}
}

func TestRealDataWithoutPrices(t *testing.T) {
	st := realState(t)
	start := time.Now()
	for i := range st.items {
		for _, k := range []kind{kindItem, kindSeed} {
			solve(st, defaultSettings(), i, k, 10000)
		}
	}
	t.Logf("all items without any price: %v", time.Since(start))
}

func TestGoalWeighsWork(t *testing.T) {
	// Acid for 1 WL less than buying: 1 tree = (1+20) units of work.
	w := acidWorld()
	w.rows = nil
	w.price("Acid", 10)
	w.price("Cactus Seed", 4)
	w.price("Plumbing Seed", 3) // splice 7, saves 3 WL; work 1.05 balanced, 5.25 easiest
	for goal, want := range map[string]string{"cheapest": "splice_simple", "balanced": "splice_simple", "easiest": "buy"} {
		w.goal = goal
		routes, rec, v := w.solve(t, "Acid", 1)
		if routes[rec].ID != want {
			t.Errorf("%s: %s %+v", goal, routes[rec].ID, v)
		}
		if goal == "easiest" && !strings.Contains(v.Reason, "would save 3 WL, but takes 1 tree") {
			t.Errorf("%+v", v)
		}
	}
}
