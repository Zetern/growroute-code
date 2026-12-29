package core

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Live trade check: reads the trade windows and says whether the trade is fair. Like surgery help it only reads.
//
// While items are put in, the game shows pictures and numbers but no names. The names are on the next screen,
// "Trade Confirmation", which lists "You'll give:" and "You'll get:" with lines like "(5) Diamond Lock".
// That screen is where the trade is checked.

// TradeReader gives a steady view of a trade.
type TradeReader struct {
	prices func() *state
	names  map[string]string // what was read -> the item, "" if unknown
	from   *state            // the prices the names belong to

	key, next string // the reading that is shown, and a new one that waits for confirmation
	tries     int
	view      SurgeryView
	want      string // the item to mark, tradeOffer for the other player's boxes
	lastSpot  Spot
	good      time.Time

	now       tradeDeal // the confirmation screen that is open now
	nowAt     time.Time
	base      tradeDeal // the deal that later screens are compared with
	baseAt    time.Time
	partner   string
	windowAt  time.Time
	accepted  time.Time // someone pressed Accept
	mine      time.Time // the player is typing an amount
	changedAt time.Time
	serious   bool // the change came after an Accept
}

type tradeItem struct {
	name string // "" if it could not be read
	raw  string
	qty  int64
	spot Spot
}

type tradeDeal struct {
	found, noGive, noGet bool
	open                 bool // nothing was read below the list: there may be more
	give, get            []tradeItem
}

const (
	tradeGone    = 2500 * time.Millisecond
	tradeMemory  = 90 * time.Second
	tradeChanged = 6 * time.Second
	tradeMost    = 200 // of one item, the most a player can carry
	tradeOffer   = "\x00offer"
	tradeKey     = "World Key"
)

var (
	tradeRow   = regexp.MustCompile(`[(\[{]\s*([\doOlI|]{1,3})\s*[)\]}]?\s*(\S.*)$|^\W*([\doOlI|]{1,3})\s*[)\]}]\s*(\S.*)$`)
	tradeHints = []string{"selectanitem", "selectitem", "itemthentap", "thentapabove", "itemfromthe", "fromtheinventory", "theinventory", "cancel", "checkprice", "dealhaschanged"}
)

func NewTradeReader(prices func() *state) *TradeReader { return &TradeReader{prices: prices} }

// tradePart is some text that stands together on one height.
type tradePart struct {
	text       string
	x, y, w, h float64 // y is the middle
}

func (p tradePart) spot() Spot { return Spot{p.x - 0.3*p.h, p.y - 0.75*p.h, p.w + 0.6*p.h, 1.5 * p.h} }

// tradeParts puts words on one height together, because one line is sometimes read as two.
func tradeParts(words []Word) []tradePart {
	list := slices.Clone(words)
	slices.SortStableFunc(list, func(a, b Word) int { return int(math.Round(a.X - b.X)) })
	var parts []tradePart
	for _, w := range list {
		y, at := w.Y+w.H/2, -1
		for i, p := range parts {
			gap, h := w.X-(p.x+p.w), max(p.h, w.H)
			if math.Abs(p.y-y) < 0.4*h && min(p.h, w.H) > 0.45*h && gap < 1.3*h && gap > -0.6*h {
				at = i
			}
		}
		if at < 0 {
			parts = append(parts, tradePart{w.Text, w.X, y, w.W, w.H})
			continue
		}
		p := &parts[at]
		top, bottom := min(p.y-p.h/2, w.Y), max(p.y+p.h/2, w.Y+w.H)
		p.text += " " + w.Text
		p.w = max(p.x+p.w, w.X+w.W) - p.x
		p.y, p.h = (top+bottom)/2, bottom-top
	}
	slices.SortStableFunc(parts, func(a, b tradePart) int { return int(math.Round(a.y - b.y)) })
	return parts
}

// tradeHead finds a heading such as "You'll get:", forgiving one wrong letter.
func tradeHead(parts []tradePart, want string) int {
	return slices.IndexFunc(parts, func(p tradePart) bool {
		flat := letters(p.text)
		return len(flat) >= len(want)-1 && len(flat) <= len(want)+1 && edits(flat, want) <= 1
	})
}

