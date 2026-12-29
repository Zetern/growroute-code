package core

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Villain fight help: reads the fight window and picks the next card. Like surgery help it only reads.

// FightReader gives a steady view of a villain fight.
type FightReader struct {
	vil      *villain
	picking  bool
	owned    map[string]bool // cards seen before the fight, true if chosen
	hand     []handCard      // the five cards of the fight
	cool     map[int8]int8   // the villain's cards that rest
	turn     string
	key      string // the reading that is shown
	next     string // a new reading that waits for confirmation
	tries    int
	view     SurgeryView
	want     string // the card or button to mark
	good     time.Time
	lastSpot Spot
}

type handCard struct {
	name string
	col  int
}

type fightFacts struct {
	life, max [2]int
	state     [2]fighter // only the effects
	last      int8       // the villain's last card
	lastEl    element    // or its element
	known     int8
	knownEl   element
	top       string
}

var (
	reLife    = regexp.MustCompile(`(?i)\bl[il1][ft][ec]?\s*[:.;]?\s*([\doil][\doil ]{0,2})\s*/\s*([\doil]{1,2})\b`)
	reLifeGap = regexp.MustCompile(`(?i)\bl[il1][ft][ec]?\s*[:.;]?\s*(\d{1,2})\s+(\d{1,2})\b`)
	reWarned  = regexp.MustCompile(`have ([\dil]) warning`)
	reZombies = regexp.MustCompile(`([\dil]) zombie`)
	reTurns   = regexp.MustCompile(`([\dil]) turns?\b`)
	reNoUse   = regexp.MustCompile(`can.?t use (\w*) ?cards`)
	reVerb    = regexp.MustCompile(`\b(scorches|pummels|shocks|freezes|stopping)\b`)
	reEnd     = regexp.MustCompile(`was hit|completely|is frozen|regenerating|blocked|took|damage|says|life|healed`)
)

// findVillain looks for a villain's name in the text.
func findVillain(raw string) *villain {
	flat := letters(raw)
	for i := range villains {
		v := &villains[i]
		if v.name == "Kat 5" {
			if regexp.MustCompile(`(?i)\bkat ?[5s]\b`).MatchString(raw) {
				return v
			}
		} else if strings.Contains(flat, villainKey(v)) {
			return v
		}
	}
	for i := range villains {
		key := villainKey(&villains[i])
		for at := 0; len(key) >= 8 && at+len(key) <= len(flat); at++ {
			wrong := 0
			for n := 0; n < len(key) && wrong <= 2; n++ {
				if flat[at+n] != key[n] {
					wrong++
				}
			}
			if wrong <= 2 {
				return &villains[i]
			}
		}
	}
	return nil
}

func villainKey(v *villain) string {
	return strings.TrimPrefix(strings.TrimPrefix(letters(v.name), "the"), "zever")
}

// cardIn returns the first card named in the text and where it starts.
func cardIn(text string) (int8, int) {
	best, at := int8(noCard), len(text)
	for i, c := range cardList {
		if n := strings.Index(text, strings.TrimSuffix(strings.ToLower(c.name), "!")); n >= 0 && n < at {
			best, at = int8(i), n
		}
	}
	return best, at
}

func readEffects(text string) (f fighter) {
	turns := func(word string) int8 {
		i := strings.Index(text, word)
		if i < 0 {
			return 0
		}
		rest := text[i:min(i+110, len(text))]
		m := reTurns.FindStringSubmatchIndex(rest)
		if m == nil || strings.Contains(rest[:m[0]], "this t") {
			return 1
		}
		return int8(questInt(strings.ReplaceAll(rest[m[2]:m[3]], "i", "1")))
	}
	one := func(re *regexp.Regexp) int8 {
		if m := re.FindStringSubmatch(text); m != nil {
			return int8(questInt(strings.ReplaceAll(m[1], "i", "1")))
		}
		return 0
	}
	f.charged = strings.Contains(text, "cards deal")
	f.enraged = strings.Contains(text, "next attack")
	f.storm = turns("strike you")
	f.frozen = strings.Contains(text, "move a mus")
	f.revive = turns("recover with")
	f.sees = strings.Contains(text, "after your opp")
	f.regen = strings.Contains(text, "healing")
	f.flames = turns("attacker will")
	f.barrier = strings.Contains(text, "barrier")
	f.puddle = turns("puddle")
	f.hot = strings.Contains(text, "overheat")
	f.warned, f.zombies = one(reWarned), one(reZombies)
	if m := reNoUse.FindStringSubmatch(text); m != nil {
		f.tapedFor, f.taped = turns(m[0]), fire // red words are often missed, and only Fire is red
		for _, e := range []element{ice, muscle, lightning, cosmic} {
			if m[1] == strings.ToLower(e.String()) {
				f.taped = e
			}
		}
	}
	return f
}

