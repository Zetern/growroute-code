package core

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"
)

const (
	maxDepth      = 20
	maxPlanStates = 300_000 // safety net for odd data; the real graph needs a few thousand
	maxTreeNodes  = 1500

	stageWork = 20   // waiting for one more generation of trees, in trees
	blockWork = 0.25 // breaking one bought block, in trees
)

type method uint8

const (
	mBuy method = iota
	mFree
	mMissing
	mBreak
	mPlant
	mSplice
)

func (m method) String() string {
	return [...]string{"buy", "free", "missing", "break", "plant", "splice"}[m]
}

func (m method) made() bool { return m >= mBreak }

// cost orders plans: complete before incomplete, then money paid plus the value of the work, exact money, splices.
type cost struct {
	missing int64
	wl      int64
	exact   float64
	splices int64
	work    float64 // the player's work, already in WL
}

func (c cost) plus(o cost) cost {
	return cost{c.missing + o.missing, c.wl + o.wl, c.exact + o.exact, c.splices + o.splices, c.work + o.work}
}

func (c cost) compare(o cost) int {
	if r := cmp.Compare(c.missing, o.missing); r != 0 {
		return r
	}
	if x, y := float64(c.wl)+c.work, float64(o.wl)+o.work; math.Abs(x-y) > 1e-9*(1+math.Abs(x)) {
		return cmp.Compare(x, y)
	}
	if math.Abs(c.exact-o.exact) > 1e-9*(1+math.Abs(c.exact)) {
		return cmp.Compare(c.exact, o.exact)
	}
	return cmp.Compare(c.splices, o.splices)
}

// plan is one way to get n of an item. Plans are immutable and shared between parents.
type plan struct {
	item     int
	kind     kind
	n        int64
	method   method
	trees    int64 // planted, for plant and splice
	blocks   int64 // broken, for break
	rec      *recipe
	children []*plan
	cost     cost
	grow     int64 // seconds until everything is grown, longest chain
}

// ceilWL rounds up and forgives floating point noise (30 x 0.1 is 3, not 4).
func ceilWL(x float64) int64 { return int64(math.Ceil(x - 1e-7 - 1e-12*math.Abs(x))) }

type solver struct {
	st     *state
	bps    float64 // blocks per seed
	rate   float64 // WL per unit of work
	path   []int
	onPath map[int]bool
	memo   map[planKey]*plan
}

type planKey struct {
	item  int
	kind  kind
	n     int64
	depth int    // depth left, capped at the height of the item
	loop  string // items of the same loop that are already on the path
}

func newSolver(st *state, blocksPerSeed float64) *solver {
	return &solver{st: st, bps: blocksPerSeed, onPath: map[int]bool{}, memo: map[planKey]*plan{}}
}

// market is what you can get without growing anything: buy it, find it for free, or nothing.
func (s *solver) market(i int, k kind, n int64) *plan {
	p := &plan{item: i, kind: k, n: n}
	if pr := s.st.prices[i][k]; pr != nil {
		exact := float64(n) * pr.Unit
		p.method, p.cost = mBuy, cost{wl: ceilWL(exact), exact: exact}
		return p
	}
	if s.st.items[i].free && s.st.pricedCount > 0 {
		p.method = mFree
		return p
	}
	p.method, p.cost.missing = mMissing, 1
	return p
}

func (s *solver) blocksFor(seeds int64) int64 { return ceilWL(float64(seeds) * s.bps) }

// treesFor gives the number of trees needed for n of an item or its seed.
func (s *solver) treesFor(i int, k kind, n int64) int64 {
	need := float64(n)
	if k == kindSeed {
		need *= s.bps
	}
	return max(1, ceilWL(need/s.st.items[i].yield()))
}

func (s *solver) breakPlan(i int, n int64) *plan {
	blocks := s.blocksFor(n)
	c := s.market(i, kindItem, blocks)
	total := c.cost
	total.work += s.rate * blockWork * float64(blocks)
	return &plan{item: i, kind: kindSeed, n: n, method: mBreak, blocks: blocks, children: []*plan{c}, cost: total}
}

