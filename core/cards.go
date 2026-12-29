package core

import (
	"math"
	"slices"
	"strings"
)

// Finds the superpower cards on the screen. The game writes the name of each card under it, also when the
// card is faded: in a fight that means it cannot be played now, before a fight that it is not chosen.

// Picture gives the brightness of a pixel, 0 to 255.
type Picture struct {
	W, H int
	Luma func(x, y int) int
}

// Card is one card on the screen.
type Card struct {
	Name   string
	Spot   Spot
	Bright bool
}

func letters(s string) string { return reLetters.ReplaceAllString(strings.ToLower(s), "") }

type cardLabel struct {
	name    string
	x, y    float64 // centre
	perChar float64
}

// cardLabels finds names in runs of words that hold nothing but names.
func cardLabels(words []Word) []cardLabel {
	var out []cardLabel
	for i := 0; i < len(words); {
		j := i + 1
		for j < len(words) && words[j].Line == words[i].Line && words[j].X-(words[j-1].X+words[j-1].W) < 1.1*max(words[j].H, words[j-1].H) {
			j++
		}
		// The letters of the run, each with its place.
		var text []byte
		var at, wide []float64
		y, tall := 0.0, 0.0
		for _, w := range words[i:j] {
			l := letters(w.Text)
			for n := range len(l) {
				text = append(text, l[n])
				at = append(at, w.X+w.W*(float64(n)+0.5)/float64(len(l)))
				wide = append(wide, w.W/float64(len(l)))
			}
			if w.H > tall {
				y, tall = w.Y+w.H/2, w.H
			}
		}
		i = j
		if len(text) < 4 || len(text) > 110 {
			continue
		}
		var found []cardLabel
		covered := 0
		for from := 0; from < len(text); {
			name, n := cardAt(string(text[from:]))
			if n == 0 {
				from++
				continue
			}
			to := from + n - 1
			found = append(found, cardLabel{name, (at[from] - wide[from]/2 + at[to] + wide[to]/2) / 2, y, (at[to] - at[from] + wide[to]) / float64(len(cardKeys[name]))})
			covered += n
			from += n
		}
		if len(text)-covered <= 3+len(text)/5 {
			out = append(out, found...)
		}
	}
	return out
}

// cardAt returns the card whose name starts the text and how many letters it takes. A wrong letter is fine.
func cardAt(text string) (string, int) {
	for _, c := range cardList {
		if key := cardKeys[c.name]; strings.HasPrefix(text, key) {
			return c.name, len(key)
		}
	}
	for _, c := range cardList {
		key := cardKeys[c.name]
		if len(key) < 5 {
			continue
		}
		wrong := 0
		if len(text) >= len(key) {
			for i := range len(key) {
				if text[i] != key[i] {
					wrong++
				}
			}
			if wrong <= 1+len(key)/8 {
				return c.name, len(key)
			}
		}
		for _, n := range []int{len(key) - 1, len(key) + 1, len(key) - 2} {
			if len(text) >= n && len(key) >= 6 && (oneTypo([]rune(key), []rune(text[:n])) || len(key) >= 10 && edits(key, text[:n]) <= 3) {
				return c.name, n
			}
		}
	}
	return "", 0
}