func (r *TradeReader) item(st *state, raw string) string {
	if st != r.from || len(r.names) > 300 {
		r.names, r.from = map[string]string{}, st
	}
	name, ok := r.names[raw]
	if !ok && st != nil {
		if name, ok = st.questItem(raw, true); !ok {
			name, _ = st.questItem(strings.ReplaceAll(raw, "rn", "m"), true)
		}
		r.names[raw] = name
	}
	return name
}

func (r *TradeReader) readRow(st *state, p tradePart) (tradeItem, bool) {
	it := tradeItem{raw: strings.Trim(p.text, " .,:;"), spot: p.spot()}
	m := tradeRow.FindStringSubmatch(p.text)
	if m == nil {
		return it, false
	}
	amount, name := m[1]+m[3], strings.Trim(m[2]+m[4], " .,:;")
	it.raw = name
	if it.qty = questInt(strings.ReplaceAll(amount, "|", "1")); it.qty >= 1 && it.qty <= tradeMost {
		it.name = r.item(st, name)
	}
	return it, true
}

// readDeal reads the confirmation screen.
func (r *TradeReader) readDeal(st *state, parts []tradePart) (d tradeDeal) {
	title, give, get := tradeHead(parts, "tradeconfirmation"), tradeHead(parts, "youllgive"), tradeHead(parts, "youllget")
	if tradeHead(parts, "purchaseconfirmation") >= 0 || give < 0 && get < 0 {
		return d
	}
	head := parts[max(give, get)]
	pitch := 1.45 * head.h // from one item to the next
	left := func(p tradePart) bool { return p.x > head.x-pitch && p.x < head.x+3*pitch }
	// list reads the items between two heights. A gap that is too large means that a line was not read.
	list := func(from, to float64, strict bool) (items []tradeItem, end float64) {
		last := from
		for _, p := range parts {
			if p.y <= from+0.5*pitch || p.y >= to-0.5*pitch || !left(p) || len(letters(p.text)) < 2 {
				continue
			}
			it, ok := r.readRow(st, p)
			if !ok && strict && (p.x < head.x+pitch || p.x > head.x+2.3*pitch || p.y-last > 2.7*pitch) {
				break // the text below the list
			}
			most := 1.65
			if last == from {
				most = 2.75
			}
			if ok && p.y-last > most*pitch {
				items = append(items, tradeItem{spot: p.spot()})
			}
			items, last = append(items, it), p.y
			if strict && len(items) >= 4 {
				break
			}
		}
		if !math.IsInf(to, 1) && to-last > 2.6*pitch {
			items = append(items, tradeItem{})
		}
		return items, last
	}
	d.noGive, d.noGet = give < 0, get < 0
	to := math.Inf(1)
	if get >= 0 {
		to = parts[get].y
	}
	switch {
	case give >= 0:
		d.give, _ = list(parts[give].y, to, get < 0)
	case title >= 0 && parts[title].y < to: // the red heading was not read
		d.give, _ = list(parts[title].y, to, false)
		d.give = slices.DeleteFunc(d.give, func(it tradeItem) bool { return it.qty == 0 && it.name == "" })
		d.noGive = len(d.give) == 0
	}
	if get >= 0 {
		var end float64
		d.get, end = list(to, math.Inf(1), true)
		d.open = len(d.get) < 4 && !slices.ContainsFunc(parts, func(p tradePart) bool { return p.y > end+0.5*pitch && left(p) })
		d.noGet = len(d.get) == 0
	}
	d.found = title >= 0 || give >= 0 && get >= 0 || slices.ContainsFunc(append(slices.Clone(d.give), d.get...), func(it tradeItem) bool { return it.qty > 0 })
	return d
}

func (d *tradeDeal) clean() bool {
	bad := func(it tradeItem) bool { return it.name == "" }
	return d.found && !d.noGive && !d.noGet && !slices.ContainsFunc(d.give, bad) && !slices.ContainsFunc(d.get, bad)
}

func (d *tradeDeal) key() string {
	var sb strings.Builder
	fmt.Fprint(&sb, d.noGive, d.noGet)
	for _, side := range [][]tradeItem{d.give, d.get} {
		for _, it := range side {
			if it.name == "" {
				sb.WriteString("|?")
			} else {
				fmt.Fprint(&sb, "|", it.qty, it.name)
			}
		}
		sb.WriteString("||")
	}
	return sb.String()
}