func (s *solver) plantPlan(i int, n int64) *plan {
	trees := s.treesFor(i, kindItem, n)
	c := s.market(i, kindSeed, trees)
	total := c.cost
	total.work += s.rate * (float64(trees) + stageWork)
	return &plan{item: i, kind: kindItem, n: n, method: mPlant, trees: trees, children: []*plan{c}, cost: total, grow: s.st.items[i].grow}
}

// splicePlan grows item r.result from its two ingredients; get decides how each ingredient is obtained.
func (s *solver) splicePlan(r *recipe, k kind, n int64, get func(i int, k kind, n int64) *plan) *plan {
	trees := s.treesFor(r.result, k, n) * r.odds
	a, b := get(r.a, r.aKind, trees), get(r.b, r.bKind, trees)
	c := a.cost.plus(b.cost)
	c.splices++
	c.work += s.rate * (float64(trees) + stageWork)
	return &plan{item: r.result, kind: k, n: n, method: mSplice, trees: trees, rec: r, children: []*plan{a, b}, cost: c,
		grow: s.st.items[r.result].grow + max(a.grow, b.grow)}
}

func (s *solver) push(i int) { s.path = append(s.path, i); s.onPath[i] = true }
func (s *solver) pop() {
	s.onPath[s.path[len(s.path)-1]] = false
	s.path = s.path[:len(s.path)-1]
}

// loopKey names the path items that can influence the plan of i. Only members of the same loop can:
// any other path item is unreachable from i.
func (s *solver) loopKey(i int) string {
	c := s.st.scc[i]
	if s.st.sccSize[c] == 1 {
		return ""
	}
	var ids []int
	for _, p := range s.path {
		if s.st.scc[p] == c {
			ids = append(ids, p)
		}
	}
	slices.Sort(ids)
	var b []byte
	for _, id := range ids {
		b = binary.AppendUvarint(b, uint64(id))
	}
	return string(b)
}

// need is the cheapest way to get n of an ingredient.
func (s *solver) need(i int, k kind, n int64) *plan {
	left := maxDepth - len(s.path)
	if s.onPath[i] || left <= 0 || len(s.memo) > maxPlanStates {
		return s.market(i, k, n)
	}
	key := planKey{i, k, n, min(left, s.st.height[i]), s.loopKey(i)}
	if p, ok := s.memo[key]; ok {
		return p
	}
	best := s.market(i, k, n)
	try := func(p *plan) {
		if p.cost.compare(best.cost) < 0 {
			best = p
		}
	}
	it := &s.st.items[i]
	canGrow := true
	if k == kindSeed {
		if canGrow = it.breakable(); canGrow {
			try(s.breakPlan(i, n))
		}
	} else if s.st.prices[i][kindSeed] != nil { // planting counts for bought seeds only
		try(s.plantPlan(i, n))
	}
	if canGrow {
		s.push(i)
		for _, r := range s.st.recipes[i] {
			try(s.splicePlan(r, k, n, s.need))
		}
		s.pop()
	}
	s.memo[key] = best
	return best
}

// ---- routes ----

type namedPlan struct {
	id, title string
	plan      *plan
}

