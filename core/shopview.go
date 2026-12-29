package core

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// Shop scanner: reads the price in a vending machine and compares it with the market. It only reads.
//
// The game writes a price in these places:
//   the buy window      "The machine contains a total of 18 Coffee. For a cost of: 1 x World Lock. You will get: 8 x Coffee"
//   the old buy window  "The machine contains 200 Coffee, on sale for 10 per World Lock."
//   the confirmation    "You'll give: (2) World Locks You'll get: (10) Coffee", or "want to pay 2 World Locks for 10 Coffee?"
//   the black label     "Coffee Vending Machine" and under it "10 per World Lock" or "3 World Locks each"

// ShopReader gives a steady view of the vending machine on screen.
type ShopReader struct {
	prices func() *state
	shown  shopDeal
	next   shopDeal // a new reading that waits for confirmation
	tries  int      // looks asked for without a result
	good   time.Time
	mark   Spot

	known   *state // the names below were looked up here
	aliases map[string]string
}

type shopKind uint8

const (
	shopNone shopKind = iota
	shopLabel
	shopWindow
	shopConfirm
	shopOwner
)

// shopDeal is what one screen says: cost World Locks for qty items.
type shopDeal struct {
	kind      shopKind
	item      string // "" if the name is not a known item
	cost, qty int64
	stock     int64 // -1 if not read
	game      string
	name      string // as it was read
	spot      Spot
}

func (d shopDeal) same(o shopDeal) bool {
	return d.kind == o.kind && d.item == o.item && d.cost == o.cost && d.qty == o.qty && (d.stock == o.stock || d.stock < 0)
}

const (
	shopGone  = 2500 * time.Millisecond
	shopTries = 4

	shopNum  = `([\dilo][\dilo,.]{0,8})`
	shopLock = `(w[o0][a-z1]{1,3}|diamond|blue\s+gem)['’]?\s*[l1i][o0p]c?k`
)

var (
	shopContains = regexp.MustCompile(`(?i)\bcontai\S*\s+(?:\S+\s+){0,4}?` + shopNum + `\s+(\S.*)`)
	shopCost     = regexp.MustCompile(`(?i)(?:^|[^\w])(` + shopNum + `\s*[x×]\s*` + shopLock + `s?)`)
	shopGet      = regexp.MustCompile(`(?i)(?:^|[^\w])` + shopNum + `\s*[x×](?:\s|$)`)
	shopGetName  = regexp.MustCompile(`(?i)\bwill\s+get\S*\s+(?:(?:\S{1,5}\s*)?[x×]\s+)?(\S.*)`)
	shopSale     = regexp.MustCompile(`(?i)\bsale\s+for\s+(?:(` + shopNum + `\s+per\s+` + shopLock + `)|(` + shopNum + `\s+` + shopLock + `s?\S?\s+ea))`)
	shopPay      = regexp.MustCompile(`(?i)\bwant\s+to\s+pay\s+(` + shopNum + `\s+` + shopLock + `s?)\S?\s+for\s+` + shopNum + `\s+(\S[^?]*)`)
	shopGetHead  = regexp.MustCompile(`(?i)\by\S{1,3}.?ll\s+get\S*\s+`)
	shopGive     = regexp.MustCompile(`(?i)(?:^|\s)(\(?` + shopNum + `\)?\s+` + shopLock + `s?)(\S?\s+ea)?`)
	shopGetItem  = regexp.MustCompile(`(?i)^(?:\S{1,2}\s+)?[({\[]?` + shopNum + `[)}\]]?\s+(\S.*)`)
	shopNameEnd  = regexp.MustCompile(`(?i)\W*\b(?:for\s+a\s+cost|on\s+sale|you\s+(?:will|have)|value\s+check|how\s+man|are\s+you|empty\s+the|cancel)\b.*`)
	shopStop     = regexp.MustCompile(`\s*[.,•?!—].*`)
	shopScrap    = regexp.MustCompile(`^(?:[^\d]{1,2}|.*[^\pL\d'’()-].*)$`)
	shopVend     = regexp.MustCompile(`(?i)^(.*?)\s*\b(?:d[il1]\S{0,2}\s?[il1]?vend\w*|vend[il1]n\w*)(\s+mac\w*)?`)
	shopEach     = regexp.MustCompile(`(?i)^\W*(?:\S{1,2}\s+)?` + shopNum + `\s+(?:(per)\s+` + shopLock + `|` + shopLock + `s?\S?\s+ea)`)
	shopOwnItem  = regexp.MustCompile(`(?i)(?:^|\s)` + shopNum + `\s*x\s+(\S.{2,50}?)\s+(?:value\s+check|empty\s+the)`)
	shopMore     = regexp.MustCompile(`(?i)([\d ]*\d)\s*[-–]\s*(\d+)\s*%\s+(more|less|higher|lower|above|below)`)
)

