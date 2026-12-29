package core

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Cooking help: reads the box the game shows over a cooking oven and says what to add next and when.
// It only reads and shows; it never presses anything.
//
// What the game shows (seen on screenshots): after the first ingredient a box over the oven reads
// "Cooking on Low" (or Medium, High), then one line per ingredient: the name alone for ingredients that do
// not cook (like Flour), otherwise a state and the name: "Cold Blueberry", "Uncooked Milk", "Underdone Egg",
// "Cooked Rice". The wiki adds "Perfect". Names for food past Perfect were not seen; "Overcooked" and "Burnt"
// are guesses. The wrench window of the oven asks "At what temperature do you want to cook with?" and has a
// "Display Timer" box; what that timer looks like was not seen, so any m:ss or "12s" next to the box is used.
//
// The recipe table is from the Growtopia Wiki (Guide:Cooking and its recipe templates). All times there are
// for Low heat; the wiki says to halve them for Medium and divide by three for High.

// CookStep is one ingredient of a recipe. At is the time on Low heat in seconds after the first ingredient;
// -1 means any time.
type CookStep struct {
	Item  string  `json:"item"`
	Count int     `json:"count"`
	At    float64 `json:"at"`
	Spice bool    `json:"spice"` // Salt, Sugar or Pepper: optional, any time
	Note  string  `json:"note,omitempty"`
}

// CookRecipe is one oven recipe. Punch is when to punch the oven (food perfect) on Low, in seconds.
type CookRecipe struct {
	Name  string     `json:"name"`
	Note  string     `json:"note,omitempty"`
	Steps []CookStep `json:"steps"`
	Punch float64    `json:"punch"`
}

// CookRecipes lists every recipe the wiki gives times for.
func CookRecipes() []CookRecipe {
	out := make([]CookRecipe, len(cookTable))
	for i, r := range cookTable {
		out[i] = r
		out[i].Steps = slices.Clone(r.Steps)
	}
	return out
}

const cookAny = -1

func cs(item string, at float64) CookStep { return CookStep{Item: item, Count: 1, At: at} }
func cookSpice(item string, n int) CookStep {
	return CookStep{Item: item, Count: n, At: cookAny, Spice: true}
}