func readLife(a, b string) (int, int) {
	n, most := int(questInt(strings.ToLower(strings.ReplaceAll(a, "i", "1")))), int(questInt(strings.ToLower(strings.ReplaceAll(b, "i", "1"))))
	if n == 0 || n > most { // "10/10" read as "0/10"
		n = most
	}
	return n, most
}

func readFight(raw string, v *villain) (f fightFacts, ok bool) {
	f.last, f.known = noCard, noCard
	at := reLife.FindAllStringSubmatchIndex(raw, -1)
	if len(at) == 1 {
		if m := reLifeGap.FindStringSubmatchIndex(raw[at[0][1]:]); m != nil {
			for i := range m {
				m[i] += at[0][1]
			}
			at = append(at, m)
		}
	}
	if len(at) < 2 {
		return f, false
	}
	for n := range 2 {
		f.life[n], f.max[n] = readLife(raw[at[n][2]:at[n][3]], raw[at[n][4]:at[n][5]])
	}
	if f.max[0] < 1 || f.max[1] < 1 || f.max[0] > 30 || f.max[1] > 30 {
		return f, false
	}
	low := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, "’", "'")) }
	f.state[0] = readEffects(low(raw[at[0][1]:at[1][0]]))
	after := low(raw[at[1][1]:])
	if i := strings.Index(after, "going to play"); i >= 0 {
		seen := after[i+13:]
		if c, n := cardIn(seen); c >= 0 && n < 4 {
			f.known = c
		} else {
			f.knownEl = fire
		}
		after = after[:i]
	}
	f.state[1] = readEffects(after)
	// What the villain did in the last turn: its first card after its name.
	f.top = low(raw[:at[0][0]])
	if v == nil {
		return f, true
	}
	name := strings.ToLower(v.name)
	i := strings.Index(f.top, name)
	if i < 0 || strings.Contains(f.top, "face to face") {
		return f, true
	}
	did := f.top[i+len(name):]
	if end := reEnd.FindStringIndex(did); end != nil {
		did = did[:end[0]]
	}
	if strings.Contains(did, "slack-jawed") {
		return f, true
	}
	card, where := cardIn(did)
	if m := reVerb.FindStringIndex(did); m != nil && m[0] < where && !strings.HasPrefix(did[m[0]:], "stopping") {
		card = noCard // "Seth's (red word) scorches you, stopping Crush"
	}
	if f.last = card; card < 0 && strings.TrimSpace(did) != "" {
		f.lastEl = fire
	}
	return f, true
}

func (f *fightFacts) key() string {
	return fmt.Sprint(f.life, f.max, f.state, f.last, f.known, f.knownEl)
}

const fightGone = 2500 * time.Millisecond

// Read takes one screen. mark says where the card or button to press is, if ok. again asks for another look.
func (r *FightReader) Read(raw string, words []Word, pic Picture, now time.Time) (view SurgeryView, mark Spot, ok, again bool) {
	low := strings.ToLower(raw)
	flat := letters(raw)
	pick := strings.Contains(flat, "superpowersyou") || strings.Contains(flat, "crimeinprogress") && strings.Contains(flat, "select")
	over := strings.Contains(flat, "havedefeated") || strings.Contains(flat, "defeatedyou") || strings.Contains(flat, "victory")
	v := findVillain(raw)
	if v == nil && (pick == r.picking || !pick) {
		v = r.vil
	}
	facts, fighting := fightFacts{}, false
	if !pick {
		facts, fighting = readFight(raw, v)
		fighting = fighting && (v != nil || strings.Contains(low, "fighting crime"))
	}
	if over || !pick && !fighting {
		if !over && r.view.Found && now.Sub(r.good) < fightGone {
			return r.view, r.lastSpot, r.lastSpot != Spot{}, true
		}
		*r = FightReader{}
		return r.view, mark, false, false
	}
	r.good = now
	cards := Cards(words, pic)
	unknown := 0
	if pick {
		cards, unknown = fillGrid(cards, pic)
	} else {
		cards = r.complete(cards, pic)
	}
	key := facts.key() + strconv.Itoa(unknown)
	if v != nil {
		key += v.name
	}
	for _, c := range cards {
		key += c.Name + strconv.FormatBool(c.Bright)
	}
	if key != r.key && !(r.tries > 0 && key == r.next) && r.tries < 4 {
		r.next, r.tries = key, r.tries+1
		again = true
	} else {
		if key != r.key {
			if r.picking != pick || v != r.vil {
				if pick || v != r.vil && r.vil != nil {
					r.hand = nil
				}
				r.owned, r.cool, r.turn = nil, nil, ""
			}
			r.vil, r.picking, r.key = v, pick, key
			if pick {
				r.choose(cards, unknown)
			} else {
				r.fight(facts, cards)
			}
		}
		r.tries = 0
	}
	mark, ok = Spot{}, false
	for _, c := range cards {
		if c.Name == r.want {
			mark, ok = c.Spot, true
		}
	}
	if r.want == "Battle!" {
		for _, w := range words {
			if letters(w.Text) == "battle" {
				mark, ok = Spot{w.X - 0.5*w.H, w.Y - 0.6*w.H, w.W + w.H, 2.2 * w.H}, true
			}
		}
	}
	if r.view.Found {
		r.lastSpot = mark
	}
	return r.view, mark, ok, again
}

