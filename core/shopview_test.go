package core

import (
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func shopState(t *testing.T) *state {
	t.Helper()
	now := time.Now()
	data, err := loadBundle(os.DirFS("../data"))
	if err != nil {
		t.Fatal(err)
	}
	row := func(name string, unit float64, window string) PriceRow {
		return PriceRow{Name: name, Unit: unit, Entries: 9, Accounts: 9, Window: window, LastOffer: now}
	}
	return buildState(sources{bundle: data, now: now, book: &priceBook{Version: 1, Pages: map[int][]PriceRow{1: {
		row("Chinese Lantern", 5, "7 days"), row("Pinball Bumper", 0.1, "7 days"), row("Coffee", 0.02, "7 days"),
		row("Ghostking's Glory", 1800, "7 days"), row("Mannequin", 0.25, "7 days"), row("Fedora", 1, "all history"),
		row("Surgical Antiseptic", 0.05, "7 days"), row("Wooden Window Seed", 0.005, "7 days"),
	}}}})
}

// shopWords puts lines of text on a picture, all centred like the label over a machine.
func shopWords(lines ...string) []Word {
	var out []Word
	for n, line := range lines {
		x := 640 - 6*float64(len(line))
		for _, w := range strings.Fields(line) {
			out = append(out, Word{Text: w, Line: n + 1, X: x, Y: 100 + 34*float64(n), W: 12 * float64(len(w)), H: 24})
			x += 12 * float64(len(w)+1)
		}
	}
	return out
}

func shopTwice(st *state, lines ...string) (SurgeryView, Spot, bool) {
	r, now, words := NewShopReader(func() *state { return st }), time.Now(), shopWords(lines...)
	r.Read(strings.Join(lines, " "), words, Picture{}, now)
	v, mark, ok, _ := r.Read(strings.Join(lines, " "), words, Picture{}, now.Add(200*time.Millisecond))
	return v, mark, ok
}

func TestShopLayouts(t *testing.T) {
	st := shopState(t)
	for _, c := range []struct{ name, text, tool, why, facts string }{
		{"window, one for some locks", "DigiVend Machine|The machine contains a total of 4442 Chinese Lantern.|For a cost of:|4 x World Locks|You will get:|1 x Chinese Lantern|You have 2262 World Locks.|How many would you like to buy?",
			"Good price", "4 WL each. Others ask about 5 WL, so you save 20%.", "Chinese Lantern  ·  4,442 in stock"},
		{"window, name misread and number missing", "DigiVend Machine •|The machine contains a total of 4442 Chinese Ldhtern•|-For a cost of:|a 3 x World Locks|You will get:|Chinese Lantern|You have 2262 World Locks.|How anv wou14 v",
			"Good price", "3 WL each.", "Chinese Lantern"},
		{"window, label shines through", "DigiVend Machine|machine contains a total of 1 Ghostking*s Glory.|—For a cost of:|3000 x World Locks—|Ghostking's Glory Machine|3000 World Locks each|—You will get:|-t x Ghostking's Glory|—Value Check: Based on current trading",
			"Too expensive", "30 DL each. Others ask about 18 DL, so this is 67% more.", "1 in stock"},
		{"window, some for one lock", "Vending Machine|@ The machine contains a total of 49 Pinball Bumper.|For a cost of:|l x World Lock|You will get:|50 x Pinball Bumper", "Very cheap", "50 for 1 WL. Others ask about 10 for 1 WL. Check that it is the right item.", "49 in stock"},
		{"window, last line cut", "Vending Machine|The machine contains a total of 49 Pinball Bumper.|For a cost of:|1 x World Lock|5 x", "Too expensive", "100% more", ""},
		{"old window", "Vending Machine|The machine contains 200 Pinball Bumper, on sale for 10 per World Lockl|You have 110 World Locks.", "Usual price", "10 for 1 WL. Others ask about 10 for 1 WL.", "200 in stock"},
		{"old window, each", "Vending Machine|The machine contains 20 Chinese Lantern, on sale for 6 World Locks each.", "A bit expensive", "20% more", ""},
		{"diamond locks", "DigiVend Machine|The machine contains a total of 1 Ghostking's Glory.|For a cost of:|18 x Diamond Locks|You will get:|1 x Ghostking's Glory", "Usual price", "18 DL each", ""},
		{"sold out", "DigiVend Machine|The machine contains a total of 0 Chinese Lantern.|For a cost of:|4 x World Locks|You will get:|1 x Chinese Lantern", "Out of stock", "nothing left", ""},
		{"rough price", "Vending Machine|The machine contains a total of 4 Fedora.|For a cost of:|9 x World Locks|You will get:|1 x Fedora", "Only a rough price", "few or old", ""},
		{"no price", "Vending Machine|The machine contains a total of 4 Dragon Gate.|For a cost of:|9 x World Locks|You will get:|1 x Dragon Gate", "No market price", "9 WL each.", ""},
		{"no price, but the game has one", "Vending Machine|The machine contains a total of 4 Dragon Gate.|For a cost of:|9 x World Locks|You will get:|1 x Dragon Gate|Value Check: Based on current trading, this item is priced at roughly 1 1-25% more than the current average.", "No market price", "The game says 11-25% over average.", ""},
		{"unknown item", "Vending Machine|The machine contains a total of 4 Zorbulating Quuxifier.|For a cost of:|9 x World Locks|You will get:|1 x Zorbulating Quuxifier", "Unknown item", "can't find this name", "Zorbulating Quuxifier"},
		{"confirmation", "g Purchase Confirmation|You'll give:|30 per World lock|O (1) World Locks|You'll get:|(30) Coffee|Are you sure you want to make this purchase?", "Too expensive", "30 for 1 WL. Others ask about 50 for 1 WL, so this is 67% more.", "30 Coffee for 1 WL"},
		{"confirmation, label behind", "g Purchase Confirmation|5 World locks each|(80) World Locks|You'll get:|(20) Chinese Lantern|u iVi*1Y", "Good price", "4 WL each.", "20 Chinese Lantern for 80 WL"},
		{"confirmation, two locks", "Purchase Confirmation|You'll give:|(1) Diamond Lock|(50) World Locks|You'll get:|(30) Chinese Lantern|Are you sure you want to make this purchase?", "Usual price", "5 WL each.", "30 Chinese Lantern for 1.5 DL"},
		{"old confirmation", "Purchase Items|Are you SUre you want to pay 7 World Locks for|1 Chinese Lantern?|Ca c o", "Too expensive", "40% more", "1 Chinese Lantern for 7 WL"},
		{"label", "Chinese Lantern DigiVend Machine|5 World Locks each", "Usual price", "5 WL each.", "Chinese Lantern"},
		{"label, long name", "Surgical Antiseptic Vending|Machine|IO per World Lock", "Too expensive", "10 for 1 WL", "Surgical Antiseptic"},
		{"own machine", "DigiVend Machine|4 x Mannequin|Value Check: Based on current trading, this item is priced average.|Empty the machine|(DigiVend Machine will not function when price is set to 0)|Price 4|World Locks per Item|Items per World Lock|You have earned 59353 World Locks.", "4 for 1 WL", "Set your price", "Mannequin"},
		{"own machine, upper part", "DigiVend Machine|The machine contains a total of 1 Ghostking's Glory.|For a cost of:|3000 x World Locks|You will get:|1 x Ghostking's Glory|You have 1 Ghostking's Glory in your backpack.|Add them to the machine", "18 DL each", "Set your price", "Ghostking's Glory"},
	} {
		v, mark, ok := shopTwice(st, strings.Split(c.text, "|")...)
		if !v.Found || v.Advice.Tool != c.tool || !strings.Contains(v.Advice.Why, c.why) || !strings.Contains(v.Facts, c.facts) {
			t.Errorf("%s: %+v", c.name, v)
		}
		if own := strings.HasPrefix(c.name, "own"); ok == own || ok && (mark.W < 50 || mark.H != 24) {
			t.Errorf("%s: mark %v %v", c.name, ok, mark)
		}
		if v.Advice.Urgent != (c.tool == "Too expensive") {
			t.Errorf("%s: urgent %v", c.name, v.Advice.Urgent)
		}
		if n := utf8.RuneCountInString; n(v.Advice.Tool) > 22 || n(v.Advice.Why) > 97 || n(v.Facts) > 55 {
			t.Errorf("%s: too long: %d %d %d", c.name, n(v.Advice.Tool), n(v.Advice.Why), n(v.Facts))
		}
	}
}

func TestShopSilent(t *testing.T) {
	st := shopState(t)
	for _, text := range []string{
		"",
		"[Buyer one changed the price of Chinese Lantern to 330 World Locks each.]",
		"<seller> Chinese Lantern 5 World Locks each at my vending machine",
		"You collected 2 World Locks.|Chinese Lantern",
		"DigiVend Machine|OUT OF ORDER",
		"DigiVend Machine|This machine is empty.|Put an item in|You have earned 459 World Locks.|Withdraw World Locks",
		"Vending Hub - Checkout Counter|You can access the contents of any DigiVends connected to this hub",
		"Vending Machine 8,000|Tired of interacting with human beings? Try a Vending Machine! set a price in World Locks",
		"Vending Machine|You have to buy at least 1 World Lock's worth.",
		"Trade Confirmation|You'll give:|(28) Diamond Lock|You'll get:|(1) Chinese Lantern|Are you sure you want to make this trade?",
		"Purchase Confirmation|You'll give:|World Locks|You'll get:|(40) Coffee|Are you sure you want to make this purchase?",
		"ra Pinball Bumper Vending Machine|4 World Locks each",                                                        // the start of the name is cut off
		"Vending Machine|The machine contains a total of 49 Pinball Bumper.|For a cost of:|1 x World Lock",            // how many is not read
		"DigiVend Machine|The machine contains a total of 9 Coffee.|For a cost of:|3 x World Locks|You will get:|8 x", // can't be
	} {
		if v, _, ok := shopTwice(st, strings.Split(text, "|")...); v.Found || ok {
			t.Errorf("%q: %+v", text, v)
		}
	}
	r := NewShopReader(func() *state { return nil })
	if v, _, _, again := r.Read("Chinese Lantern Vending Machine", nil, Picture{}, time.Now()); v.Found || again {
		t.Error("no prices loaded")
	}
}

func TestShopSteady(t *testing.T) {
	st := shopState(t)
	r, now := NewShopReader(func() *state { return st }), time.Now()
	window := func(cost, stock string) []string {
		return []string{"DigiVend Machine", "The machine contains a total of " + stock + " Chinese Lantern.", "For a cost of:", cost + " x World Locks", "You will get:", "1 x Chinese Lantern"}
	}
	look := func(lines []string) (SurgeryView, bool) {
		now = now.Add(300 * time.Millisecond)
		v, _, _, again := r.Read(strings.Join(lines, " "), shopWords(lines...), Picture{}, now)
		return v, again
	}
	if v, again := look(window("4", "50")); v.Found || !again {
		t.Fatalf("shown after one look: %+v %v", v, again)
	}
	first, again := look(window("4", "50"))
	if !first.Found || again {
		t.Fatalf("%+v %v", first, again)
	}
	for i := range 150 {
		lines := window("4", "50")
		switch i % 7 {
		case 2:
			lines = window("40", "50") // a misread price
		case 4:
			lines = []string{"DigiVend Machine"}
		case 6:
			lines = append([]string{"DigiVend Machine", "machine", "contains Chinese Lantern."}, lines[2:]...) // no stock
		}
		if v, _ := look(lines); v != first {
			t.Fatalf("look %d changed it: %+v", i, v)
		}
	}
	look(window("9", "50"))
	if v, again := look(window("9", "50")); v.Advice.Tool != "Too expensive" || !v.Advice.Urgent || again {
		t.Errorf("new price: %+v", v)
	}
	if v, _ := look(nil); !v.Found {
		t.Error("gone after one missed look")
	}
	now = now.Add(shopGone)
	if v, again := look(nil); v.Found || again {
		t.Errorf("still there: %+v %v", v, again)
	}
}