// cookTable: Growtopia Wiki, Template:<Name>Recipe, read December 2026. Only what the wiki states.
// Failed Butter Lamb is left out: the wiki shows the Detective Butter Lamb recipe for it.
var cookTable = []CookRecipe{
	{Name: "Alien Bloodied Brains Strudel", Note: "Mutant Kitchen only", Punch: 106, Steps: []CookStep{cs("Space Poop", 0), cs("Zombie Brain", 19.7), cs("Slime", 49.7), cs("Putrid Gas", 105)}},
	{Name: "Apple Strudel", Punch: 83, Steps: []CookStep{cs("Apple", 0), cs("Honey", cookAny), cs("Dough", 23.3), cs("Egg", 23.3), cookSpice("Salt", 1), cookSpice("Sugar", 2)}},
	{Name: "Arroz Con Pollo", Punch: 100, Steps: []CookStep{cs("Rice", 0), cs("Onion", 33.7), cs("Chicken Meat", 33.7), cs("Tomato", 70), cookSpice("Salt", 1), cookSpice("Pepper", 2)}},
	{Name: "BBQ Bacon Burger", Punch: 66, Steps: []CookStep{cs("Ground Beef", 0), cs("Dough", 6.3), cs("Bacon", 16.3), cs("Tomato", 36.3), cs("Lettuce", 65), cookSpice("Salt", 1), cookSpice("Pepper", 1), cookSpice("Sugar", 1)}},
	{Name: "Beer-Battered Fish And Chips", Punch: 120, Steps: []CookStep{cs("Green Beer", 0), cs("Flour", 0), cs("Potato", 0), cs("Fish Chunk", 87), cookSpice("Salt", 1), cookSpice("Pepper", 1)}},
	{Name: "Berry Crepes", Punch: 60, Steps: []CookStep{cs("Flour", 0), cs("Egg", 0), cs("Milk", 26.7), cs("Blueberry", 40), cookSpice("Sugar", 2)}},
	{Name: "Blood Truffle Biscuits with Sweet Radish Pie", Punch: 74.6, Steps: []CookStep{cs("Flour", 0), cs("Honey", 0), cs("Beat-root Puree", 0), cs("Coconut Milk", 1.9), cs("Baking Chocolate", 24.5)}},
	{Name: "Chips And Guacamole", Note: "also makes Nacho Fidget Spinner", Punch: 66, Steps: []CookStep{cs("Salsa", 0), cs("Water Bucket", 0), cs("Corn Meal", 0), cs("Lemon", 65), cs("Avocado", 65), cookSpice("Salt", 2)}},
	{Name: "Chocolate Bunny", Punch: 60, Steps: []CookStep{cs("Egg", 0), cs("Baking Chocolate", 10), cs("Chocolate Sprinkles Block", 44), cs("Marshmallow", 50), cookSpice("Sugar", 2)}},
	{Name: "Chocolate Easter Bilby", Note: "needs Cooking Recipe - Chocolate Easter Bilby", Punch: 60, Steps: []CookStep{cs("Easter Egg - Growtopia", 0), cs("Baking Chocolate", 10), cs("Chocolate Sprinkles Block", 44), cs("Marshmallow", 50), cookSpice("Sugar", 2)}},
	{Name: "Coconut Tart", Punch: 100, Steps: []CookStep{cs("Flour", 0), cs("Rice", 0), cs("Coconut Milk", 27), cs("Baking Chocolate", 50), cs("Cherry", 90)}},
	{Name: "Composer's Cookie", Punch: 75, Steps: []CookStep{cs("Flour", 0), cs("Honey", cookAny), cs("Beat-root Puree", cookAny), cs("Chocolate Sprinkles Block", 58), cs("Cherry", 65), cookSpice("Sugar", 2)}},
	{Name: "Deep-Fried Tropical Ice Cream", Punch: 83, Steps: []CookStep{cs("Pineapple Slice", 0), cs("Orange Juice", 43), cs("Milk", 50), cs("Blueberry", 63), cs("Crushed Ice", 82), cookSpice("Sugar", 2)}},
	{Name: "Detective Butter Lamb", Punch: 72.5, Steps: []CookStep{cs("Coconut Milk", 0), cs("Corn Meal", 6), cs("Bacon", 22.5), cs("Milk", 39.5), cs("Habanero Pepper", 62), {Item: "Sugar", Count: 2, At: cookAny, Spice: true, Note: "2-3"}}},
	{Name: "Dumplings Hat", Punch: 116, Steps: []CookStep{cs("Cosmic 5-Spice Star", 0), cs("Onion", 50), cs("Chicken Meat", 51), cs("Dough", 58.5), cs("Lettuce", 115), cookSpice("Pepper", 1), cookSpice("Salt", 1)}},
	{Name: "Eggnog", Punch: 73, Steps: []CookStep{cs("Coconut Milk", 0), cs("Egg", 13), cs("Milk", 40), cs("Ground Nutmeg", 72), cs("Crushed Ice", 72), cookSpice("Sugar", 2)}},
	{Name: "Eggs Benedict", Punch: 60, Steps: []CookStep{cs("Dough", 0), cs("Egg", 0), cs("Bacon", 10), cs("Milk", 26), cookSpice("Salt", 1)}},
	{Name: "Festering Urchin & Poop Pie", Note: "Mutant Kitchen only", Punch: 106, Steps: []CookStep{cs("Space Poop", 0), cs("Gruel", 53), cs("Rotting Sea Goo", 61), cs("Sea Urchin", 69)}},
	{Name: "Flashback Flan", Punch: 60, Steps: []CookStep{cs("Egg", 0), cs("Chrono-Luminescent Liquid", 10), cs("Milk", 26), cs("Tomato", 29), cookSpice("Salt", 1), cookSpice("Pepper", 1)}},
	{Name: "Gemonade", Punch: 40, Steps: []CookStep{cs("Water Bucket", 0), cs("Orange Juice", 0), cs("Lemon", 38), cs("Sprig of Mint", 38), cookSpice("Sugar", 3)}},
	{Name: "Gingerbread Cookie", Note: "95% or more makes Gingerbread Man", Punch: 80, Steps: []CookStep{cs("Gingerbread Dough", 0), cs("Honey", cookAny), cs("Egg", 20), cs("Baking Chocolate", 30), cs("Chocolate Sprinkles Block", 63), cookSpice("Sugar", 2)}},
	{Name: "Glutton's Gazpacho", Punch: 90, Steps: []CookStep{cs("Primordial Soup", 0), cs("Onion", 23), cs("Tomato", 60), cs("Lemon", 89), cookSpice("Pepper", 1), cookSpice("Sugar", 1)}},
	{Name: "Growlectables", Punch: 103, Steps: []CookStep{cs("Flour", 0), cs("Caramel", 0), cs("Pineapple Slice", 20), cs("Blueberry", 83), cs("Cherry", 93), cookSpice("Sugar", 3)}},
	{Name: "Heart Cookies", Punch: 115, Steps: []CookStep{cs("Cosmic 5-Spice Star", 0), cs("Dough", 56), cs("Chocolate Sprinkles Block", 98), cs("Honey", cookAny)}},
	{Name: "Homemade Fish Taco", Punch: 60, Steps: []CookStep{cs("Salsa", 0), cs("Dough", 0), cs("Fish Chunk", 26.5), cs("Swiss Cheese Block", 49), cs("Lettuce", 57), cookSpice("Salt", 1), cookSpice("Pepper", 1)}},
	{Name: "Hot Chocolate", Punch: 50, Steps: []CookStep{cs("Water Bucket", 0), cs("Baking Chocolate", 0), cs("Honey", cookAny), cs("Milk", 16), cs("Marshmallow", 40), cookSpice("Sugar", 3)}},
	{Name: "Magnifico Carne Guacamole", Note: "60-80% Bueno, 81-95% Sabroso, 96-100% Perfecto", Punch: 66, Steps: []CookStep{cs("Ground Beef", 0), cs("Bacon", 16), cs("Tomato", 36), cs("Chips And Guacamole", 53), cs("Lemon", 65), cookSpice("Salt", 1), cookSpice("Pepper", 1)}},
	{Name: "Nutri-goop", Punch: 66.3, Steps: []CookStep{cs("Corn Meal", 0), cs("Egg", 6.3), cs("Sweet Potato Mash", 6.3), cs("Gruel", 13), cs("Milk", 33), cookSpice("Sugar", 2)}},
	{Name: "Pet Stinky Onion", Note: "needs 100%", Punch: 90, Steps: []CookStep{cs("Primordial Soup", 0), cs("Onion", 28), cs("Habanero Pepper", 80), cs("Putrid Gas", 90), {Item: "Salt", Count: 3, At: cookAny, Spice: true}}},
	{Name: "Pet Twin Cherries", Note: "needs 95% or more", Punch: 90, Steps: []CookStep{cs("Primordial Soup", 0), cs("Baking Chocolate", 40), cs("Marshmallow", 80), cs("Cherry", 80), cookSpice("Sugar", 2)}},
	{Name: "Pineapple Pizza Slice", Punch: 81.5, Steps: []CookStep{cs("Pineapple Slice", 0), cs("Dough", 22), cs("Bacon", 32), cs("Tomato", 51), cs("Swiss Cheese Block", 71)}},
	{Name: "Pineapple Turnover", Punch: 83, Steps: []CookStep{cs("Pineapple Slice", 0), cs("Dough", 23), cs("Pineapple Daiquiri", 43), cs("Cherry", 73), cookSpice("Sugar", 2)}},
	{Name: "Pumpkin Pie", Punch: 81, Steps: []CookStep{cs("Gingerbread Dough", 0), cs("Egg", 20), cs("Milk", 46), cs("Pumpkin Block", 54), cs("Ground Nutmeg", 80), cookSpice("Salt", 1), cookSpice("Sugar", 1)}},
	{Name: "Putrid Gas Filled Blood Maggot Crepes", Note: "Mutant Kitchen only", Punch: 33, Steps: []CookStep{cs("Milk", 0), cs("Rotten Egg", 3), cs("Burnt Slime", 10), cs("Putrid Gas", 32), cookSpice("Salt", 1)}},
	{Name: "Rotting Fish Guts Club Sandwich", Note: "Mutant Kitchen only", Punch: 45, Steps: []CookStep{cs("Rotting Sea Goo", 0), cs("Fish Chunk", 12), cs("Tomato", 15), cs("Burnt Slime", 22), cookSpice("Salt", 1)}},
	{Name: "Skill Spice", Punch: 116, Steps: []CookStep{cs("Cosmic 5-Spice Star", 0), cs("Rice", 16), cs("Onion", 50), cs("Milk", 83), cs("Tomato", 86), cookSpice("Salt", 1), cookSpice("Sugar", 1), cookSpice("Pepper", 1)}},
	{Name: "Sweet Potato Tots", Punch: 66.3, Steps: []CookStep{cs("Flour", 0), cs("Onion", 0), cs("Egg", 6.3), cs("Sweet Potato Mash", 6.3), cs("Bacon", 16.3), cookSpice("Salt", 1), cookSpice("Pepper", 2)}},
	{Name: "Trawlerman's Friend", Punch: 107, Steps: []CookStep{cs("Large Frozen Chunk", 0), cs("Large Radioactive Bit", 47), cs("Cobweb", 77), cs("Pumpkin Candy", 100)}},
}