// complete remembers the hand, so that a name that is missed once does not lose its card.
func (r *FightReader) complete(cards []Card, pic Picture) []Card {
	if len(cards) < 2 || len(cards) > 5 {
		if len(cards) > 5 {
			return cards[:5]
		}
		return cards
	}
	p := cards[0].Spot.W / 0.66
	zero := cards[0]
	base := 0
	for _, h := range r.hand {
		for _, c := range cards {
			if c.Name == h.name {
				zero, base = c, h.col
			}
		}
	}
	col := func(c Card) int { return base + int((c.Spot.X-zero.Spot.X)/p+100.5) - 100 }
	for _, c := range cards {
		if !slices.ContainsFunc(r.hand, func(h handCard) bool { return h.name == c.Name }) {
			at := col(c)
			r.hand = slices.DeleteFunc(r.hand, func(h handCard) bool { return h.col == at })
			r.hand = append(r.hand, handCard{c.Name, at})
		}
	}
	if len(r.hand) > 5 { // another fight
		r.hand = nil
		return cards
	}
	for _, h := range r.hand {
		if !slices.ContainsFunc(cards, func(c Card) bool { return c.Name == h.name }) {
			c := zero
			c.Name = h.name
			c.Spot.X += float64(h.col-base) * p
			c.Bright = pic.spread(c.Spot) >= brightFrom(h.name)
			cards = append(cards, c)
		}
	}
	slices.SortFunc(cards, func(a, b Card) int { return int(a.Spot.X - b.Spot.X) })
	return cards
}