// plans lists the possible routes for the requested item itself.
func (s *solver) plans(i int, k kind, n int64) []namedPlan {
	var out []namedPlan
	it := &s.st.items[i]
	m := s.market(i, k, n)
	switch m.method {
	case mBuy:
		out = append(out, namedPlan{"buy", "Buy it", m})
	case mFree:
		out = append(out, namedPlan{"break", "Get it for free", m})
	}
	if k == kindSeed {
		if !it.breakable() {
			return out
		}
		if p := s.breakPlan(i, n); p.cost.missing == 0 && m.method != mFree {
			out = append(out, namedPlan{"break", "Buy the blocks and break them", p})
		}
	} else if s.st.prices[i][kindSeed] != nil && !it.isSeedItself() {
		p := s.plantPlan(i, n)
		out = append(out, namedPlan{"plant", "Buy seeds and grow it", p})
	}
	var simple, deep *plan
	s.push(i)
	defer s.pop()
	for _, r := range s.st.recipes[i] {
		if p := s.splicePlan(r, k, n, s.market); simple == nil || p.cost.compare(simple.cost) < 0 {
			simple = p
		}
		if p := s.splicePlan(r, k, n, s.need); deep == nil || p.cost.compare(deep.cost) < 0 {
			deep = p
		}
	}
	if simple == nil {
		return out
	}
	out = append(out, namedPlan{"splice_simple", "Buy both seeds and splice once", simple})
	if deep.children[0].method.made() || deep.children[1].method.made() {
		out = append(out, namedPlan{"splice_deep", "Splice from cheaper parts", deep})
	}
	return out
}

// Node is one step of a route drawn as a tree.
type Node struct {
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Icon     string   `json:"icon"`
	Qty      int64    `json:"qty"`
	Method   string   `json:"method"`
	UnitWL   *float64 `json:"unit_wl"`
	TotalWL  *int64   `json:"total_wl"`
	Children []*Node  `json:"children"`
}

// ShoppingLine is one thing to buy.
type ShoppingLine struct {
	Name       string   `json:"name"`
	Icon       string   `json:"icon"`
	Qty        int64    `json:"qty"`
	UnitWL     *float64 `json:"unit_wl"`
	PriceText  string   `json:"price_text"`
	TotalWL    int64    `json:"total_wl"`
	Confidence string   `json:"confidence"`
	URL        string   `json:"url"`
	Note       string   `json:"note"`
}

// Step is one instruction for the player.
type Step struct {
	Action  string `json:"action"`
	Text    string `json:"text"`
	Icon    string `json:"icon"`
	Seconds *int64 `json:"seconds"`
}

// Route is one complete way to get the item.
type Route struct {
	ID           string         `json:"id"`
	Title        string         `json:"title"`
	TotalWL      int64          `json:"total_wl"`
	TotalExactWL float64        `json:"total_exact_wl"`
	UnitWL       float64        `json:"unit_wl"`
	SavingWL     *int64         `json:"saving_wl"`
	SavingPct    *float64       `json:"saving_pct"`
	Splices      int            `json:"splices"`
	Trees        int64          `json:"trees"`
	GrowSeconds  int64          `json:"grow_seconds"`
	Confidence   string         `json:"confidence"`
	Shopping     []ShoppingLine `json:"shopping"`
	Steps        []Step         `json:"steps"`
	Tree         *Node          `json:"tree"`
	Missing      []string       `json:"missing"`
	Warnings     []string       `json:"warnings"`

	conf int
	work float64
}

// group collects equal steps from all branches of a plan.
type group struct {
	item   int
	kind   kind
	method method
	rec    *recipe
	n      int64
	trees  int64
	blocks int64
	kids   []*group
	seen   bool
}

type groupKey struct {
	item   int
	kind   kind
	method method
	rec    *recipe
}

// merge adds up the plan so that every ingredient and every splice is counted once per use and
// appears once. The result is ordered: what is needed first comes first.
func merge(root *plan) []*group {
	var order []*plan // children before parents
	uses := map[*plan]int64{}
	var visit func(p *plan)
	visit = func(p *plan) {
		if _, ok := uses[p]; ok {
			return
		}
		uses[p] = 0
		for _, c := range p.children {
			visit(c)
		}
		order = append(order, p)
	}
	visit(root)
	uses[root] = 1
	groups := map[groupKey]*group{}
	of := func(p *plan) *group {
		k := groupKey{p.item, p.kind, p.method, p.rec}
		g := groups[k]
		if g == nil {
			g = &group{item: p.item, kind: p.kind, method: p.method, rec: p.rec}
			groups[k] = g
		}
		return g
	}
	for _, p := range slices.Backward(order) {
		g := of(p)
		g.n += p.n * uses[p]
		g.trees += p.trees * uses[p]
		g.blocks += p.blocks * uses[p]
		for _, c := range p.children {
			uses[c] += uses[p]
			if cg := of(c); !slices.Contains(g.kids, cg) {
				g.kids = append(g.kids, cg)
			}
		}
	}
	var sorted []*group
	var place func(g *group)
	place = func(g *group) {
		if g.seen {
			return
		}
		g.seen = true
		for _, k := range g.kids {
			place(k)
		}
		sorted = append(sorted, g)
	}
	place(of(root))
	return sorted
}

