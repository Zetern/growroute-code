package core

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The Tools screen: timers, price alerts, the worth of a list of items, what is profitable to grow, harmonic
// crystals and the farm planner. All of it is arithmetic on the prices and recipes the app already has.

// Timer rings when trees are grown or something can be collected again.
type Timer struct {
	ID    int64     `json:"id"`
	Label string    `json:"label"`
	Icon  string    `json:"icon"`
	Start time.Time `json:"start"`
	At    time.Time `json:"at"`
	Again int64     `json:"again"` // seconds, for starting it once more
	Told  bool      `json:"told"`
}

// Alert waits for a price.
type Alert struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Below bool    `json:"below"`
	WL    float64 `json:"wl"`
	Told  bool    `json:"told"`
}

// Amount is a number of one item.
type Amount struct {
	Name string `json:"name"`
	Qty  int64  `json:"qty"`
}

type toolboxData struct {
	Version int                `json:"version"`
	LastID  int64              `json:"last_id"`
	Timers  []Timer            `json:"timers"`
	Alerts  []Alert            `json:"alerts"`
	Own     []Amount           `json:"own"`
	Worth   map[string]float64 `json:"worth"` // by day, of the user's items
}

type toolbox struct {
	mu   sync.Mutex
	data toolboxData
}

const (
	maxTimers = 50
	maxAlerts = 50
	maxOwn    = 300
	worthDays = 60
)

// providers can be collected again after this time, from the Growtopia Wiki.
var providers = []struct {
	name string
	sec  int64
}{
	{"ATM Machine", 22 * 3600}, {"Awkward Friendly Unicorn", 7 * 86400}, {"Balloon Filling Station", 55 * 60}, {"Buffalo", 86400},
	{"Building Blocks Machine", 86400}, {"Chicken", 86400}, {"Coffee Maker", 86400}, {"Cow", 86400},
	{"Science Station", 12 * 3600}, {"Sheep", 3 * 86400}, {"Star Tool Droid", 5 * 86400}, {"Surgical Tool Bag", 5 * 86400},
	{"Tackle Box", 2 * 86400}, {"Tea Set", 86400}, {"Well", 86400},
}

func (s *state) unit(name string) (*price, string) {
	i, k, ok := s.resolve(name)
	if !ok {
		return nil, ""
	}
	return s.prices[i][k], s.icon(i, k)
}

func (l *Alert) hit(p *price) bool {
	return p != nil && (l.Below && p.Unit <= l.WL+1e-9 || !l.Below && p.Unit >= l.WL-1e-9)
}

// ---- ringing ----