// Short names that fit the advice line.
var cookShort = map[string]string{
	"Chocolate Sprinkles Block": "Choc Sprinkles", "Chrono-Luminescent Liquid": "Chrono Liquid",
	"Cosmic 5-Spice Star": "Cosmic Spice", "Easter Egg - Growtopia": "Easter Egg", "Chips And Guacamole": "Chips & Guac",
	"Large Radioactive Bit": "Radioactive Bit", "Large Frozen Chunk": "Frozen Chunk", "Swiss Cheese Block": "Swiss Cheese",
	"Pineapple Daiquiri": "Daiquiri", "Sweet Potato Mash": "Potato Mash", "Gingerbread Dough": "Gingerb. Dough",
}

func cookName(item string) string {
	if s, ok := cookShort[item]; ok {
		return s
	}
	if len(item) > 15 {
		return item[:14] + "."
	}
	return item
}

// Ingredient states in the box, from raw to past perfect. cookPlain is an ingredient that does not cook.
const (
	cookPlain = -1
	cookRaw   = 0
	cookUnder = 1
	cookDone  = 2
	cookPerf  = 3
	cookOver  = 4
)

var cookStates = []struct {
	word  string
	level int
}{
	{"overcooked", cookOver}, {"burnt", cookOver}, {"burned", cookOver}, {"uncooked", cookRaw}, {"underdone", cookUnder},
	{"perfect", cookPerf}, {"cooked", cookDone}, {"cold", cookRaw},
}