func ptr[T any](v T) *T { return &v }

func round6(x float64) float64 { return math.Round(x*1e6) / 1e6 }

func (s *solver) route(np namedPlan) *Route {
	st := s.st
	r := &Route{ID: np.id, Title: np.title, GrowSeconds: np.plan.grow, conf: confHigh, work: np.plan.cost.work,
		Shopping: []ShoppingLine{}, Steps: []Step{}, Missing: []string{}, Warnings: []string{}}
	groups := merge(np.plan)
	var made []Step
	var weak, notes []string
	noTime := false
	for _, g := range groups {
		it := &st.items[g.item]
		name, icon := st.fullName(g.item, g.kind), st.icon(g.item, g.kind)
		switch g.method {
		case mBuy:
			pr := st.prices[g.item][g.kind]
			exact := float64(g.n) * pr.Unit
			line := ShoppingLine{Name: name, Icon: icon, Qty: g.n, UnitWL: ptr(round6(pr.Unit)), PriceText: priceText(pr.Unit),
				TotalWL: ceilWL(exact), Confidence: confName(pr.conf), URL: pr.url()}
			if pr.conf == confLow {
				line.Note = weakReason(pr)
				weak = append(weak, name)
			}
			r.Shopping = append(r.Shopping, line)
			r.TotalWL += line.TotalWL
			r.TotalExactWL += exact
			r.conf = min(r.conf, pr.conf)
			r.Steps = append(r.Steps, Step{"buy", fmt.Sprintf("Buy %s %s (%s) for %s", count(g.n), name, line.PriceText, wlText(line.TotalWL)), icon, nil})
		case mFree:
			r.Shopping = append(r.Shopping, ShoppingLine{Name: name, Icon: icon, Qty: g.n, UnitWL: ptr(0.0), PriceText: "Free",
				Confidence: confName(confHigh), Note: freeNote})
			r.Steps = append(r.Steps, Step{"break", fmt.Sprintf("Collect %s %s for free: break it in any new world", count(g.n), name), icon, nil})
		case mMissing:
			r.Missing = append(r.Missing, name)
		case mBreak:
			made = append(made, Step{"break", fmt.Sprintf("Place and break %s %s for about %s (1 seed per %s blocks on average)",
				count(g.blocks), it.name, amount(float64(g.n), name), number(s.bps)), icon, nil})
		case mPlant, mSplice:
			r.Trees += g.trees
			block := st.icon(g.item, kindItem)
			var seconds *int64
			if it.grow > 0 {
				seconds = ptr(it.grow)
			} else {
				noTime = true
			}
			if g.method == mPlant {
				made = append(made, Step{"plant", fmt.Sprintf("Plant %s %s", count(g.trees), st.fullName(g.item, kindSeed)), st.icon(g.item, kindSeed), seconds})
			} else {
				r.Splices++
				text := fmt.Sprintf("Splice %s + %s %s", st.fullName(g.rec.a, g.rec.aKind), st.fullName(g.rec.b, g.rec.bKind), times(g.trees))
				if g.rec.odds > 1 {
					notes = append(notes, fmt.Sprintf("%s is a random result: only about 1 in %d of these trees is the right one, so %d times as many are counted", it.name, g.rec.odds, g.rec.odds))
				}
				if g.rec.note != "" {
					notes = append(notes, it.name+": "+g.rec.note)
				}
				made = append(made, Step{"splice", text, block, seconds})
			}
			right := g.trees // trees that are the wanted item
			trees := plural(g.trees, "tree")
			if g.rec != nil && g.rec.odds > 1 {
				right /= g.rec.odds
				trees = fmt.Sprintf("about %d of the %s", right, plural(g.trees, "tree"))
			}
			got := float64(right) * it.yield()
			made = append(made, Step{"harvest", fmt.Sprintf("Harvest: about %s (%s x %s on average)",
				amount(got, it.name), trees, number(it.yield())), block, nil})
			if g.kind == kindSeed {
				made = append(made, Step{"break", fmt.Sprintf("Place and break the %s for about %s (1 seed per %s blocks on average)",
					it.name, amount(got/s.bps, name), number(s.bps)), icon, nil})
			}
		}
	}
	r.Steps = append(r.Steps, made...)
	r.TotalExactWL = round6(r.TotalExactWL)
	r.UnitWL = round6(float64(r.TotalWL) / float64(np.plan.n))
	r.Confidence = confName(r.conf)
	budget := maxTreeNodes
	r.Tree = s.node(np.plan, &budget)

	if len(r.Missing) > 0 {
		r.Warnings = append(r.Warnings, "No price found for "+joinNames(r.Missing)+", so the real total is higher.")
	}
	for _, n := range notes {
		r.Warnings = append(r.Warnings, strings.TrimSuffix(n, ".")+".")
	}
	if len(weak) > 0 {
		r.Warnings = append(r.Warnings, "Few or old offers for "+joinNames(weak)+": check the price before you buy.")
	}
	if len(made) > 0 {
		r.Warnings = append(r.Warnings, "Harvests and seed drops are averages, so you may need a few more or fewer.")
	}
	if noTime {
		r.Warnings = append(r.Warnings, "The grow time of at least one tree is unknown.")
	}
	if budget <= 0 {
		r.Warnings = append(r.Warnings, "The recipe tree is too large to show in full; the shopping list is complete.")
	}
	return r
}