// Cards returns the cards that can be seen, from left to right, row by row.
func Cards(words []Word, pic Picture) []Card {
	labels := cardLabels(words)
	if len(labels) < 2 {
		return nil
	}
	var per, pitches []float64
	for _, l := range labels {
		per = append(per, l.perChar)
	}
	slices.Sort(per)
	guess := 12.5 * per[len(per)/2] // about the distance between two cards
	for i, a := range labels {
		for _, b := range labels[i+1:] {
			d := math.Abs(a.x - b.x)
			if k := math.Round(d / guess); math.Abs(a.y-b.y) < 0.15*guess && k >= 1 && k <= 2 {
				pitches = append(pitches, d/k)
			}
		}
	}
	if len(pitches) == 0 {
		return nil
	}
	slices.Sort(pitches)
	p := pitches[len(pitches)/2]
	var out []Card
	for _, l := range labels {
		if !slices.ContainsFunc(labels, func(o cardLabel) bool {
			rows, steps := (l.y-o.y)/(0.835*p), (l.x-o.x)/p
			return o.name != l.name && math.Abs(rows-math.Round(rows)) < 0.13 && math.Abs(steps-math.Round(steps)) < 0.17 && math.Abs(rows) < 3.2 && math.Abs(steps) < 7.2
		}) {
			continue // ordinary text
		}
		if slices.ContainsFunc(out, func(c Card) bool { return c.Name == l.name }) {
			continue
		}
		c := Card{Name: l.name, Spot: Spot{l.x - 0.33*p, l.y - 0.415*p - 0.33*p, 0.66 * p, 0.66 * p}}
		c.Bright = pic.spread(c.Spot) >= brightFrom(l.name)
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(a, b Card) int {
		if math.Abs(a.Spot.Y-b.Spot.Y) > 0.3*p {
			return int(math.Copysign(1, a.Spot.Y-b.Spot.Y))
		}
		return int(math.Copysign(1, a.Spot.X-b.Spot.X))
	})
	return out
}

// brightFrom is the limit between faded and bright, measured on real fights: faded cards have up to 108, the
// dark red Fire cards up to 85; bright ones have 132 or more.
func brightFrom(name string) int {
	if cardEl(cardIndex(name)) == fire {
		return 105
	}
	return 125
}

// spread is the distance between the dark and the light parts of a place.
func (p Picture) spread(s Spot) int {
	if p.Luma == nil {
		return 255
	}
	var hist [256]int
	total := 0
	for y := s.Y + 0.08*s.H; y < s.Y+0.72*s.H; y += max(s.H/40, 1) { // the number is at the bottom
		for x := s.X + 0.08*s.W; x < s.X+0.92*s.W; x += max(s.W/40, 1) {
			if x >= 0 && y >= 0 && int(x) < p.W && int(y) < p.H {
				hist[min(max(p.Luma(int(x), int(y)), 0), 255)]++
				total++
			}
		}
	}
	if total == 0 {
		return 0
	}
	at := func(part int) int {
		n := 0
		for v, c := range hist {
			if n += c; n*100 >= total*part {
				return v
			}
		}
		return 255
	}
	return at(96) - at(4)
}

// edits counts the changed, missing and extra letters between two words.
func edits(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diagonal := row[0]
		row[0] = i + 1
		for j := range len(b) {
			cost := diagonal
			if a[i] != b[j] {
				cost++
			}
			diagonal = row[j+1]
			row[j+1] = min(cost, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}

// fillGrid adds the cards of the choosing screen whose names could not be read. The game always shows them in
// the order of cardList, so a gap that fits the missing names exactly is known. It also counts the chosen cards
// that stay unknown.
func fillGrid(cards []Card, pic Picture) (out []Card, unknown int) {
	if len(cards) < 4 {
		return cards, 0
	}
	p := cards[0].Spot.W / 0.66
	left, top := cards[0].Spot.X, cards[0].Spot.Y
	for _, c := range cards {
		left, top = min(left, c.Spot.X), min(top, c.Spot.Y)
	}
	col := func(c Card) int { return int(math.Round((c.Spot.X - left) / p)) }
	cols := 0
	for _, c := range cards {
		cols = max(cols, col(c)+1)
	}
	at := func(c Card) int { return int(math.Round((c.Spot.Y-top)/(0.835*p)))*cols + col(c) }
	last, lastCard := -1, -1
	for _, c := range cards {
		here, card := at(c), int(cardIndex(c.Name))
		gap, names := here-last-1, card-lastCard-1
		for n := range max(gap, 0) {
			cell := last + 1 + n
			spot := Spot{left + float64(cell%cols)*p, top + float64(cell/cols)*0.835*p, c.Spot.W, c.Spot.H}
			spread := pic.spread(spot)
			switch {
			case names == gap && card < 20:
				name := cardList[lastCard+1+n].name
				out = append(out, Card{name, spot, spread >= brightFrom(name)})
			case spread >= 125:
				unknown++
			}
		}
		out = append(out, c)
		last, lastCard = here, card
	}
	return out, unknown
}