// choose helps to pick five cards before the fight.
func (r *FightReader) choose(cards []Card, unknown int) {
	r.want = ""
	if r.vil == nil {
		r.view = SurgeryView{Found: true, Label: "VILLAIN FIGHT", Advice: Advice{Tool: "Unknown villain", Why: "Scroll up so that I can read the villain's name."}}
		return
	}
	if r.owned == nil {
		r.owned = map[string]bool{}
	}
	visible := map[string]bool{}
	for _, c := range cards {
		r.owned[c.Name] = c.Bright
		visible[c.Name] = true
	}
	chosen := unknown
	for _, on := range r.owned {
		if on {
			chosen++
		}
	}
	deck := fillDeck(r.vil, func(name string) bool { _, ok := r.owned[name]; return ok })
	view := SurgeryView{Found: true, Label: "PICK THIS CARD", Facts: fmt.Sprintf("%s  ·  %d of 5 picked", r.vil.name, chosen)}
	var missing []string
	for _, name := range r.vil.deck[:2] {
		if _, ok := r.owned[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 && chosen < 5 {
		view.Facts = "Not seen: " + strings.Join(missing, ", ") + ". Scroll to look for it"
	}
	next := slices.IndexFunc(deck, func(name string) bool { return !r.owned[name] })
	switch {
	case chosen >= 5:
		r.want = "Battle!"
		view.Label = "READY"
		view.Advice = Advice{Tool: "Battle!", Why: "Five cards are picked. They are used up, win or lose."}
	case next < 0:
		view.Advice = Advice{Tool: "More cards", Why: "You need five cards. Scroll down to see the rest."}
	default:
		name := deck[next]
		view.Advice = Advice{Tool: name, Why: "Helps against " + r.vil.name + "."}
		if slices.Contains(r.vil.deck, name) {
			view.Advice.Why = "One of the best against " + r.vil.name + "."
		}
		if visible[name] {
			r.want = name
		} else {
			view.Advice.Why += " Scroll to find it."
		}
	}
	r.view = view
}

var cardWhy = map[int8]string{
	cFrost: "Freezes them: next turn they can only use Fire.", cRegen: "Heals you now and next turn.", cOverheat: "Makes your next Fire card stronger.",
	cEnrage: "Blocks 1 damage and makes your next hit stronger.", cStorm: "Lightning hits them for two turns.", cOvercharge: "All your Lightning gets stronger.",
	cSpeed: "Hits, and shows you their next card.", cFlame: "Heals 1, and hitting you will hurt them.", cBarrier: "Blocks the next hit.",
	cResus: "Saves you once if you would lose.", cPuddle: "Their Lightning will hurt them.", cLiquify: "Hits, and melts the card they play.",
	cCrush: "Does 3 damage if they play Lightning.", cPulse: "Hits for 2.", cMirror: "Hits, and sends Fire back at them.",
}

// fight picks the next card.
func (r *FightReader) fight(f fightFacts, cards []Card) {
	r.want = ""
	them := "Villain"
	if r.vil != nil {
		them = r.vil.name
	}
	view := SurgeryView{Found: true, Label: "PLAY THIS CARD", Facts: fmt.Sprintf("You %d of %d  ·  %s %d of %d", f.life[0], f.max[0], them, f.life[1], f.max[1])}
	if len(cards) == 0 || r.vil == nil {
		view.Label = "VILLAIN FIGHT"
		view.Advice = Advice{Tool: "One moment", Why: "I can't read the cards yet. Scroll down if you can't see them."}
		if len(cards) > 0 {
			view.Advice.Why = "I don't know this villain."
		}
		r.view = view
		return
	}
	a, b := f.state[0], f.state[1]
	a.life, a.max, b.life, b.max = int8(f.life[0]), int8(f.max[0]), int8(f.life[1]), int8(f.max[1])
	for _, c := range cards {
		a.hand[a.n] = cardIndex(c.Name)
		if !c.Bright {
			a.cool[a.n] = 1
		}
		a.n++
	}
	// The villain's cards rest too.
	if turn := fmt.Sprint(f.life, f.top); turn != r.turn {
		r.turn = turn
		if r.cool == nil {
			r.cool = map[int8]int8{}
		}
		for c := range r.cool {
			r.cool[c]--
		}
		last := f.last
		if last < 0 && f.lastEl != noElement {
			n := 0
			for _, name := range r.vil.hand {
				if c := cardIndex(name); cardEl(c) == f.lastEl {
					last, n = c, n+1
				}
			}
			if n != 1 {
				last = noCard
			}
		}
		if last >= 0 {
			r.cool[last] = 1
			if last == cPulse || last == cSpeed {
				r.cool[last] = 2
			}
		}
	}
	rested := map[int8]bool{}
	for _, name := range r.vil.hand {
		c := cardIndex(name)
		b.hand[b.n] = c
		if r.cool[c] > 0 && !rested[c] { // some have a card twice
			b.cool[b.n] = r.cool[c]
			rested[c] = true
		}
		b.n++
	}
	known := f.known
	if known < 0 && f.knownEl != noElement {
		for i := range int(b.n) {
			if cardEl(b.hand[i]) == f.knownEl && b.can(i) {
				known = b.hand[i]
			}
		}
	}
	pick := bestCard(&a, &b, known, 3)
	if pick < 0 {
		view.Advice = Advice{Tool: "Do Nothing", Why: "None of your cards can be played this turn."}
		r.view = view
		return
	}
	card := a.hand[pick]
	r.want = cardList[card].name
	why := cardWhy[card]
	if why == "" {
		why = "Hits for 1."
	}
	el := cardEl(card)
	var buf [handMax]int
	stops, all := 0, 0
	for _, j := range b.choices(&buf) {
		if j >= 0 {
			all++
			if el.beats(cardEl(b.hand[j])) {
				stops++
			}
		}
	}
	switch {
	case known >= 0 && el.beats(cardEl(known)):
		why = "They will play " + cardList[known].name + ", and this stops it."
	case known >= 0:
		why = "They will play " + cardList[known].name + ". " + why
	case b.frozen && all == 0:
		why = "They are frozen and can't do anything. " + why
	case stops > 0 && stops == all:
		why += " Stops whatever they play."
	case stops > 0:
		why += fmt.Sprintf(" Stops %d of the %d cards they can play.", stops, all)
	}
	view.Advice = Advice{Tool: r.want, Why: why, Urgent: a.life <= 2}
	if a.life <= 2 {
		view.Label = "LOW LIFE, PLAY THIS"
	}
	r.view = view
}
