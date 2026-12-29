package core

import (
	"strings"
	"testing"
	"time"
)

// cookScreen draws the oven box: a heading and one line per ingredient, as OCR words with places.
func cookScreen(now time.Time, heading string, lines ...string) Screen {
	var words []Word
	var text []string
	y, line := 300.0, 0
	add := func(s string, x float64) {
		for _, part := range strings.Fields(s) {
			w := float64(len(part)) * 9
			words = append(words, Word{Text: part, Line: line, X: x, Y: y, W: w, H: 16})
			x += w + 6
		}
		text = append(text, s)
		line++
		y += 22
	}
	add("You toss a Flour into the oven!", 20) // chat, far left and above
	y = 300
	if heading != "" {
		add(heading, 560)
	}
	for _, l := range lines {
		add(l, 550)
	}
	return Screen{Text: strings.Join(text, "\n"), Words: words, Now: now}
}

func TestCookItemLine(t *testing.T) {
	for _, c := range []struct {
		in    string
		item  string
		state int
	}{
		{"Underdone Egg", "Egg", cookUnder}, {"Uncooked Milk", "Milk", cookRaw}, {"Cold Blueberry", "Blueberry", cookRaw},
		{"Flour", "Flour", cookPlain}, {"Cooked Chicken Meat", "Chicken Meat", cookDone},
		{"Under Underdone Chicken Meat", "Chicken Meat", cookUnder}, {"Underdcne Chicken Meal", "Chicken Meat", cookUnder},
		{"Perfect Coconut Milk", "Coconut Milk", cookPerf}, {"Overcooked Bacon", "Bacon", cookOver},
		{"Underdone osmic 5-Spice Star", "", 0}, // too broken
		{"Cooked Cosmic 5-Spice Star", "Cosmic 5-Spice Star", cookDone},
	} {
		it, st, ok := cookItemLine(c.in)
		if c.item == "" {
			if ok && it == "Cosmic 5-Spice Star" {
				continue // reading it is fine too
			}
			continue
		}
		if !ok || it != c.item || st != c.state {
			t.Errorf("%q: got %q %d %v, want %q %d", c.in, it, st, ok, c.item, c.state)
		}
	}
	for _, bad := range []string{"You toss a Milk into the oven!", "Cooking on Low", "Enter Item Name", "Egg hunt is on", "Milkshake"} {
		if _, _, ok := cookItemLine(bad); ok {
			t.Errorf("%q read as an ingredient", bad)
		}
	}
	for in, want := range map[string]int{"Cooking on Low": 1, "Cookirsn Low": 1, "Coo on Low": 1, "Cooking on Medium": 2, "Cooking on High": 3, "Cool glow": 0, "Cook 5 meals (4/5)": 0} {
		if got := cookHeading(in); got != want {
			t.Errorf("heading %q: %d, want %d", in, got, want)
		}
	}
}

func TestCookRecipesTable(t *testing.T) {
	rs := CookRecipes()
	if len(rs) < 35 {
		t.Fatalf("only %d recipes", len(rs))
	}
	for _, r := range rs {
		if r.Punch <= 0 || len(r.Steps) < 3 {
			t.Errorf("%s looks incomplete", r.Name)
		}
		for _, s := range r.Steps {
			if s.At > r.Punch {
				t.Errorf("%s: %s after the punch", r.Name, s.Item)
			}
		}
	}
	rs[0].Steps[0].Item = "changed"
	if cookTable[0].Steps[0].Item == "changed" {
		t.Error("CookRecipes shares its slices")
	}
}

type cookRun struct {
	t   *testing.T
	r   *CookReader
	now time.Time
}

func (c *cookRun) look(heading string, lines ...string) SurgeryView {
	v, mark, ok, _ := c.r.Look(cookScreen(c.now, heading, lines...))
	if v.Found && (len([]rune(v.Advice.Tool)) > 22 || len([]rune(v.Advice.Why)) > 95 || len([]rune(v.Facts)) > 55) {
		c.t.Errorf("too long: %+v / %q", v.Advice, v.Facts)
	}
	if v.Found && !ok && mark == (Spot{}) && v.Label != "COOKING" {
		c.t.Errorf("no label")
	}
	return v
}