func (a *App) watchToolbox(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var game gameWatch
	for {
		a.checkToolbox()
		a.checkGame(&game)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// checkToolbox tells about timers that are over and prices that were reached, once each.
func (a *App) checkToolbox() {
	now, st := a.now(), a.st.Load()
	b := &a.box
	b.mu.Lock()
	defer b.mu.Unlock()
	changed := false
	tell := func(id string, v SurgeryView) {
		changed = true
		if a.cfg.Surgery != nil {
			a.cfg.Surgery.Notice(id, v)
		}
		a.alert(capital(strings.ToLower(v.Label))+": "+v.Advice.Tool, v.Advice.Why)
	}
	for i := range b.data.Timers {
		if t := &b.data.Timers[i]; !t.Told && !now.Before(t.At) {
			t.Told = true
			why := "The time is up."
			if late := now.Sub(t.At); late > time.Minute {
				why = "Ready since " + duration(int64(late.Seconds())) + " ago."
			}
			tell("t"+strconv.FormatInt(t.ID, 10), SurgeryView{Found: true, Label: "READY", Advice: Advice{Tool: t.Label, Why: why}, Facts: "Start it again in GrowRoute, Tools"})
		}
	}
	for i := range b.data.Alerts {
		l := &b.data.Alerts[i]
		p, _ := st.unit(l.Name)
		if p == nil {
			continue
		}
		hit := l.hit(p)
		if hit && !l.Told {
			word := "You wanted to know at " + priceText(l.WL) + " or more."
			if l.Below {
				word = "You wanted to know at " + priceText(l.WL) + " or less."
			}
			tell("a"+strconv.FormatInt(l.ID, 10), SurgeryView{Found: true, Label: "PRICE ALERT", Advice: Advice{Tool: l.Name, Why: "Now " + priceText(p.Unit) + ". " + word}, Facts: "Asking price in recent trade ads"})
		}
		changed = changed || hit != l.Told
		l.Told = hit
	}
	if len(b.data.Own) > 0 {
		day, _ := gameDay(now)
		_, total, _ := st.worth(b.data.Own)
		if b.data.Worth == nil {
			b.data.Worth = map[string]float64{}
		}
		if old, ok := b.data.Worth[day]; !ok || math.Abs(old-total) > 0.005 {
			b.data.Worth[day], changed = total, true
		}
		for len(b.data.Worth) > worthDays {
			delete(b.data.Worth, slices.Min(sortedKeys(b.data.Worth)))
		}
	}
	if changed {
		a.saveToolbox()
	}
}

// saveToolbox needs b.mu.
func (a *App) saveToolbox() {
	a.box.data.Version = 1
	a.save("tools.json", a.box.data)
}

func (a *App) toolsReady() (n int) {
	a.box.mu.Lock()
	defer a.box.mu.Unlock()
	now := a.now()
	for _, t := range a.box.data.Timers {
		if !now.Before(t.At) {
			n++
		}
	}
	for _, l := range a.box.data.Alerts {
		if l.Told {
			n++
		}
	}
	return n
}

// ---- the lists ----

// WorthLine is one item of a list with its price.
type WorthLine struct {
	Name  string   `json:"name"`
	Icon  string   `json:"icon"`
	Qty   int64    `json:"qty"`
	Unit  *float64 `json:"unit"`
	Total float64  `json:"total"`
	Rough bool     `json:"rough"`
}

func (s *state) worth(list []Amount) (lines []WorthLine, total float64, unknown int) {
	lines = []WorthLine{}
	for _, n := range list {
		p, icon := s.unit(n.Name)
		l := WorthLine{Name: n.Name, Icon: icon, Qty: n.Qty}
		if p == nil {
			unknown++
		} else {
			l.Unit, l.Total, l.Rough = ptr(round6(p.Unit)), round6(p.Unit*float64(n.Qty)), p.conf == confLow
			total += p.Unit * float64(n.Qty)
		}
		lines = append(lines, l)
	}
	return lines, round6(total), unknown
}

// clean checks a list from the user and gives the items their right names.
func (s *state) clean(list []Amount) ([]Amount, error) {
	out := []Amount{}
	for _, n := range list {
		i, k, ok := s.resolve(n.Name)
		if !ok {
			return nil, errors.New("no item is called " + strconv.Quote(n.Name))
		}
		if n.Qty < 1 || n.Qty > maxQty*100 {
			return nil, fmt.Errorf("the amount must be from 1 to %s", count(maxQty*100))
		}
		out = append(out, Amount{s.fullName(i, k), n.Qty})
	}
	return out, nil
}

func (a *App) handleWorth(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []Amount `json:"items"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Items) > maxOwn {
		fail(w, 400, "the list could not be read")
		return
	}
	st := a.st.Load()
	list, err := st.clean(body.Items)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	lines, total, unknown := st.worth(list)
	writeJSON(w, 200, map[string]any{"lines": lines, "total": total, "unknown": unknown})
}

func (a *App) handleTools(w http.ResponseWriter, r *http.Request) {
	b, st := &a.box, a.st.Load()
	if r.Method == http.MethodPost {
		var body struct {
			Do      string  `json:"do"`
			ID      int64   `json:"id"`
			Name    string  `json:"name"`
			Qty     int64   `json:"qty"`
			Minutes float64 `json:"minutes"`
			WL      float64 `json:"wl"`
			Below   bool    `json:"below"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Name) > 200 || math.IsNaN(body.WL) || math.IsNaN(body.Minutes) {
			fail(w, 400, "the change could not be read")
			return
		}
		b.mu.Lock()
		err := a.changeTools(st, body.Do, body.ID, squash(body.Name), body.Qty, body.Minutes, body.WL, body.Below)
		if err == nil {
			a.saveToolbox()
		}
		b.mu.Unlock()
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		a.checkToolbox()
	}
	type alertView struct {
		Alert
		Icon string   `json:"icon"`
		Now  *float64 `json:"now"`
	}
	type provider struct {
		Name string `json:"name"`
		Icon string `json:"icon"`
		Sec  int64  `json:"sec"`
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	timers := append([]Timer{}, b.data.Timers...)
	slices.SortStableFunc(timers, func(x, y Timer) int { return x.At.Compare(y.At) })
	alerts, ready := []alertView{}, []provider{}
	for _, l := range b.data.Alerts {
		p, icon := st.unit(l.Name)
		v := alertView{Alert: l, Icon: icon}
		if p != nil {
			v.Now = ptr(round6(p.Unit))
		}
		alerts = append(alerts, v)
	}
	for _, p := range providers {
		_, icon := st.unit(p.name)
		ready = append(ready, provider{p.name, icon, p.sec})
	}
	lines, total, unknown := st.worth(b.data.Own)
	slices.SortStableFunc(lines, func(x, y WorthLine) int { return cmp.Compare(y.Total, x.Total) })
	days := []map[string]any{}
	for _, d := range sortedKeys(b.data.Worth) {
		days = append(days, map[string]any{"day": d, "wl": b.data.Worth[d]})
	}
	writeJSON(w, 200, map[string]any{"now": a.now(), "timers": timers, "alerts": alerts, "providers": ready,
		"own": map[string]any{"lines": lines, "total": total, "unknown": unknown, "days": days}})
}

func (a *App) changeTools(st *state, do string, id int64, name string, qty int64, minutes, wl float64, below bool) error {
	d := &a.box.data
	now := a.now()
	unsay := func(kind string) {
		if a.cfg.Surgery != nil {
			a.cfg.Surgery.Notice(kind+strconv.FormatInt(id, 10), SurgeryView{})
		}
	}
	at := slices.IndexFunc(d.Timers, func(t Timer) bool { return t.ID == id })
	switch do {
	case "trees", "provider", "timer":
		if len(d.Timers) >= maxTimers {
			return errors.New("that is enough timers. Remove some first")
		}
		t := Timer{Label: name, Start: now}
		switch do {
		case "trees":
			i, k, ok := st.resolve(name)
			if !ok {
				return errors.New("no item is called " + strconv.Quote(name))
			}
			if st.items[i].grow <= 0 {
				return errors.New("I don't know how long " + st.items[i].name + " grows. Set the time yourself")
			}
			t.Label, t.Icon, t.Again = st.items[i].name+" trees", st.icon(i, kindItem), st.items[i].grow
			_ = k
		case "provider":
			p := slices.IndexFunc(providers, func(p struct {
				name string
				sec  int64
			}) bool {
				return p.name == name
			})
			if p < 0 {
				return errors.New("unknown provider")
			}
			_, t.Icon = st.unit(name)
			t.Again = providers[p].sec
		default:
			if minutes < 1 || minutes > 60*24*60 {
				return errors.New("the time must be from 1 minute to 60 days")
			}
			if t.Label == "" {
				t.Label = "Timer"
			}
			t.Label, t.Again = string([]rune(t.Label)[:min(len([]rune(t.Label)), 40)]), int64(minutes*60)
		}
		d.LastID++
		t.ID, t.At = d.LastID, now.Add(time.Duration(t.Again)*time.Second)
		d.Timers = append(d.Timers, t)
	case "again":
		if at < 0 {
			return errors.New("this timer is gone")
		}
		t := &d.Timers[at]
		t.Start, t.At, t.Told = now, now.Add(time.Duration(t.Again)*time.Second), false
		unsay("t")
	case "untimer":
		if at >= 0 {
			d.Timers = slices.Delete(d.Timers, at, at+1)
		}
		unsay("t")
	case "alert":
		i, k, ok := st.resolve(name)
		switch {
		case !ok:
			return errors.New("no item is called " + strconv.Quote(name))
		case wl <= 0 || wl > 1e9:
			return errors.New("the price must be more than 0 WL")
		case len(d.Alerts) >= maxAlerts:
			return errors.New("that is enough alerts. Remove some first")
		}
		d.LastID++
		d.Alerts = append(d.Alerts, Alert{ID: d.LastID, Name: st.fullName(i, k), Below: below, WL: wl})
	case "unalert":
		d.Alerts = slices.DeleteFunc(d.Alerts, func(l Alert) bool { return l.ID == id })
		unsay("a")
	case "own": // 0 removes it
		i, k, ok := st.resolve(name)
		if ok {
			name = st.fullName(i, k)
		}
		here := slices.IndexFunc(d.Own, func(n Amount) bool { return n.Name == name })
		switch {
		case qty == 0:
			if here >= 0 {
				d.Own = slices.Delete(d.Own, here, here+1)
			}
			return nil
		case !ok:
			return errors.New("no item is called " + strconv.Quote(name))
		case qty < 0 || qty > maxQty*100:
			return fmt.Errorf("the amount must be from 1 to %s", count(maxQty*100))
		case here >= 0:
			d.Own[here].Qty = qty
		case len(d.Own) >= maxOwn:
			return errors.New("the list is full")
		default:
			d.Own = append(d.Own, Amount{name, qty})
		}
	default:
		return errors.New("unknown change")
	}
	return nil
}

// ---- profit ----

// Profit is one thing that is worth growing and selling.
type Profit struct {
	Name    string  `json:"name"`
	Icon    string  `json:"icon"`
	How     string  `json:"how"`
	Cost    float64 `json:"cost"`
	Income  float64 `json:"income"`
	Profit  float64 `json:"profit"`
	Blocks  int64   `json:"blocks"`
	Unit    float64 `json:"unit"`
	Grow    int64   `json:"grow"`
	Sellers int     `json:"sellers"`
}

const (
	sellAt     = 0.8 // of the asking price: what a quick sale brings
	minSellers = 10
)

// profits ranks what a round of trees earns. Only prices with enough recent offers count, because one odd ad
// would otherwise win. Clothes are left out: nobody buys hundreds of the same hat. So
// are items of rarity 1 and 2, mostly special ones whose growing time and harvest do not follow the rule.
func (s *state) profits(bps float64, trees, budget, maxGrow int64) []Profit {
	good := func(p *plan) bool {
		for p.method == mBreak {
			p = p.children[0]
		}
		pr := s.prices[p.item][p.kind]
		return p.method == mFree || p.method == mBuy && pr.conf >= confMedium
	}
	v := newSolver(s, bps)
	// The cheaper of buying the seeds and breaking blocks for them.
	get := func(i int, k kind, n int64) *plan {
		best := v.market(i, k, n)
		if k == kindSeed && s.items[i].breakable() {
			if b := v.breakPlan(i, n); good(b) && (!good(best) || b.cost.wl < best.cost.wl) {
				best = b
			}
		}
		return best
	}
	out := []Profit{}
	for i := range s.items {
		it, p := &s.items[i], s.prices[i][kindItem]
		if p == nil || p.conf < confMedium || p.fixed || p.Accounts < minSellers || it.clothing || it.rarity < 3 || it.grow <= 0 || it.isSeedItself() || maxGrow > 0 && it.grow > maxGrow {
			continue
		}
		blocks := int64(float64(trees) * it.yield())
		income := math.Floor(float64(blocks)*p.Unit*sellAt + 1e-7)
		var best *Profit
		try := func(cost int64, how string) {
			if gain := income - float64(cost); (budget <= 0 || cost <= budget) && gain >= 1 && (best == nil || gain > best.Profit) {
				best = &Profit{it.name, s.icon(i, kindItem), how, float64(cost), income, gain, blocks, round6(p.Unit), it.grow, p.Accounts}
			}
		}
		word := func(p *plan) string {
			if p.method == mBreak {
				return "seeds from breaking " + count(p.blocks) + " " + s.items[p.item].name
			}
			return count(p.n) + " " + s.fullName(p.item, p.kind)
		}
		if a := get(i, kindSeed, trees); good(a) && a.method != mBreak {
			try(a.cost.wl, "Plant "+word(a))
		}
		for _, r := range s.recipes[i] {
			if r.odds > 1 {
				continue
			}
			if a, b := get(r.a, r.aKind, trees), get(r.b, r.bKind, trees); good(a) && good(b) {
				try(a.cost.wl+b.cost.wl, "Splice "+word(a)+" + "+word(b))
			}
		}
		if best != nil {
			out = append(out, *best)
		}
	}
	slices.SortStableFunc(out, func(x, y Profit) int { return cmp.Compare(y.Profit, x.Profit) })
	return out[:min(len(out), 60)]
}

// numbers reads whole numbers from the address; a missing one is 0.
func numbers(r *http.Request, most int64, names ...string) ([]int64, bool) {
	var out []int64
	for _, n := range names {
		v := int64(0)
		if s := r.URL.Query().Get(n); s != "" {
			var err error
			if v, err = strconv.ParseInt(s, 10, 64); err != nil || v < 0 || v > most {
				return nil, false
			}
		}
		out = append(out, v)
	}
	return out, true
}

func (a *App) handleProfit(w http.ResponseWriter, r *http.Request) {
	n, ok := numbers(r, 1e9, "trees", "budget", "hours")
	if !ok || n[0] < 1 || n[0] > maxQty {
		fail(w, 400, fmt.Sprintf("the number of trees must be from 1 to %s", count(maxQty)))
		return
	}
	writeJSON(w, 200, a.st.Load().profits(a.currentSettings().BlocksPerSeed, n[0], n[1], n[2]*3600))
}

// ---- crystals ----

func (a *App) handleCrystals(w http.ResponseWriter, r *http.Request) {
	type line struct {
		Name  string   `json:"name"`
		Icon  string   `json:"icon"`
		Gives int64    `json:"gives"`
		Need  [5]int64 `json:"need"`
		Cost  *float64 `json:"cost"`
		Worth *float64 `json:"worth"`
		Rough bool     `json:"rough"`
	}
	st := a.st.Load()
	var base []WorthLine
	for _, n := range crystalNames {
		l, _, _ := st.worth([]Amount{{n, 1}})
		base = append(base, l...)
	}
	out := []line{}
	for _, c := range crystalRecipes {
		p, icon := st.unit(c.name)
		l := line{Name: c.name, Icon: icon, Gives: c.gives, Need: c.need}
		sum, known := 0.0, true
		for i, n := range c.need {
			if n > 0 && base[i].Unit == nil {
				known = false
			} else if n > 0 {
				sum += float64(n) * *base[i].Unit
				l.Rough = l.Rough || base[i].Rough
			}
		}
		if known {
			l.Cost = ptr(round6(sum))
		}
		if p != nil {
			l.Worth = ptr(round6(p.Unit * float64(c.gives)))
			l.Rough = l.Rough || p.conf == confLow
		}
		out = append(out, l)
	}
	writeJSON(w, 200, map[string]any{"crystals": base, "recipes": out})
}

// ---- farm ----

func (a *App) handleFarm(w http.ResponseWriter, r *http.Request) {
	st, i, _, trees, ok := a.wanted(w, r)
	if !ok {
		return
	}
	it := &st.items[i]
	if it.grow <= 0 || !it.breakable() {
		fail(w, 400, it.name+" does not grow on trees, or I don't know its growing time")
		return
	}
	blocks := int64(float64(trees) * it.yield())
	out := map[string]any{"name": it.name, "icon": st.icon(i, kindItem), "trees": trees, "grow": it.grow, "blocks": blocks,
		"seeds": int64(float64(blocks) / a.currentSettings().BlocksPerSeed)}
	if it.rarity > 0 {
		each := int64(1 + it.rarity/5)
		out["rarity"], out["points"] = it.rarity, trees*int64(it.rarity)
		out["xp"] = each * (trees + blocks)
	}
	if p := st.prices[i][kindSeed]; p != nil {
		out["seed_cost"] = ceilWL(float64(trees) * p.Unit)
	}
	if p := st.prices[i][kindItem]; p != nil {
		out["block_worth"] = math.Floor(float64(blocks)*p.Unit + 1e-7)
	}
	writeJSON(w, 200, out)
}
