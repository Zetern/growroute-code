package core

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func tradeState(t *testing.T) *state {
	t.Helper()
	now := time.Now()
	data, err := loadBundle(os.DirFS("../data"))
	if err != nil {
		t.Fatal(err)
	}
	row := func(name string, unit float64) PriceRow {
		return PriceRow{Name: name, Unit: unit, Entries: 9, Accounts: 30, Window: "7 days", LastOffer: now}
	}
	old := row("Lava", 100)
	old.Window, old.LastOffer = "all history", now.Add(-90*24*time.Hour)
	return buildState(sources{bundle: data, now: now, book: &priceBook{Version: 1, Pages: map[int][]PriceRow{1: {
		row("MAGPLANT 5000", 800), row("3D Glasses", 10), row("Acid", 0.5), old,
	}}}})
}

// tradeText places lines like the game does: x, y, height, text.
type tradeText struct {
	x, y, h float64
	s       string
}

func tradeWords(lines ...tradeText) (string, []Word) {
	var words []Word
	var raw []string
	for n, l := range lines {
		x := l.x
		for _, w := range strings.Fields(l.s) {
			width := 0.55 * l.h * float64(len([]rune(w)))
			words = append(words, Word{w, n + 1, x, l.y, width, l.h})
			x += width + 0.35*l.h
		}
		raw = append(raw, l.s)
	}
	return strings.Join(raw, " "), words
}

// tradeScreen is the "Trade Confirmation" screen with the sizes of a real picture (1280 x 720).
func tradeScreen(give, get []string, below ...string) []tradeText {
	out := []tradeText{{171, 58, 37, "Trade Confirmation"}, {97, 136, 24, "You'll give:"}}
	y := 197.0
	for _, s := range give {
		out = append(out, tradeText{153, y, 30, s})
		y += 36
	}
	y += 28
	out = append(out, tradeText{97, y, 24, "You'll get:"})
	y += 65
	for _, s := range get {
		out = append(out, tradeText{153, y, 30, s})
		y += 36
	}
	for _, s := range append(below, "Do The Trade!", "Cancel") {
		out = append(out, tradeText{97, y + 20, 24, s})
		y += 50
	}
	return out
}

func tradeOpen(extra ...tradeText) []tradeText {
	return append([]tradeText{{36, 629, 23, "Select an item from the"}, {36, 655, 23, "inventory."}, {831, 629, 23, "Bobby77's offer."}, {90, 690, 28, "Cancel"}}, extra...)
}

type tradeRun struct {
	r   *TradeReader
	now time.Time
}

func (u *tradeRun) see(lines []tradeText) (SurgeryView, Spot, bool, bool) {
	u.now = u.now.Add(400 * time.Millisecond)
	raw, words := tradeWords(lines...)
	return u.r.Read(raw, words, Picture{W: 1280, H: 720}, u.now)
}

func (u *tradeRun) twice(lines []tradeText) (SurgeryView, Spot, bool) {
	u.see(lines)
	v, m, ok, _ := u.see(lines)
	return v, m, ok
}

func newTradeRun(st *state) *tradeRun {
	return &tradeRun{NewTradeReader(func() *state { return st }), time.Now()}
}