func NewShopReader(prices func() *state) *ShopReader { return &ShopReader{prices: prices} }

func shopInt(s string) int64 {
	return questInt(strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(s), "i", "1"), "l", "1"))
}

func shopWorth(lock string) int64 {
	switch strings.ToLower(lock)[0] {
	case 'd':
		return 100
	case 'b':
		return 10000
	}
	return 1
}

// Read takes one screen. mark says where the price is, if ok. again asks for another look.
func (r *ShopReader) Read(raw string, words []Word, pic Picture, now time.Time) (view SurgeryView, mark Spot, ok, again bool) {
	st := r.prices()
	if st == nil {
		return view, mark, false, false
	}
	if st != r.known {
		r.known, r.aliases = st, map[string]string{}
	}
	deal, hint := r.look(raw, words)
	if deal.kind == shopOwner && deal.item == "" { // the player's own machine: nothing to say
		r.shown, r.next, r.tries, r.mark = shopDeal{}, shopDeal{}, 0, Spot{}
		return view, mark, false, false
	}
	switch {
	case deal.kind == shopNone:
		if r.shown.kind != shopNone && now.Sub(r.good) >= shopGone {
			r.shown, r.mark = shopDeal{}, Spot{}
		}
		if r.shown.kind == shopNone && !hint {
			r.next, r.tries = shopDeal{}, 0
			return view, mark, false, false
		}
		r.tries++
		again = r.tries <= shopTries
	case deal.same(r.shown):
		r.good, r.mark, r.next, r.tries = now, deal.spot, shopDeal{}, 0
	case deal.same(r.next):
		if deal.stock < 0 {
			deal.stock = r.next.stock
		}
		r.shown, r.good, r.mark, r.next, r.tries = deal, now, deal.spot, shopDeal{}, 0
	default:
		if r.shown.kind != shopNone {
			if now.Sub(r.good) >= shopGone {
				r.shown, r.mark = shopDeal{}, Spot{}
			}
		}
		r.next = deal
		r.tries++
		again = r.tries <= shopTries
	}
	if r.shown.kind == shopNone {
		return SurgeryView{}, Spot{}, false, again
	}
	return st.shopAdvice(r.shown), r.mark, r.mark != Spot{}, again
}

// shopText is the text of the words, and knows which word stands where.
type shopText struct {
	text  string
	words []Word
	from  []int
}

func newShopText(raw string, words []Word) shopText {
	t := shopText{words: words}
	var b strings.Builder
	for _, w := range words {
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		t.from = append(t.from, b.Len())
		b.WriteString(w.Text)
	}
	if t.text = b.String(); t.text == "" {
		t.text = squash(raw)
	}
	return t
}

// spot is the box around a part of the text, as far as it is on one line.
func (t *shopText) spot(from, to int) Spot {
	var in []Word
	for i, at := range t.from {
		if at < to && at+len(t.words[i].Text) > from && (len(in) == 0 || t.words[i].Line == in[0].Line) {
			in = append(in, t.words[i])
		}
	}
	return shopBox(in)
}

func shopBox(words []Word) Spot {
	if len(words) == 0 {
		return Spot{}
	}
	x, y, x2, y2 := math.Inf(1), math.Inf(1), 0.0, 0.0
	for _, w := range words {
		x, y, x2, y2 = min(x, w.X), min(y, w.Y), max(x2, w.X+w.W), max(y2, w.Y+w.H)
	}
	return Spot{x, y, x2 - x, y2 - y}
}

// look reads one screen. hint means that a machine is on screen but could not be read in full.
func (r *ShopReader) look(raw string, words []Word) (d shopDeal, hint bool) {
	t := newShopText(raw, words)
	flat := letters(t.text)
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(flat, p) {
				return true
			}
		}
		return false
	}
	confirm := has("purchaseconfirm", "makethispurchase", "purchaseitems", "sureyouwanttopay")
	if !confirm && has("emptythemachine", "willnotfunctionwhen", "itemsperworldlock", "worldlocksperitem", "youhaveearned", "machineisempty", "inyourbackpack", "addthemtothe") {
		d = shopDeal{kind: shopOwner, stock: -1}
		if m := shopOwnItem.FindStringSubmatch(t.text); m != nil {
			d.item, d.name = r.item(m[2])
		}
		if d.item == "" { // the upper part of the window is the same as for a buyer
			w := r.window(&t)
			d.item, d.name = w.item, w.name
		}
		return d, true
	}
	if confirm { // if it can't be read, the label behind the dialog is no help: it may belong to another machine
		return r.confirm(&t), true
	}
	open := has("machinecontain", "foracostof", "onsalefor")
	if open {
		if d = r.window(&t); d.kind != shopNone && d.item != "" {
			return d, true
		}
	}
	if l := r.label(words); l.kind != shopNone {
		l.stock = d.stock
		if d.kind == shopNone {
			l.stock = -1
			return l, true
		}
		if l.cost == d.cost && l.qty == d.qty { // the label has the name that the window lacks
			d.item, d.name = l.item, l.name
		}
	}
	return d, open
}