func tradeCount(side []tradeItem, name string) (n int64) {
	for _, it := range side {
		if it.name == name {
			n += it.qty
		}
	}
	return n
}

// tradeWithin reports whether everything that was read in part is also in whole.
func tradeWithin(part, whole []tradeItem) bool {
	for _, it := range part {
		if it.name != "" && !slices.ContainsFunc(whole, func(o tradeItem) bool { return o.name == it.name && o.qty == it.qty }) {
			return false
		}
	}
	return len(part) <= len(whole)
}

// tradeWorse finds what the other player took back while you still give as much.
func tradeWorse(old, now tradeDeal) (name string, before, after int64) {
	if !old.clean() || !now.clean() {
		return "", 0, 0
	}
	for _, it := range old.give {
		if tradeCount(now.give, it.name) < tradeCount(old.give, it.name) {
			return "", 0, 0
		}
	}
	for _, it := range old.get {
		if a, b := tradeCount(old.get, it.name), tradeCount(now.get, it.name); b < a {
			return it.name, a, b
		}
	}
	return "", 0, 0
}

func tradeMoney(wl float64) string {
	n := int64(math.Round(wl))
	big, small, rest := " DL", " WL", int64(100)
	switch {
	case wl <= 0:
		return "0 WL"
	case n < 1:
		return "under 1 WL"
	case n < 100:
		return strconv.FormatInt(n, 10) + " WL"
	case n >= 10000:
		big, small, n = " BGL", " DL", int64(math.Round(wl/100))
	}
	if n%rest == 0 {
		return count(n/rest) + big
	}
	return count(n/rest) + big + " " + strconv.FormatInt(n%rest, 10) + small
}

func tradeCut(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return s
}

// judge turns a deal into the text of the box.
func (r *TradeReader) judge(st *state, d tradeDeal) (view SurgeryView, want string) {
	view = SurgeryView{Found: true, Label: "TRADE CHECK"}
	say := func(tool, why string, urgent bool) { view.Advice = Advice{tool, why, urgent} }
	if st == nil {
		say("One moment", "The prices are not loaded yet. Don't press Do The Trade before you checked.", false)
		return view, ""
	}
	var sum [2]float64
	var unread, unpriced, world, rough *tradeItem
	var unreadGive, worldGive bool
	var part [2]bool
	for n, side := range [][]tradeItem{d.give, d.get} {
		for i := range side {
			it := &side[i]
			if it.name == "" {
				if part[n] = true; unread == nil {
					unread, unreadGive = it, n == 0
				}
				continue
			}
			p, _ := st.unit(it.name)
			switch {
			case it.name == tradeKey: // a key is worth what its world is worth
				if part[n] = true; world == nil {
					world, worldGive = it, n == 0
				}
			case p == nil || p.Unit <= 0:
				if part[n] = true; unpriced == nil {
					unpriced = it
				}
			default:
				sum[n] += p.Unit * float64(it.qty)
				if p.conf == confLow && !p.fixed && rough == nil {
					rough = it
				}
			}
		}
	}
	money := func(n int, missing bool) string {
		switch {
		case missing || part[n] && sum[n] == 0:
			return "?"
		case part[n]:
			return tradeMoney(sum[n]) + " + ?"
		}
		return tradeMoney(sum[n])
	}
	view.Facts = "You give " + money(0, d.noGive) + "  ·  you get " + money(1, d.noGet)
	if name, before, after := tradeWorse(r.base, d); name != "" {
		view.Label = "TRADE CHANGED"
		short := tradeCut(name, 24)
		if after == 0 {
			say("They took items out", short+" is gone! Press Cancel if you did not agree to that.", true)
		} else {
			say("You get less now", fmt.Sprintf("%s went from %d to %d! Press Cancel if you did not agree.", short, before, after), true)
		}
		return view, name
	}
	diff, top := sum[1]-sum[0], max(sum[0], sum[1])
	switch {
	case d.noGet:
		say("Check what you get", "I can't see anything that you get. Scroll down and look before you do the trade.", false)
	case d.noGive:
		say("Can't see it all", "I can't see what you give. Scroll up so that I can check it.", false)
	case unread != nil:
		side := "you get"
		if unreadGive {
			side = "you give"
		}
		why := "I can't read one of the items " + side + ". Check it yourself."
		if len(letters(unread.raw)) > 2 {
			why = "I can't read \"" + tradeCut(unread.raw, 24) + "\" in what " + side + ". Check it yourself."
		}
		say("Can't read an item", why, false)
		return view, unread.raw
	case world != nil && worldGive:
		say("You give a world", "The World Key gives your whole world away. I can't tell what a world is worth.", false)
		return view, world.name
	case world != nil:
		say("Can't price a world", "Pay only for its name and blocks. Items inside can be stolen back by a hidden door.", false)
		return view, world.name
	case unpriced != nil:
		say("No price known", "I have no price for "+tradeCut(unpriced.name, 30)+". Look it up before you trade.", false)
		return view, unpriced.name
	case math.Abs(diff) <= 0.1*top:
		say("About fair", "Both sides are worth about the same.", false)
	case diff > 0 && sum[1] > 2*sum[0]:
		say("Good for you", "You get "+tradeMoney(diff)+" more. That is a lot: make sure the items are the right ones.", false)
	case diff > 0:
		say("Good for you", "You get "+tradeMoney(diff)+" more than you give.", false)
	default:
		say("You lose "+tradeMoney(-diff), "What you give is worth more than what you get.", -diff > 0.25*top && -diff >= 1)
		if d.open {
			view.Advice.Why += " Scroll down to see if there is more."
		}
	}
	if rough != nil && len([]rune(view.Advice.Why)) < 55 {
		view.Advice.Why += " " + tradeCut(rough.name, 20) + " is a rough price."
	} else if rough != nil {
		view.Advice.Why = tradeCut(rough.name, 28) + " has only a rough price, so check it yourself."
	}
	return view, ""
}