var cookItems = func() []string { // every ingredient name, longest first
	var out []string
	for _, r := range cookTable {
		for _, s := range r.Steps {
			if !slices.Contains(out, s.Item) {
				out = append(out, s.Item)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return len(letters(out[i])) > len(letters(out[j])) })
	return out
}()

// cookItemLine reads one line of the box: an ingredient and its state. ok is false for anything else.
func cookItemLine(text string) (item string, state int, ok bool) {
	flat := letters(text)
	if len(flat) < 3 || len(flat) > 40 {
		return "", 0, false
	}
	for _, it := range cookItems {
		want := letters(it)
		var rest string
		if i := strings.LastIndex(flat, want); i >= 0 && i+len(want) == len(flat) {
			rest = flat[:i]
		} else if k := cookTail(flat, want); k > 0 {
			rest = flat[:len(flat)-k]
		} else {
			continue
		}
		if rest == "" {
			return it, cookPlain, true
		}
		for _, s := range cookStates {
			if j := strings.LastIndex(rest, s.word); j >= 0 && j+len(s.word) == len(rest) && j <= 6 {
				return it, s.level, true
			}
			if len(s.word) >= 8 && len(rest) >= len(s.word)-1 && len(rest) <= len(s.word)+5 && near(rest, s.word) {
				return it, s.level, true
			}
		}
		return "", 0, false // a longer text that ends in an ingredient name, like a chat line
	}
	return "", 0, false
}

// cookTail gives how many letters at the end of flat read as want, with one letter wrong, missing or extra;
// 0 if they do not. Only for long names.
func cookTail(flat, want string) int {
	if len(want) < 8 {
		return 0
	}
	for _, k := range []int{len(want), len(want) - 1, len(want) + 1} {
		if k <= len(flat) && near(flat[len(flat)-k:], want) {
			return k
		}
	}
	return 0
}

// cookClose: same length, at most one wrong letter.
func cookClose(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	d := 0
	for i := range a {
		if a[i] != b[i] {
			d++
		}
	}
	return d <= 1
}

var reCookHeat = regexp.MustCompile(`(?i)\bc\w{0,7}\s*(?:on|o|n)?\s*(low|medium|high|med|hiqh|1ow|iow)\b`)

// cookHeading reads "Cooking on Low". heat is 1, 2, 3 or 0 if the line is something else.
func cookHeading(text string) int {
	flat := letters(text)
	if len(flat) > 18 || !strings.HasPrefix(flat, "c") {
		return 0
	}
	m := reCookHeat.FindStringSubmatch(text)
	if m == nil || !(near(flat, "cookingon") || strings.HasPrefix(flat, "coo") || strings.HasPrefix(flat, "cook")) {
		return 0
	}
	switch strings.ToLower(m[1]) {
	case "medium", "med":
		return 2
	case "high", "hiqh":
		return 3
	}
	return 1
}

type cookLine struct {
	text       string
	x, y, w, h float64
	geo        bool
}

func cookLines(s Screen) []cookLine {
	if len(s.Words) == 0 {
		var out []cookLine
		for _, t := range strings.Split(s.Text, "\n") {
			if t = strings.TrimSpace(t); t != "" {
				out = append(out, cookLine{text: t})
			}
		}
		return out
	}
	byLine := map[int][]Word{}
	var keys []int
	for _, w := range s.Words {
		if _, ok := byLine[w.Line]; !ok {
			keys = append(keys, w.Line)
		}
		byLine[w.Line] = append(byLine[w.Line], w)
	}
	sort.Ints(keys)
	var out []cookLine
	for _, k := range keys {
		ws := byLine[k]
		sort.Slice(ws, func(i, j int) bool { return ws[i].X < ws[j].X })
		// A line of the OCR can hold text from far apart places: split at wide gaps.
		start := 0
		for i := 1; i <= len(ws); i++ {
			if i < len(ws) && ws[i].X-(ws[i-1].X+ws[i-1].W) < 2.5*max(ws[i].H, ws[i-1].H) {
				continue
			}
			part := ws[start:i]
			l := cookLine{x: part[0].X, y: part[0].Y, geo: true}
			x1, y1 := 0.0, 0.0
			var texts []string
			for _, w := range part {
				texts = append(texts, w.Text)
				l.y = min(l.y, w.Y)
				x1, y1 = max(x1, w.X+w.W), max(y1, w.Y+w.H)
			}
			l.text, l.w, l.h = strings.Join(texts, " "), x1-l.x, y1-l.y
			out = append(out, l)
			start = i
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].y < out[j].y })
	return out
}