func (r *ShopReader) window(t *shopText) shopDeal {
	d := shopDeal{stock: -1}
	names := []string{}
	if m := shopContains.FindStringSubmatchIndex(t.text); m != nil {
		d.stock = shopInt(t.text[m[2]:m[3]])
		if strings.Trim(t.text[m[2]:m[3]], "oO0,.") != "" && d.stock == 0 {
			d.stock = -1
		}
		names = append(names, t.text[m[4]:m[5]])
	}
	if m := shopSale.FindStringSubmatchIndex(t.text); m != nil {
		if m[2] >= 0 {
			d.cost, d.qty = shopWorth(t.text[m[6]:m[7]]), shopInt(t.text[m[4]:m[5]])
			d.spot = t.spot(m[2], m[3])
		} else {
			d.cost, d.qty = shopInt(t.text[m[10]:m[11]])*shopWorth(t.text[m[12]:m[13]]), 1
			d.spot = t.spot(m[8], m[9])
		}
	} else if m := shopCost.FindStringSubmatchIndex(t.text); m != nil {
		d.cost = shopInt(t.text[m[4]:m[5]]) * shopWorth(t.text[m[6]:m[7]])
		d.spot = t.spot(m[2], m[3])
		rest := t.text[m[1]:]
		if g := shopGetName.FindStringSubmatch(rest); g != nil {
			names = append(names, g[1])
		}
		if g := shopGet.FindStringSubmatch(rest); g != nil {
			d.qty = shopInt(g[1])
		} else if d.cost > 1 {
			d.qty = 1 // a machine sells one item for some locks, or some items for one lock
		}
		if d.cost > 1 && d.qty > 1 {
			return shopDeal{stock: -1}
		}
	}
	if d.cost < 1 || d.qty < 1 || len(names) == 0 {
		return shopDeal{stock: -1}
	}
	d.kind = shopWindow
	for _, n := range names {
		if d.item != "" {
			break
		}
		d.item, d.name = r.item(n)
	}
	d.game = shopGameSays(t.text)
	return d
}

func (r *ShopReader) confirm(t *shopText) shopDeal {
	d := shopDeal{kind: shopConfirm, stock: -1}
	if m := shopPay.FindStringSubmatchIndex(t.text); m != nil {
		d.cost = shopInt(t.text[m[4]:m[5]]) * shopWorth(t.text[m[6]:m[7]])
		d.qty = shopInt(t.text[m[8]:m[9]])
		d.item, d.name = r.item(t.text[m[10]:m[11]])
		d.spot = t.spot(m[2], m[3])
	} else if at := shopGetHead.FindStringIndex(t.text); at != nil {
		// The label behind the dialog can stand between the lines, so a number in brackets counts more.
		var sure, bare int64
		var sureAt, bareAt Spot
		for _, m := range shopGive.FindAllStringSubmatchIndex(t.text[:at[0]], -1) {
			n := shopInt(t.text[m[4]:m[5]]) * shopWorth(t.text[m[6]:m[7]])
			switch {
			case m[8] >= 0: // "2 World Locks each"
			case t.text[m[2]] == '(' || t.text[m[5]] == ')':
				sure += n
				if sureAt == (Spot{}) {
					sureAt = t.spot(m[2], m[3])
				}
			default:
				bare += n
				bareAt = t.spot(m[2], m[3])
			}
		}
		if d.cost, d.spot = sure, sureAt; sure == 0 {
			d.cost, d.spot = bare, bareAt
		}
		if m := shopGetItem.FindStringSubmatch(t.text[at[1]:]); m != nil {
			d.qty = shopInt(m[1])
			d.item, d.name = r.item(m[2])
		}
	}
	if d.cost < 1 || d.qty < 1 || d.name == "" || len(d.name) > 45 || strings.Contains(letters(t.text), "tradeconfirm") {
		return shopDeal{stock: -1}
	}
	return d
}

type shopRun struct {
	text string
	box  Spot
}