// tradeWindow looks for the window with the pictures. It returns the other player's name and boxes.
func tradeWindow(parts []tradePart, flat string) (partner string, box Spot, found bool) {
	hint := slices.ContainsFunc(tradeHints, func(h string) bool { return strings.Contains(flat, h) })
	for _, p := range parts {
		text := letters(p.text)
		if name, ok := strings.CutSuffix(text, "soffer"); ok && hint && len(strings.Fields(p.text)) <= 5 {
			return name, Spot{p.x - 0.5*p.h, p.y - 5.2*p.h, 18 * p.h, 4.7 * p.h}, true
		}
		if name, ok := strings.CutPrefix(text, "waitingfor"); ok && strings.Contains(flat, "inventory") && len(strings.Fields(p.text)) <= 4 {
			return name, box, true
		}
	}
	return "", box, strings.Contains(flat, "tradehowmany")
}

// Read takes one screen. mark says where to look, if ok. again asks for another look at once.
func (r *TradeReader) Read(raw string, words []Word, pic Picture, now time.Time) (view SurgeryView, mark Spot, ok, again bool) {
	flat := letters(raw)
	var st *state
	if r.prices != nil {
		st = r.prices()
	}
	var d tradeDeal
	var box Spot
	var partner, key string
	window := false
	if strings.Contains(flat, "you") || strings.Contains(flat, "offer") || strings.Contains(flat, "trade") || strings.Contains(flat, "waitingfor") {
		parts := tradeParts(words)
		d = r.readDeal(st, parts)
		if !d.found {
			partner, box, window = tradeWindow(parts, flat)
		}
	}
	if now.Sub(r.baseAt) > tradeMemory {
		r.base = tradeDeal{}
	}
	recent := now.Sub(r.good) < tradeGone
	switch {
	case d.found:
		if now.Sub(r.nowAt) >= tradeGone {
			r.now = tradeDeal{}
		}
		// Scrolling, or a line that is missed once, must not turn a full reading into a poor one.
		if r.now.clean() && (!d.clean() || d.open) && tradeWithin(d.give, r.now.give) && tradeWithin(d.get, r.now.get) {
			d = r.now.at(d)
		}
		r.nowAt = now
		look, _ := r.judge(st, d)
		key = "deal " + d.key() + look.Facts + strconv.FormatBool(look.Advice.Urgent)
	case !window && strings.Contains(flat, "dothetrade") && r.now.found && now.Sub(r.nowAt) < tradeMemory && r.view.Found && r.lookedAtDeal():
		d, key = r.now.at(tradeDeal{}), r.key // scrolled to the button
		r.nowAt = now
	case window:
		if partner != "" {
			r.now = tradeDeal{} // the last screen was closed, the next one may differ
		}
		if len(partner) >= 3 {
			if len(r.partner) >= 3 && float64(edits(partner, r.partner)) > 0.6*float64(max(len(partner), len(r.partner))) {
				r.base, r.accepted, r.changedAt = tradeDeal{}, time.Time{}, time.Time{} // another player
			}
			r.partner = partner
		}
		if strings.Contains(flat, "tradehowmany") {
			r.mine = now
		}
		if strings.Contains(flat, "tradeaccepted") {
			r.accepted = now
		}
		if strings.Contains(flat, "dealhaschanged") {
			if now.Sub(r.changedAt) > tradeChanged {
				r.serious = now.Sub(r.mine) > 4*time.Second && (now.Sub(r.accepted) < 30*time.Second || r.base.found)
			}
			r.changedAt = now
		}
		r.windowAt = now
		key = "window"
		if now.Sub(r.changedAt) < tradeChanged {
			key = "changed " + strconv.FormatBool(r.serious)
		}
	default:
		if r.view.Found && recent {
			return r.view, r.lastSpot, r.lastSpot != Spot{}, true
		}
		r.key, r.next, r.tries, r.view, r.want, r.lastSpot = "", "", 0, SurgeryView{}, "", Spot{}
		return r.view, mark, false, false
	}
	r.good = now
	if key == r.key {
		r.next, r.tries = "", 0
	} else if key != r.next {
		r.next, r.tries = key, r.tries+1
		again = r.tries <= 6 // do not hurry for ever if every look differs
	} else {
		r.key, r.next, r.tries = key, "", 0
		if d.found {
			r.view, r.want = r.judge(st, d)
			r.now = d
			if name, _, _ := tradeWorse(r.base, d); d.clean() && name == "" {
				r.base = d
			}
		} else {
			r.view, r.want = r.windowView(), ""
			if strings.HasPrefix(key, "changed") {
				r.want = tradeOffer
			}
		}
	}
	if d.found && r.base.found {
		r.baseAt = now
	}
	if !r.view.Found {
		return r.view, mark, false, again
	}
	if r.want == tradeOffer {
		mark = box
	} else if r.want != "" {
		for _, side := range [][]tradeItem{d.give, d.get} { // what you get counts more
			for _, it := range side {
				if it.spot != (Spot{}) && (it.name == r.want || it.name == "" && it.raw == r.want) {
					mark = it.spot
				}
			}
		}
	}
	r.lastSpot = mark
	return r.view, mark, mark != Spot{}, again
}