// below reports whether line b can be the next line of a box under a.
func (a cookLine) below(b cookLine) bool {
	if !a.geo || !b.geo {
		return true
	}
	h := max(a.h, b.h)
	ca, cb := a.x+a.w/2, b.x+b.w/2
	return b.y > a.y && b.y-a.y < 2.6*h && math.Abs(ca-cb) < 0.8*max(a.w, b.w, 4*h)
}

type cookItemSeen struct {
	item  string
	state int
}

// cookBox is one reading of the oven box.
type cookBox struct {
	heat  int // 0 unknown
	items []cookItemSeen
	spot  Spot
	timer float64 // seconds read from a timer next to the box, -1 none
}

func (b cookBox) key() string {
	parts := []string{strconv.Itoa(b.heat)}
	for _, it := range b.items {
		parts = append(parts, fmt.Sprintf("%s=%d", it.item, it.state))
	}
	return strings.Join(parts, "|")
}

func (b cookBox) has(item string) (int, bool) {
	for _, it := range b.items {
		if it.item == item {
			return it.state, true
		}
	}
	return 0, false
}

var reCookTimer = regexp.MustCompile(`^(?:(\d{1,2})[:.](\d{2})(?:[.,]\d{1,3})?|(\d{1,3})(?:[.,]\d)?\s?s)$`)

// cookFind looks for the box. It needs the heading with an ingredient under it, or two ingredient lines
// with a state.
func cookFind(lines []cookLine) (best cookBox, ok bool) {
	for i := 0; i < len(lines); i++ {
		heat := cookHeading(lines[i].text)
		var items []cookItemSeen
		stated := 0
		last := lines[i]
		first := i
		if heat == 0 {
			it, st, ok := cookItemLine(lines[i].text)
			if !ok || st == cookPlain {
				continue
			}
			items, stated = append(items, cookItemSeen{it, st}), 1
		}
		for j := first + 1; j < len(lines); j++ {
			if !last.below(lines[j]) {
				if lines[j].geo && lines[j].y-last.y < 0.5*max(last.h, 1) {
					continue // another text on the same height
				}
				break
			}
			it, st, ok := cookItemLine(lines[j].text)
			if !ok {
				break
			}
			if _, dup := (cookBox{items: items}).has(it); !dup {
				items = append(items, cookItemSeen{it, st})
			}
			if st != cookPlain {
				stated++
			}
			last = lines[j]
		}
		if (heat > 0 && len(items) >= 1) || stated >= 2 {
			b := cookBox{heat: heat, items: items, timer: -1}
			top := lines[first]
			if top.geo {
				x0, x1 := top.x, top.x+top.w
				for k := first; k < len(lines) && lines[k].y <= last.y; k++ {
					if lines[k].geo && lines[k].y >= top.y {
						x0, x1 = min(x0, lines[k].x), max(x1, lines[k].x+lines[k].w)
					}
				}
				b.spot = Spot{x0, top.y, x1 - x0, last.y + last.h - top.y}
				b.timer = cookTimer(lines, b.spot)
			}
			if len(b.items) > len(best.items) || best.items == nil {
				best, ok = b, true
			}
		}
	}
	return best, ok
}

// cookTimer finds a time written just above or below the box.
func cookTimer(lines []cookLine, box Spot) float64 {
	for _, l := range lines {
		if !l.geo {
			continue
		}
		cx := l.x + l.w/2
		if cx < box.X-box.W/2 || cx > box.X+box.W*1.5 {
			continue
		}
		if l.y > box.Y-1.6*box.H && l.y < box.Y+2.2*box.H && (l.y < box.Y || l.y > box.Y+box.H-l.h/2) {
			m := reCookTimer.FindStringSubmatch(strings.TrimSpace(l.text))
			if m == nil {
				continue
			}
			if m[3] != "" {
				n, _ := strconv.Atoi(m[3])
				return float64(n)
			}
			mi, _ := strconv.Atoi(m[1])
			se, _ := strconv.Atoi(m[2])
			if se < 60 {
				return float64(mi*60 + se)
			}
		}
	}
	return -1
}