func TestTradeVerdicts(t *testing.T) {
	st := tradeState(t)
	list := func(s ...string) []string { return s }
	for _, c := range []struct {
		give, get        []string
		tool, facts, why string
		urgent           bool
	}{
		{list("(8) Diamond Lock"), list("(1) MAGPLANT 5000"), "About fair", "You give 8 DL  ·  you get 8 DL", "same", false},
		{list("(2) Diamond Lock"), list("(1) Diamond Lock", "(90) World Lock"), "About fair", "You give 2 DL  ·  you get 1 DL 90 WL", "", false},
		{list("(2) Diamond Lock"), list("(1) Diamond Lock", "(55) World Lock"), "You lose 45 WL", "", "", false},
		{list("(1) MAGPLANT 5000"), list("(4) Diamond Lock"), "You lose 4 DL", "", "", true},
		{list("(5) Diamond Lock"), list("(1) MAGPLANT 5000"), "Good for you", "", "3 DL more", false},
		{list("O (5) Diarnond Lock"), list("(5) Diamond Lcck"), "About fair", "", "", false},                                  // typos, an icon read as a letter
		{list("5) Diamond Lock"), list("(l) Blue Gem Lock"), "Good for you", "You give 5 DL  ·  you get 1 BGL", "lot", false}, // brackets and digits
		{list("(5) Diamond Lock"), list("(3) Worve-letk"), "Can't read an item", "You give 5 DL  ·  you get ?", "Worve-letk", false},
		{list("(5) Diamond Lock"), list("(999) Diamond Lock"), "Can't read an item", "", "", false},
		{list("(5) Diamond Lock"), list("(1) Angel Wings"), "No price known", "", "Angel Wings", false},
		{list("(5) Diamond Lock"), list("(5) Lava"), "About fair", "", "Lava", false},
		{list("(5) Diamond Lock"), list("(1) World Key"), "Can't price a world", "", "", false},
		{list("(1) World Key"), list("(5) Diamond Lock"), "You give a world", "", "", false},
	} {
		v, _, _ := newTradeRun(st).twice(tradeScreen(c.give, c.get))
		if !v.Found || v.Advice.Tool != c.tool || c.facts != "" && v.Facts != c.facts || !strings.Contains(v.Advice.Why, c.why) || v.Advice.Urgent != c.urgent {
			t.Errorf("%v for %v: %+v", c.give, c.get, v)
		}
		if len([]rune(v.Advice.Tool)) > 22 || len([]rune(v.Advice.Why)) > 95 || len([]rune(v.Facts)) > 55 {
			t.Errorf("too long: %+v", v)
		}
	}
	if v, _, _ := newTradeRun(nil).twice(tradeScreen(list("(5) Diamond Lock"), list("(5) Diamond Lock"))); v.Advice.Tool != "One moment" {
		t.Errorf("no prices: %+v", v)
	}
}

func TestTradeMissingWords(t *testing.T) {
	st := tradeState(t)
	full := tradeScreen([]string{"(1) Diamond Lock", "(50) World Lock"}, []string{"(1) Diamond Lock", "(50) World Lock"})
	without := func(text string) []tradeText { // only the first one is missing
		i := slices.IndexFunc(full, func(l tradeText) bool { return l.s == text })
		return slices.Delete(slices.Clone(full), i, i+1)
	}
	for text, want := range map[string]string{
		"You'll give:": "About fair", "Trade Confirmation": "About fair", // one heading is enough
		"You'll get:": "Check what you get", "(1) Diamond Lock": "Can't read an item", "(50) World Lock": "Can't read an item", // the gap shows it
	} {
		if v, _, _ := newTradeRun(st).twice(without(text)); v.Advice.Tool != want {
			t.Errorf("without %q: %+v", text, v)
		}
		// After a full reading, a poorer one changes nothing.
		u := newTradeRun(st)
		u.twice(full)
		if v, _, _ := u.twice(without(text)); text != "You'll get:" && v.Advice.Tool != "About fair" {
			t.Errorf("later without %q: %+v", text, v)
		}
	}
	// Scrolled: the top is gone.
	u := newTradeRun(st)
	if v, _, _ := u.twice(full[4:]); v.Advice.Tool != "Can't see it all" {
		t.Errorf("%+v", v)
	}
	u.twice(full)
	if v, _, _ := u.twice(full[len(full)-2:]); v.Advice.Tool != "About fair" {
		t.Errorf("at the buttons: %+v", v)
	}
}

func TestTradeSteady(t *testing.T) {
	st := tradeState(t)
	u := newTradeRun(st)
	good := tradeScreen([]string{"(8) Diamond Lock"}, []string{"(1) MAGPLANT 5000"})
	if v, _, _, again := u.see(good); v.Found || !again {
		t.Fatal("one look is not enough")
	}
	want, _, _, _ := u.see(good)
	if want.Advice.Tool != "About fair" {
		t.Fatalf("%+v", want)
	}
	bad := [][]tradeText{
		tradeScreen([]string{"(3) Diamond Lock"}, []string{"(1) MAGPLANT 5000"}), nil, {{10, 10, 20, "hello there"}},
		tradeScreen([]string{"(8) Dimd Lck"}, []string{"(1) MAGPLANT 5000"}), good[:3], good[3:],
	}
	for i := range 150 {
		look := good
		if i%2 == 1 {
			look = bad[i/2%len(bad)]
		}
		if v, _, _, _ := u.see(look); v != want {
			t.Fatalf("look %d: %+v", i, v)
		}
	}
	u.see(good)
	u.now = u.now.Add(3 * time.Second)
	if v, _, _, _ := u.see(nil); v.Found {
		t.Error("the box stays after the trade")
	}
}