func (r *TradeReader) lookedAtDeal() bool { return strings.HasPrefix(r.key, "deal ") }

// at keeps the items of d, with the places where they are now.
func (d tradeDeal) at(seen tradeDeal) tradeDeal {
	place := func(old, now []tradeItem) []tradeItem {
		out := slices.Clone(old)
		for i := range out {
			out[i].spot = Spot{}
			for _, it := range now {
				if it.name == out[i].name && it.qty == out[i].qty {
					out[i].spot = it.spot
				}
			}
		}
		return out
	}
	d.give, d.get = place(d.give, seen.give), place(d.get, seen.get)
	return d
}

func (r *TradeReader) windowView() SurgeryView {
	view := SurgeryView{Found: true, Label: "TRADE CHECK", Facts: "Names and prices come on the last screen"}
	switch {
	case !strings.HasPrefix(r.key, "changed"):
		view.Advice = Advice{Tool: "Trade is open", Why: "These boxes have no names. I check the trade on the next screen, before you say yes."}
	case r.serious:
		view.Label = "TRADE CHANGED"
		view.Advice = Advice{"Look again!", "The deal changed late. This is how scammers swap items. Check every item and number.", true}
	default:
		view.Advice = Advice{Tool: "The deal changed", Why: "Check every item and number again before you press Accept."}
	}
	return view
}