// cookAsk finds the oven question about the heat, and the Low choice.
func cookAsk(s Screen, lines []cookLine) (Spot, bool) {
	at := -1
	for i, l := range lines {
		if f := letters(l.text); near(f, "temperaturedoyouwanttocook") {
			at = i
			break
		}
	}
	if at < 0 {
		return Spot{}, false
	}
	for _, l := range lines[at+1:] {
		if f := letters(l.text); (f == "low" || f == "iow" || f == "1ow") && l.geo {
			return Spot{l.x, l.y, l.w, l.h}, true
		}
	}
	return Spot{}, true
}

// CookReader gives a steady view of an oven.
type CookReader struct {
	pinned string // a recipe chosen in the app, "" to guess from the ingredients

	box     cookBox // the reading that is shown
	next    cookBox
	wait    bool
	shown   bool
	good    time.Time // last good reading
	start   time.Time // when the first ingredient went in, by our clock
	rough   bool      // start was guessed from later ingredients
	clocked bool      // start came from the game's timer
	asking  bool
	askSpot Spot
}

func NewCookReader() *CookReader { return &CookReader{} }

// SetRecipe pins a recipe by name; "" lets the reader guess it from the ingredients.
func (r *CookReader) SetRecipe(name string) { r.pinned = name }

const (
	cookGone   = 2500 * time.Millisecond
	cookForget = 30 * time.Second // the player may walk away from the oven for a while
)

// Look reads one screen.
func (r *CookReader) Look(s Screen) (SurgeryView, Spot, bool, bool) {
	lines := cookLines(s)
	if spot, ok := cookAsk(s, lines); ok {
		r.reset()
		r.asking, r.askSpot, r.good, r.shown = true, spot, s.Now, true
		v := SurgeryView{Found: true, Label: "COOKING", Text: s.Text,
			Advice: Advice{Tool: "Choose Low heat", Why: "Wiki times are for Low. Medium halves them, High cuts them to a third."},
			Facts:  "Heat: Low is easiest to time"}
		return v, spot, spot != Spot{}, false
	}
	b, found := cookFind(lines)
	if !found {
		r.wait = false
		if r.shown && s.Now.Sub(r.good) < cookGone {
			return r.view(s), r.mark(), r.mark() != Spot{}, true
		}
		r.shown = false
		if s.Now.Sub(r.good) > cookForget {
			r.reset()
		}
		return SurgeryView{Text: s.Text}, Spot{}, false, false
	}
	r.asking = false
	if b.heat == 0 && r.box.heat > 0 {
		b.heat = r.box.heat // the heading was not read this time
	}
	// Ingredients never leave the oven. A line missing while the box stays in view is a misreading; a box that
	// comes back without them after being gone is a new dish.
	if !r.start.IsZero() && !r.box.items2().subset(b) {
		if s.Now.Sub(r.good) >= cookGone {
			r.reset()
		} else {
			for _, it := range r.box.items {
				if _, in := b.has(it.item); !in {
					b.items = append(b.items, it)
				}
			}
		}
	}
	if !r.good.IsZero() && s.Now.Sub(r.good) > cookForget {
		r.reset()
	}
	if r.box.key() != b.key() || !r.shown {
		if !r.wait || r.next.key() != b.key() {
			r.next, r.wait = b, true
			if r.start.IsZero() {
				r.startClock(b, s.Now) // the first look counts for the clock
			}
			if r.shown && s.Now.Sub(r.good) < cookGone {
				return r.view(s), r.mark(), r.mark() != Spot{}, true
			}
			return SurgeryView{Text: s.Text}, Spot{}, false, true
		}
	}
	r.box, r.wait, r.good, r.shown = b, false, s.Now, true
	if r.start.IsZero() {
		r.startClock(b, s.Now)
	}
	if b.timer >= 0 {
		r.start, r.rough, r.clocked = s.Now.Add(-time.Duration(b.timer*float64(time.Second))), false, true
	}
	return r.view(s), r.mark(), r.mark() != Spot{}, false
}

func (r *CookReader) reset() {
	*r = CookReader{pinned: r.pinned}
}

type cookItemSet []cookItemSeen

func (b cookBox) items2() cookItemSet { return b.items }

// subset: every ingredient that was in the box is still there (ingredients never leave).
func (s cookItemSet) subset(b cookBox) bool {
	for _, it := range s {
		if _, ok := b.has(it.item); !ok {
			return false
		}
	}
	return true
}