func (c *cookRun) step(d time.Duration) { c.now = c.now.Add(d) }

func TestCookBerryCrepesWhole(t *testing.T) {
	c := &cookRun{t: t, r: NewCookReader(), now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	// Flour and Egg go in at 0 s.
	v := c.look("Cooking on Low", "Flour", "Cold Egg")
	if v.Found {
		t.Fatal("shown after one look")
	}
	c.step(300 * time.Millisecond)
	v = c.look("Cooking on Low", "Flour", "Cold Egg")
	if !v.Found || v.Label != "COOKING" {
		t.Fatalf("not found: %+v", v)
	}
	if !strings.Contains(v.Facts, "Berry Crepes") || !strings.HasPrefix(v.Advice.Tool, "Milk in 2") {
		t.Fatalf("start: %+v %q", v.Advice, v.Facts)
	}
	// Counts down smoothly with the same reading.
	c.step(10 * time.Second)
	v = c.look("Cooking on Low", "Flour", "Underdone Egg")
	c.step(300 * time.Millisecond)
	v = c.look("Cooking on Low", "Flour", "Underdone Egg")
	if v.Advice.Tool != "Milk in 17s" {
		t.Fatalf("at 10 s: %+v", v.Advice)
	}
	c.step(14 * time.Second) // 24.6 s
	v = c.look("Cooking on Low", "Flour", "Underdone Egg")
	if !v.Advice.Urgent || v.Advice.Tool != "Milk in 3s" {
		t.Fatalf("at 24.6 s: %+v", v.Advice)
	}
	c.step(2 * time.Second) // 26.6 s
	v = c.look("Cooking on Low", "Flour", "Underdone Egg")
	if v.Advice.Tool != "Add Milk now" || !v.Advice.Urgent {
		t.Fatalf("at 26.6 s: %+v", v.Advice)
	}
	c.step(500 * time.Millisecond)
	c.look("Cooking on Low", "Flour", "Underdone Egg", "Uncooked Milk")
	c.step(300 * time.Millisecond)
	v = c.look("Cooking on Low", "Flour", "Underdone Egg", "Uncooked Milk")
	if !strings.HasPrefix(v.Advice.Tool, "Blueberry in 1") {
		t.Fatalf("after milk: %+v", v.Advice)
	}
	c.step(12 * time.Second) // 40.0 s
	v = c.look("Cooking on Low", "Flour", "Cooked Egg", "Underdone Milk")
	c.step(300 * time.Millisecond)
	v = c.look("Cooking on Low", "Flour", "Cooked Egg", "Underdone Milk")
	if v.Advice.Tool != "Add Blueberry now" {
		t.Fatalf("at 40 s: %+v", v.Advice)
	}
	c.step(300 * time.Millisecond)
	c.look("Cooking on Low", "Flour", "Cooked Egg", "Underdone Milk", "Cold Blueberry")
	c.step(300 * time.Millisecond)
	v = c.look("Cooking on Low", "Flour", "Cooked Egg", "Underdone Milk", "Cold Blueberry")
	if !strings.HasPrefix(v.Advice.Tool, "Punch in 2") || !strings.Contains(v.Advice.Why, "1:00") || !strings.Contains(v.Advice.Why, "2 Sugar") {
		t.Fatalf("waiting to punch: %+v", v.Advice)
	}
	c.step(19 * time.Second) // 59.9 s
	v = c.look("Cooking on Low", "Flour", "Cooked Egg", "Cooked Milk", "Cooked Blueberry")
	c.step(300 * time.Millisecond)
	v = c.look("Cooking on Low", "Flour", "Cooked Egg", "Cooked Milk", "Cooked Blueberry")
	if v.Advice.Tool != "PUNCH NOW" || !v.Advice.Urgent {
		t.Fatalf("at 60 s: %+v", v.Advice)
	}
	// Burning.
	c.look("Cooking on Low", "Flour", "Overcooked Egg", "Cooked Milk", "Cooked Blueberry")
	c.step(300 * time.Millisecond)
	v = c.look("Cooking on Low", "Flour", "Overcooked Egg", "Cooked Milk", "Cooked Blueberry")
	if v.Advice.Tool != "PUNCH NOW" || !strings.Contains(v.Advice.Why, "past Perfect") {
		t.Fatalf("burning: %+v", v.Advice)
	}
	// Punched: the box is gone. Held for a moment, then nothing.
	c.step(300 * time.Millisecond)
	v, _, _, _ = c.r.Look(Screen{Text: "You cooked up a tasty Berry Crepes! (100%)", Now: c.now})
	if !v.Found {
		t.Fatal("not held")
	}
	c.step(3 * time.Second)
	v, _, _, _ = c.r.Look(Screen{Text: "You cooked up a tasty Berry Crepes! (100%)", Now: c.now})
	if v.Found {
		t.Fatal("still shown after the box left")
	}
}

func TestCookMediumAndChoice(t *testing.T) {
	c := &cookRun{t: t, r: NewCookReader(), now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	c.look("Cooking on Medium", "Flour")
	c.step(300 * time.Millisecond)
	v := c.look("Cooking on Medium", "Flour")
	if v.Advice.Tool != "Which recipe?" || !strings.Contains(v.Facts, "Medium") {
		t.Fatalf("flour alone: %+v %q", v.Advice, v.Facts)
	}
	// Sweet Potato Tots: Flour and Onion at 0, Egg at 6.3 s on Low = 3.15 s on Medium.
	c.look("Cooking on Medium", "Flour", "Cold Onion")
	c.step(300 * time.Millisecond)
	v = c.look("Cooking on Medium", "Flour", "Cold Onion")
	if !strings.Contains(v.Facts, "Sweet Potato Tots") || !strings.Contains(v.Advice.Tool, "Egg") || !strings.Contains(v.Advice.Why, "Sweet Potato Mash too") {
		t.Fatalf("tots: %+v %q", v.Advice, v.Facts)
	}
	if !v.Advice.Urgent {
		t.Fatalf("egg is due within 3 s: %+v", v.Advice)
	}
	// Pinned recipe.
	r := NewCookReader()
	r.SetRecipe("Coconut Tart")
	c2 := &cookRun{t: t, r: r, now: c.now}
	c2.look("Cooking on Low", "Flour")
	c2.step(300 * time.Millisecond)
	v = c2.look("Cooking on Low", "Flour")
	if !strings.Contains(v.Facts, "Coconut Tart") || !strings.Contains(v.Advice.Tool, "Rice") {
		t.Fatalf("pinned: %+v %q", v.Advice, v.Facts)
	}
}

func TestCookHeatQuestion(t *testing.T) {
	r := NewCookReader()
	now := time.Now()
	words := []Word{
		{Text: "At", Line: 0, X: 100, Y: 100, W: 20, H: 16}, {Text: "what", Line: 0, X: 126, Y: 100, W: 40, H: 16},
		{Text: "temperature", Line: 0, X: 172, Y: 100, W: 100, H: 16}, {Text: "do", Line: 0, X: 278, Y: 100, W: 20, H: 16},
		{Text: "you", Line: 0, X: 304, Y: 100, W: 30, H: 16}, {Text: "want", Line: 0, X: 340, Y: 100, W: 40, H: 16},
		{Text: "to", Line: 0, X: 386, Y: 100, W: 20, H: 16}, {Text: "cook", Line: 0, X: 412, Y: 100, W: 40, H: 16},
		{Text: "Low", Line: 1, X: 100, Y: 140, W: 30, H: 16}, {Text: "Medium", Line: 2, X: 100, Y: 180, W: 60, H: 16},
	}
	v, mark, ok, _ := r.Look(Screen{Text: "At what temperature do you want to cook\nLow\nMedium", Words: words, Now: now})
	if !v.Found || v.Advice.Tool != "Choose Low heat" || !ok || mark.Y != 140 {
		t.Fatalf("%+v %+v %v", v, mark, ok)
	}
}

func TestCookSteadyAndTypos(t *testing.T) {
	c := &cookRun{t: t, r: NewCookReader(), now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	readings := [][]string{
		{"Cooking on Low", "Cold Space Poop"},
		{"Coo on Low", "Cold Space Poop"},
		{"Cookirsn Low", "Cold Space Pocp"},
		{"", "Cold Space Poop"}, // heading not read, single line: not a box
		{"Cooking on Low"},      // the ingredient line lost
	}
	shown, flips, last := 0, 0, ""
	for i := range 150 {
		r := readings[i%len(readings)]
		v := c.look(r[0], r[1:]...)
		if v.Found {
			shown++
			if last != "" && v.Advice.Tool != last && !strings.Contains(v.Advice.Tool, "in ") {
				flips++
			}
			last = v.Advice.Tool
			if !strings.Contains(v.Facts, "Alien Bloodied") && !strings.Contains(v.Facts, "Festering") && v.Advice.Tool != "Which recipe?" {
				t.Fatalf("look %d: %+v %q", i, v.Advice, v.Facts)
			}
		}
		c.step(150 * time.Millisecond)
	}
	if shown < 140 || flips > 0 {
		t.Fatalf("shown %d of 150, %d flips", shown, flips)
	}
	// A lost line while the box stays in view does not restart the clock.
	c = &cookRun{t: t, r: NewCookReader(), now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	for range 2 {
		c.look("Cooking on Low", "Flour", "Cold Egg")
		c.step(200 * time.Millisecond)
	}
	for range 100 { // 20 s in view
		c.look("Cooking on Low", "Flour", "Cold Egg")
		c.step(200 * time.Millisecond)
	}
	for range 3 {
		c.look("Cooking on Low", "Cold Egg")
		c.step(200 * time.Millisecond)
	}
	v := c.look("Cooking on Low", "Flour", "Cold Egg")
	if !strings.HasPrefix(v.Advice.Tool, "Milk in 6") {
		t.Fatalf("clock restarted: %+v %q", v.Advice, v.Facts)
	}
}

func TestCookNoFalseAlarm(t *testing.T) {
	r := NewCookReader()
	now := time.Now()
	for i, text := range []string{
		"Quest progress\nCook 5 meals (4/5)\nExperience Goal: Cook 5 meals (4/5)",
		"You toss a Water Bucket into the oven!\nYou toss a Flour into the oven!",
		"Cool glow\nEgg\nMilk",
		"Pulse: Steady\nTemp: 98.6\nStatus: Awake\nIncisions: 0",
		"Enter Item Name\nTRASH\nDROP\nEgg\nMilk\nFlour",
		"There's no more room in the oven",
	} {
		for k := range 3 {
			v, _, _, _ := r.Look(Screen{Text: text, Now: now.Add(time.Duration(i*3+k) * time.Second)})
			if v.Found {
				t.Errorf("%q: found %+v", text, v.Advice)
			}
		}
	}
}

func TestCookGameTimer(t *testing.T) {
	c := &cookRun{t: t, r: NewCookReader(), now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	s := cookScreen(c.now, "Cooking on Low", "Cold Space Poop")
	s.Words = append(s.Words, Word{Text: "0:15", Line: 99, X: 570, Y: 270, W: 36, H: 16}) // above the box
	c.r.Look(s)
	s.Now = s.Now.Add(200 * time.Millisecond)
	v, _, _, _ := c.r.Look(s)
	// Alien Bloodied Brains Strudel or Festering Urchin: next steps differ, but the clock comes from the timer.
	if !strings.Contains(v.Facts, "0:15") {
		t.Fatalf("timer not used: %q", v.Facts)
	}
}