func (s *solver) node(p *plan, budget *int) *Node {
	*budget--
	n := &Node{Name: s.st.fullName(p.item, p.kind), Kind: p.kind.String(), Icon: s.st.icon(p.item, p.kind), Qty: p.n,
		Method: p.method.String(), Children: []*Node{}}
	if p.cost.missing == 0 {
		n.TotalWL = ptr(p.cost.wl)
		n.UnitWL = ptr(round6(p.cost.exact / float64(p.n)))
	}
	for _, c := range p.children {
		if *budget <= 0 {
			break
		}
		n.Children = append(n.Children, s.node(c, budget))
	}
	return n
}

// workOf counts the work in a plan, in trees.
func workOf(p *plan) float64 {
	w := 0.0
	switch p.method {
	case mBreak:
		w = blockWork * float64(p.blocks)
	case mPlant, mSplice:
		w = float64(p.trees) + stageWork
	}
	for _, c := range p.children {
		w += workOf(c)
	}
	return w
}

// Verdict is the one-line answer.
type Verdict struct {
	Headline string `json:"headline"`
	Reason   string `json:"reason"`
}

// solve finds, prices and ranks all routes and picks one.
func solve(st *state, set Settings, i int, k kind, n int64) (routes []*Route, recommended int, verdict Verdict) {
	s := newSolver(st, set.BlocksPerSeed)
	s.rate = set.workRate()
	routes = []*Route{}
	var buy *Route
	plans := s.plans(i, k, n)
	if s.rate > 0 {
		// Also show the lowest price there is, however much work it takes.
		bare := newSolver(st, set.BlocksPerSeed)
		lowest := func(ps []namedPlan) (best *plan) {
			for _, p := range ps {
				if p.plan.cost.missing == 0 && (best == nil || p.plan.cost.wl < best.cost.wl) {
					best = p.plan
				}
			}
			return best
		}
		known := lowest(plans)
		for _, np := range bare.plans(i, k, n) {
			if np.id == "splice_deep" && known != nil && np.plan.cost.missing == 0 && np.plan.cost.wl < known.cost.wl {
				np.plan.cost.work = s.rate * workOf(np.plan)
				plans = append(plans, namedPlan{"splice_lowest", "Lowest price, most work", np.plan})
			}
		}
	}
	for _, np := range plans {
		r := s.route(np)
		if np.id == "buy" {
			buy = r
		}
		routes = append(routes, r)
	}
	for _, r := range routes {
		if buy != nil && len(r.Missing) == 0 {
			r.SavingWL = ptr(buy.TotalWL - r.TotalWL)
			pct := 0.0
			if buy.TotalWL > 0 {
				pct = math.Round(1000*float64(buy.TotalWL-r.TotalWL)/float64(buy.TotalWL)) / 10
			}
			r.SavingPct = &pct
		}
	}
	slices.SortStableFunc(routes, func(a, b *Route) int {
		return cost{int64(len(a.Missing)), a.TotalWL, a.TotalExactWL, int64(a.Splices), a.work}.
			compare(cost{int64(len(b.Missing)), b.TotalWL, b.TotalExactWL, int64(b.Splices), b.work})
	})
	recommended, verdict = recommend(st, set, routes, buy, i, k)
	if recommended >= 0 {
		pick := routes[recommended]
		var low *Route
		for _, r := range routes {
			if len(r.Missing) == 0 && r.TotalWL < pick.TotalWL && (low == nil || r.TotalWL < low.TotalWL) {
				low = r
			}
		}
		// Worth a mention only if the money is not trivial.
		if low != nil && low.Trees > pick.Trees && !(pick == buy && low.conf == confLow) && float64(pick.TotalWL-low.TotalWL) >= max(set.MinSavingWL, float64(pick.TotalWL)*set.MinSavingPct/100) {
			takes := plural(low.Trees, "tree")
			if low.GrowSeconds > 0 {
				takes += " and " + duration(low.GrowSeconds) + " of growing"
			}
			if pick == buy {
				verdict.Reason = fmt.Sprintf("%s would save %s, but takes %s.", capital(routeWords[low.ID].gerund), wlText(pick.TotalWL-low.TotalWL), takes)
			} else {
				verdict.Reason += fmt.Sprintf(" The lowest price is about %s, but that takes %s.", wlText(low.TotalWL), takes)
			}
		}
	}
	return routes, recommended, verdict
}