func (r *CookReader) startClock(b cookBox, now time.Time) {
	if b.timer >= 0 {
		r.start, r.clocked = now.Add(-time.Duration(b.timer*float64(time.Second))), true
		return
	}
	// With only first ingredients in, the cooking just started. Later ones mean it started at least that long ago.
	late := 0.0
	cands := r.candidates(b, 0)
	if len(cands) > 0 {
		for _, it := range b.items {
			at := math.Inf(1)
			for _, c := range cands {
				if st := cookStepOf(c, it.item); st != nil && st.At >= 0 {
					at = min(at, st.At)
				}
			}
			if !math.IsInf(at, 1) {
				late = max(late, at)
			}
		}
	}
	late /= float64(max(b.heat, 1))
	r.start, r.rough = now.Add(-time.Duration(late*float64(time.Second))), late > 0
}

func cookStepOf(c *CookRecipe, item string) *CookStep {
	for i := range c.Steps {
		if c.Steps[i].Item == item {
			return &c.Steps[i]
		}
	}
	return nil
}

// candidates: recipes that hold every ingredient in the box. elapsed (Low seconds) drops recipes whose
// first ingredients are still missing well after the start.
func (r *CookReader) candidates(b cookBox, elapsed float64) []*CookRecipe {
	if r.pinned != "" {
		for i := range cookTable {
			if strings.EqualFold(cookTable[i].Name, r.pinned) {
				return []*CookRecipe{&cookTable[i]}
			}
		}
	}
	var all []*CookRecipe
	for i := range cookTable {
		c := &cookTable[i]
		fits := true
		for _, it := range b.items {
			if cookStepOf(c, it.item) == nil {
				fits = false
				break
			}
		}
		if fits && len(b.items) > 0 {
			all = append(all, c)
		}
	}
	if len(all) < 2 {
		return all
	}
	// An ingredient that went in long before its time makes a recipe unlikely.
	var timely []*CookRecipe
	for _, c := range all {
		ok := true
		for _, it := range b.items {
			if st := cookStepOf(c, it.item); st != nil && st.At > elapsed+4 {
				ok = false
			}
		}
		if ok {
			timely = append(timely, c)
		}
	}
	if len(timely) > 0 {
		all = timely
	}
	if elapsed < 3 || len(all) < 2 {
		return all
	}
	var started []*CookRecipe
	for _, c := range all {
		ok := true
		for _, st := range c.Steps {
			if st.At == 0 {
				if _, in := b.has(st.Item); !in {
					ok = false
				}
			}
		}
		if ok {
			started = append(started, c)
		}
	}
	if len(started) > 0 {
		return started
	}
	return all
}

func (r *CookReader) mark() Spot {
	if r.asking {
		return r.askSpot
	}
	return r.box.spot
}

func cookClock(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	n := int(sec + 0.5)
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}

func cookIn(sec float64) string {
	n := int(math.Ceil(sec - 0.05))
	if n < 1 {
		n = 1
	}
	return fmt.Sprintf("%ds", n)
}