func TestTradeSwap(t *testing.T) {
	st := tradeState(t)
	give := []string{"(1) MAGPLANT 5000"}
	first := tradeScreen(give, []string{"(8) Diamond Lock", "(5) World Lock"})
	for _, c := range []struct {
		get       []string
		tool, why string
	}{
		{[]string{"(3) Diamond Lock", "(5) World Lock"}, "You get less now", "from 8 to 3"},
		{[]string{"(8) Diamond Lock"}, "They took items out", "World Lock"},
		{[]string{"(8) World Lock", "(5) World Lock"}, "They took items out", "Diamond Lock"},
		{[]string{"(8) Diamond Lock", "(5) World Lock", "(1) Acid"}, "About fair", ""},
	} {
		u := newTradeRun(st)
		u.twice(tradeOpen())
		u.twice(first)
		u.twice(tradeOpen())
		second := tradeScreen(give, c.get)
		v, mark, ok := u.twice(second)
		if v.Advice.Tool != c.tool || !strings.Contains(v.Advice.Why, c.why) || v.Advice.Urgent != (c.why != "") || len([]rune(v.Advice.Why)) > 95 {
			t.Errorf("%v: %+v", c.get, v)
		}
		if strings.Contains(c.why, "from") && (!ok || mark.Y < 300 || mark.Y > 340) {
			t.Errorf("mark %v %v", mark, ok)
		}
		for range 20 {
			if w, _, _, _ := u.see(second); w != v {
				t.Fatalf("the warning must stay: %+v", w)
			}
		}
	}
	// Another player, or you give less too: no alarm.
	u := newTradeRun(st)
	u.twice(first)
	if v, _, _ := u.twice(tradeScreen([]string{"(3) Diamond Lock"}, []string{"(3) Diamond Lock"})); v.Advice.Tool != "About fair" {
		t.Errorf("%+v", v)
	}
}

func TestTradeWindow(t *testing.T) {
	u := newTradeRun(tradeState(t))
	changed := tradeOpen(tradeText{456, 289, 26, "The deal has changed"})
	if v, _, ok := u.twice(tradeOpen()); v.Advice.Tool != "Trade is open" || ok {
		t.Errorf("%+v", v)
	}
	v, mark, ok := u.twice(changed)
	if v.Advice.Tool != "The deal changed" || v.Advice.Urgent || !ok || mark.X < 800 || mark.Y > 530 {
		t.Errorf("%+v %v", v, mark)
	}
	u.now = u.now.Add(7 * time.Second)
	u.twice(tradeOpen(tradeText{400, 200, 22, "[Trade accepted, waiting for other player to accept]"}))
	if v, _, _ = u.twice(changed); !v.Advice.Urgent {
		t.Errorf("changed after accept: %+v", v)
	}
	if n := len([]rune(v.Advice.Why)); n > 95 {
		t.Error(n)
	}
}

func TestTradeNoFalseAlarm(t *testing.T) {
	st := tradeState(t)
	for _, s := range []string{
		"", "sell magplant 5000 for 8 dl, best offer", "<bobby> i will trade you'll get (5) Diamond Lock ok",
		"The deal has changed", "is this Bobby's offer.", "BOBBY wants to trade with you! To start, use the Wrench",
		"You will get: 1 x Diamond Wings", "Daily Quest Deliver 200 Dirt", "Life: 10/10 You are fighting crime", "waiting for my friend",
	} {
		if v, _, _ := newTradeRun(st).twice([]tradeText{{100, 100, 24, s}}); v.Found {
			t.Errorf("%q: %+v", s, v)
		}
	}
	shop := tradeScreen([]string{"(5) World Lock"}, []string{"(1) Acid"})
	shop[0].s = "Purchase Confirmation"
	if v, _, _ := newTradeRun(st).twice(shop); v.Found {
		t.Errorf("a shop is not a trade: %+v", v)
	}
}