func recommend(st *state, set Settings, routes []*Route, buy *Route, i int, k kind) (int, Verdict) {
	if st.pricedCount == 0 {
		return -1, Verdict{"Prices are not loaded yet", "The answer appears here as soon as today's prices are in. If this stays, check your internet connection and press refresh."}
	}
	if len(routes) == 0 {
		reason := "Nobody has listed it recently and no splicing recipe is known."
		if st.items[i].obtain != "" {
			reason = "How to get it: " + strings.TrimSuffix(st.items[i].obtain, ".") + "."
		}
		return -1, Verdict{"No price or recipe found", reason}
	}
	best := routes[0]
	if len(best.Missing) > 0 {
		return -1, Verdict{"No full price found", "There is a recipe, but nobody lists " + joinNames(best.Missing) + " right now."}
	}
	buyIndex := slices.Index(routes, buy)
	if best == buy {
		reason := "Buying is the only way with a known price."
		if len(routes) > 1 && len(routes[1].Missing) == 0 && routes[1].TotalWL == buy.TotalWL {
			reason = capital(routeWords[routes[1].ID].gerund) + " costs just as much, so buying is easier."
		} else if len(routes) > 1 && len(routes[1].Missing) == 0 {
			if next := routes[1]; next.TotalWL > buy.TotalWL {
				reason = fmt.Sprintf("Buying is the cheapest way; %s would cost about %s.", routeWords[next.ID].gerund, wlText(next.TotalWL))
			} else {
				reason = "The other ways save too little for the work they take."
			}
		} else if len(routes) > 1 {
			reason = "Buying is the only way where every price is known."
		}
		return 0, Verdict{"Buy it for " + wlText(buy.TotalWL), reason}
	}
	words := routeWords[best.ID]
	if best.Tree.Method == "free" {
		return 0, Verdict{"Get it for free", "You can break it in any new world."}
	}
	if buy == nil {
		return 0, Verdict{fmt.Sprintf("%s for about %s", words.command, wlText(best.TotalWL)), "Nobody lists it for sale right now, so you have to make it yourself."}
	}
	saving := buy.TotalWL - best.TotalWL
	pct := 100 * float64(saving) / float64(max(buy.TotalWL, 1))
	buyVerdict := func(reason string) (int, Verdict) {
		return buyIndex, Verdict{"Buy it for " + wlText(buy.TotalWL), reason}
	}
	switch {
	case saving <= 0:
		return buyVerdict(fmt.Sprintf("%s costs just as much, so buying is easier.", capital(words.gerund)))
	case float64(saving) < set.MinSavingWL || pct < set.MinSavingPct:
		return buyVerdict(fmt.Sprintf("%s would save only %s (%s%%), which is not worth the effort.", capital(words.gerund), wlText(saving), number(math.Floor(pct*10)/10)))
	case best.conf == confLow && buy.conf > confLow && pct < 40:
		return buyVerdict(fmt.Sprintf("%s looks %s cheaper, but that rests on few or old offers.", capital(words.gerund), wlText(saving)))
	}
	return 0, Verdict{fmt.Sprintf("%s for about %s (saves %s)", words.command, wlText(best.TotalWL), wlText(saving)),
		fmt.Sprintf("Buying it costs %s, so this is about %s%% cheaper.", wlText(buy.TotalWL), number(math.Round(pct)))}
}