func cookFit(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// view makes the advice for the reading that is shown, at the time of this look.
func (r *CookReader) view(s Screen) SurgeryView {
	b := r.box
	heat := max(b.heat, 1)
	div := float64(heat)
	heatName := [4]string{"Low?", "Low", "Medium", "High"}[b.heat]
	elapsed := s.Now.Sub(r.start).Seconds()
	cands := r.candidates(b, elapsed*div)
	v := SurgeryView{Found: true, Label: "COOKING", Text: s.Text}
	clock := cookClock(elapsed)
	if r.rough {
		clock = "~" + clock
	}
	worst, perfect, cooking := cookRaw, 0, 0
	for _, it := range b.items {
		if it.state != cookPlain {
			cooking++
			worst = max(worst, it.state)
			if it.state == cookPerf {
				perfect++
			}
		}
	}
	if len(cands) == 0 {
		v.Facts = cookFit(heatName+"  ·  "+clock, 55)
		v.Advice = Advice{Tool: "Unknown recipe", Why: "These ingredients fit no recipe on the wiki. Punch when the box says Perfect."}
		if worst == cookOver {
			v.Advice = Advice{Tool: "PUNCH NOW", Why: "Something is past Perfect. Punch the oven before it burns.", Urgent: true}
		}
		return v
	}
	c := cands[0]
	if len(cands) > 1 {
		// Several recipes fit. If they agree on the next step, say it; otherwise ask for the next ingredient.
		n1, t1 := cookNext(cands[0], b)
		same := true
		for _, o := range cands[1:] {
			if n2, t2 := cookNext(o, b); n2 != n1 || t2 != t1 {
				same = false
			}
		}
		if !same {
			names := []string{}
			for _, o := range cands {
				names = append(names, o.Name)
			}
			list := strings.Join(names[:min(2, len(names))], ", ")
			if len(names) > 2 {
				list += fmt.Sprintf(" +%d more", len(names)-2)
			}
			v.Facts = cookFit(fmt.Sprintf("%d recipes fit  ·  %s  ·  %s", len(cands), heatName, clock), 55)
			v.Advice = Advice{Tool: "Which recipe?", Why: cookFit("Fits "+list+". Add the next item and I'll know.", 95)}
			if worst == cookOver {
				v.Advice = Advice{Tool: "PUNCH NOW", Why: "Something is past Perfect. Punch the oven before it burns.", Urgent: true}
			}
			return v
		}
	}
	v.Facts = cookFit(fmt.Sprintf("%s  ·  %s  ·  %s", c.Name, heatName, clock), 55)
	punch := c.Punch / div
	next, at := cookNext(c, b)
	switch {
	case worst == cookOver:
		v.Advice = Advice{Tool: "PUNCH NOW", Why: "Something is past Perfect. Punch the oven before it burns.", Urgent: true}
	case next == "" && cooking > 0 && perfect == cooking:
		v.Advice = Advice{Tool: "PUNCH NOW", Why: "Everything is Perfect. Punch the oven to take it out.", Urgent: true}
	case next == "" && elapsed >= punch-0.5:
		v.Advice = Advice{Tool: "PUNCH NOW", Why: fmt.Sprintf("It is ready at %s. Punch the oven when it says Perfect.", cookClock(punch)), Urgent: true}
	case next == "":
		left := punch - elapsed
		why := fmt.Sprintf("Punch the oven at %s, when it says Perfect.", cookClock(punch))
		if sp := cookSpices(c); sp != "" && left > 3 {
			why += " Spice if you like: " + sp + "."
		}
		v.Advice = Advice{Tool: "Punch in " + cookIn(left), Why: cookFit(why, 95), Urgent: left <= 3}
	default:
		due := at / div
		left := due - elapsed
		also := cookAlso(c, b, next, at)
		name := cookName(next)
		if at < 0 {
			v.Advice = Advice{Tool: cookFit("Add "+name, 22), Why: cookFit("Any time is fine. "+also, 95)}
			break
		}
		if left <= 0.5 {
			why := "Add it now."
			if left < -1.5 && !r.rough {
				why = fmt.Sprintf("You are %s late; add it now.", cookIn(-left))
			}
			tool := "Add " + name + " now"
			if len([]rune(tool)) > 22 {
				tool = cookFit("Add "+name, 22)
			}
			v.Advice = Advice{Tool: tool, Why: cookFit(why+" "+also, 95), Urgent: true}
			break
		}
		tool := name + " in " + cookIn(left)
		if len([]rune(tool)) > 22 {
			tool = cookFit("Next: "+name, 22)
		}
		why := fmt.Sprintf("Add %s at %s (in %s). %s", next, cookClock(due), cookIn(left), also)
		v.Advice = Advice{Tool: tool, Why: cookFit(strings.TrimSpace(why), 95), Urgent: left <= 3}
	}
	return v
}

// cookNext gives the next ingredient that is not in the box: timed ones by time, then any-time ones.
func cookNext(c *CookRecipe, b cookBox) (string, float64) {
	best, at := "", math.Inf(1)
	for _, st := range c.Steps {
		if st.Spice || st.At < 0 {
			continue
		}
		if _, in := b.has(st.Item); !in && st.At < at {
			best, at = st.Item, st.At
		}
	}
	if best != "" {
		return best, at
	}
	for _, st := range c.Steps {
		if !st.Spice && st.At < 0 {
			if _, in := b.has(st.Item); !in {
				return st.Item, cookAny
			}
		}
	}
	return "", 0
}

// cookAlso names what comes with or after the next ingredient.
func cookAlso(c *CookRecipe, b cookBox, next string, at float64) string {
	var with []string
	after, afterAt := "", math.Inf(1)
	for _, st := range c.Steps {
		if st.Spice || st.Item == next || st.At < 0 {
			continue
		}
		if _, in := b.has(st.Item); in {
			continue
		}
		if st.At == at {
			with = append(with, st.Item)
		} else if st.At > at && st.At < afterAt {
			after, afterAt = st.Item, st.At
		}
	}
	if len(with) > 0 {
		return strings.Join(with, " and ") + " too, right after."
	}
	if after != "" {
		div := float64(max(b.heat, 1))
		return fmt.Sprintf("Then %s at %s.", after, cookClock(afterAt/div))
	}
	return fmt.Sprintf("Then punch at %s.", cookClock(c.Punch/float64(max(b.heat, 1))))
}

func cookSpices(c *CookRecipe) string {
	var out []string
	for _, st := range c.Steps {
		if st.Spice {
			n := strconv.Itoa(st.Count)
			if st.Note != "" {
				n = st.Note
			}
			if st.Count == 1 && st.Note == "" {
				out = append(out, st.Item)
			} else {
				out = append(out, n+" "+st.Item)
			}
		}
	}
	return strings.Join(out, ", ")
}