func (a shopRun) under(b shopRun) bool { // a is the next line of the same label
	gap := (a.box.Y + a.box.H/2) - (b.box.Y + b.box.H/2)
	h := max(a.box.H, b.box.H)
	return gap > 0.6*h && gap < 2.2*h && math.Abs(a.box.X+a.box.W/2-b.box.X-b.box.W/2) < 2*h+0.15*max(a.box.W, b.box.W)
}

// label reads the black label over a machine that the player stands at.
func (r *ShopReader) label(words []Word) (best shopDeal) {
	best.stock = -1
	var runs []shopRun
	for i := 0; i < len(words); {
		j, text := i+1, words[i].Text
		for j < len(words) && words[j].Line == words[i].Line && words[j].X-(words[j-1].X+words[j-1].W) < 1.5*max(words[j].H, words[j-1].H) {
			text += " " + words[j].Text
			j++
		}
		runs = append(runs, shopRun{text, shopBox(words[i:j])})
		i = j
	}
	tall := 0.0
	for _, run := range runs {
		m := shopVend.FindStringSubmatch(run.text)
		if m == nil {
			continue
		}
		last := run
		if m[2] == "" {
			found := false
			for _, o := range runs {
				if o.under(run) && strings.HasPrefix(letters(o.text), "mac") {
					last, found = o, true
				}
			}
			if !found {
				continue
			}
		}
		d := shopDeal{kind: shopLabel, stock: -1}
		for _, o := range runs {
			if p := shopEach.FindStringSubmatch(o.text); p != nil && o.under(last) && len(strings.Fields(o.text)) <= 7 {
				if p[2] != "" {
					d.cost, d.qty = shopWorth(p[3]), shopInt(p[1])
				} else {
					d.cost, d.qty = shopInt(p[1])*shopWorth(p[4]), 1
				}
				d.spot = o.box
			}
		}
		if d.cost < 1 || d.qty < 1 {
			continue
		}
		name := m[1]
		for _, o := range runs { // a long name starts one line higher
			if run.under(o) && math.Abs(o.box.H-run.box.H) < 0.35*run.box.H {
				name = o.text + " " + name
			}
		}
		// Without the whole name it stays silent: "ra Red Phoenix Fragment" was "Ultra Red Phoenix Fragment".
		if d.item, d.name = r.item(name); d.item != "" && run.box.H > tall {
			best, tall = d, run.box.H
		}
	}
	return best
}

// item finds the item with this name, which may have a few misread letters and other text behind it.
func (r *ShopReader) item(text string) (item, name string) {
	long := strings.Trim(shopNameEnd.ReplaceAllString(squash(text), ""), " .,:;•-—¯*")
	short := strings.Trim(shopStop.ReplaceAllString(long, ""), " .,:;•-—¯*")
	clean := short // without scraps such as "iVi*1Y" behind the name
	for {
		at := strings.LastIndexByte(clean, ' ')
		if at < 0 || !shopScrap.MatchString(clean[at+1:]) {
			break
		}
		clean = strings.TrimRight(clean[:at], " .,:;•-—¯*")
	}
	for _, name = range []string{long, short, clean} {
		if item = r.lookup(name); item != "" {
			return item, item
		}
	}
	return "", clean
}

func (r *ShopReader) lookup(name string) string {
	if name == "" || len(name) > 60 {
		return ""
	}
	if got, ok := r.aliases[name]; ok {
		return got
	}
	if len(r.aliases) > 500 {
		clear(r.aliases)
	}
	got := r.known.shopItem(name)
	r.aliases[name] = got
	return got
}

func (s *state) shopItem(name string) string {
	if i, k, ok := s.resolve(name); ok {
		return s.fullName(i, k)
	}
	key := []rune(looseKey(name))
	most := 1
	if len(key) < 6 {
		return ""
	} else if len(key) >= 12 {
		most = 2
	}
	best, found := most+1, ""
	for n := range s.search {
		full := s.fullName(s.search[n].item, s.search[n].kind)
		other := []rune(looseKey(full))
		if d := len(other) - len(key); d > most || d < -most || shopDigits(string(key)) != shopDigits(string(other)) {
			continue
		}
		switch d := shopTypos(key, other); {
		case d < best:
			best, found = d, full
		case d == best && d <= most && full != found:
			found = "" // two items are as close: do not guess
		}
	}
	return found
}

// shopDigits: a different number is a different item, not a misread letter.
func shopDigits(s string) string {
	return strings.Map(func(c rune) rune {
		if c < '0' || c > '9' {
			return -1
		}
		return c
	}, s)
}