var routeWords = map[string]struct{ command, gerund string }{
	"plant":         {"Grow it from bought seeds", "growing it from bought seeds"},
	"break":         {"Buy the blocks and break them", "buying blocks and breaking them"},
	"splice_simple": {"Splice it yourself", "splicing it yourself"},
	"splice_deep":   {"Splice it yourself", "splicing it yourself"},
	"splice_lowest": {"Splice it yourself", "splicing it yourself"},
}

// ---- words ----

func duration(sec int64) string {
	d, h, m := sec/86400, sec%86400/3600, sec%3600/60
	switch {
	case d > 0:
		return fmt.Sprintf("%dd %dh", d, h)
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%ds", sec)
}

func number(x float64) string {
	s := fmt.Sprintf("%.2f", x)
	s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	whole, frac, _ := strings.Cut(s, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if frac != "" {
		return whole + "." + frac
	}
	return whole
}

func count(n int64) string { return number(float64(n)) }

// amount writes an expected quantity with at most one decimal.
func amount(x float64, name string) string { return number(math.Round(x*10)/10) + " " + name }

func plural(n int64, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return count(n) + " " + word + "s"
}

func times(n int64) string {
	if n == 1 {
		return "once"
	}
	return count(n) + " times"
}

func capital(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func joinNames(names []string) string {
	if len(names) > 4 {
		return strings.Join(names[:3], ", ") + fmt.Sprintf(" and %d more", len(names)-3)
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// priceText writes a unit price the way players do: 8/WL, 27.5 WL, 32.5 DL, 3.8 BGL.
func priceText(unit float64) string {
	switch {
	case unit <= 0:
		return "Free"
	case unit < 1-1e-9:
		return number(math.Round(10/unit)/10) + "/WL"
	case unit < 100:
		return number(unit) + " WL"
	case unit < 10000:
		return number(unit/100) + " DL"
	}
	return number(unit/10000) + " BGL"
}

func wlText(n int64) string {
	if n <= 0 {
		return "0 WL"
	}
	return priceText(float64(n))
}

func weakReason(p *price) string {
	if p.Window == "all history" || p.Window == "" {
		return "old price: no recent offers"
	}
	return "only a few offers"
}