// shopTypos counts the changed, missing and extra letters between a and b.
func shopTypos(a, b []rune) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range a {
		diag := row[0]
		row[0] = i + 1
		for j := range b {
			c := diag
			if a[i] != b[j] {
				c = min(diag, row[j], row[j+1]) + 1
			}
			diag, row[j+1] = row[j+1], c
		}
	}
	return row[len(b)]
}

// shopGameSays reads the "Value Check" that a DigiVend shows.
func shopGameSays(text string) string {
	if strings.Contains(letters(text), "fairlypriced") {
		return "The game calls the price fair."
	}
	if m := shopMore.FindStringSubmatch(text); m != nil {
		word := "over"
		switch strings.ToLower(m[3]) {
		case "less", "lower", "below":
			word = "under"
		}
		return fmt.Sprintf("The game says %s-%s%% %s average.", strings.ReplaceAll(m[1], " ", ""), m[2], word)
	}
	return ""
}

// ---- advice ----

// shopPrice writes a price as people say it: "4 WL each" or "20 for 1 WL".
func shopPrice(unit float64) string {
	if unit < 1-1e-9 {
		n := 1 / unit
		if n >= 10 {
			return number(math.Round(n)) + " for 1 WL"
		}
		return number(math.Round(n*10)/10) + " for 1 WL"
	}
	return priceText(unit) + " each"
}

func (s *state) shopAdvice(d shopDeal) SurgeryView {
	v := SurgeryView{Found: true, Label: "SHOP CHECK", Facts: shopCut(d.name, 34)}
	switch {
	case d.kind == shopConfirm:
		v.Label = "BEFORE YOU BUY"
		v.Facts = fmt.Sprintf("%s %s for %s", count(d.qty), shopCut(d.name, 30), wlText(d.cost))
	case d.stock > 0:
		v.Facts += "  ·  " + count(d.stock) + " in stock"
	}
	var p *price
	if d.item != "" {
		p, _ = s.unit(d.item)
	}
	if p != nil && p.Unit <= 0 {
		p = nil
	}
	if d.kind == shopOwner {
		v.Label = "YOUR MACHINE"
		switch {
		case p == nil:
			v.Advice = Advice{Tool: "No market price", Why: "I have no market price for this item, so I can't suggest one."}
		case p.conf == confLow:
			v.Advice = Advice{Tool: shopPrice(p.Unit), Why: "Only a rough price: there are few or old offers for this item."}
		default:
			v.Advice = Advice{Tool: shopPrice(p.Unit), Why: "This is what others usually ask. Set your price close to it."}
		}
		return v
	}
	if d.stock == 0 {
		v.Advice = Advice{Tool: "Out of stock", Why: "There is nothing left to buy in this machine."}
		return v
	}
	unit := float64(d.cost) / float64(d.qty)
	here := shopPrice(unit) + ". "
	if p == nil {
		v.Advice = Advice{Tool: "No market price", Why: here + "I have no market price to compare it with."}
		if d.item == "" {
			v.Advice = Advice{Tool: "Unknown item", Why: here + "I can't find this name, so I can't compare the price."}
		}
		if d.game != "" {
			v.Advice.Why = here + "I have no price for it. " + d.game
		}
		return v
	}
	market := "Others ask about " + strings.TrimSuffix(shopPrice(p.Unit), " each")
	ratio := unit / p.Unit
	if p.conf == confLow {
		v.Advice = Advice{Tool: "Only a rough price", Why: here + market + ", but offers are few or old."}
		return v
	}
	less, more := math.Round((1-ratio)*100), math.Round((ratio-1)*100)
	switch {
	case ratio < 0.5:
		v.Advice = Advice{Tool: "Very cheap", Why: here + market + ". Check that it is the right item."}
	case ratio <= 0.9:
		v.Advice = Advice{Tool: "Good price", Why: fmt.Sprintf("%s%s, so you save %.0f%%.", here, market, less)}
	case ratio <= 1.1:
		v.Advice = Advice{Tool: "Usual price", Why: here + market + "."}
	case ratio <= 1.3:
		v.Advice = Advice{Tool: "A bit expensive", Why: fmt.Sprintf("%s%s, so this is %.0f%% more.", here, market, more)}
	case ratio < 3:
		v.Advice = Advice{Tool: "Too expensive", Why: fmt.Sprintf("%s%s, so this is %.0f%% more.", here, market, more), Urgent: true}
	default:
		v.Advice = Advice{Tool: "Too expensive", Why: fmt.Sprintf("%s%s. This is %s times as much.", here, market, number(math.Round(ratio))), Urgent: true}
	}
	return v
}

func shopCut(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return s
}
