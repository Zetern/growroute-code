package core

import (
	"math"
	"slices"
	"strings"
)

// The game writes the name of every tool that can be used now under its button. Those names tell where
// the buttons are and what is possible.

// Word is one word on the screen and its place.
type Word struct {
	Text       string
	Line       int
	X, Y, W, H float64
}

// Spot is the place of a button on the picture.
type Spot struct{ X, Y, W, H float64 }

// The order of the buttons. Tools that cannot be used leave an empty button.
var trayOrder = []string{"Defibrillator", "Sponge", "Anesthetic", "Stitches", "Scalpel", "Ultrasound", "Antiseptic", "Fix it!",
	"Lab Kit", "Antibiotics", "Transfusion", "Splint", "Pins", "Clamp", "Love Mallet"}

func trayTool(text string) string {
	flat := reLetters.ReplaceAllString(strings.ToLower(text), "")
	for _, name := range trayOrder {
		want := reLetters.ReplaceAllString(strings.ToLower(name), "")
		if d := len(flat) - len(want); d >= -1 && d <= 1 && (flat == want || len(want) >= 6 && near(flat, want)) {
			return name
		}
	}
	return ""
}

// Tray returns the buttons whose names can be read.
func Tray(words []Word) map[string]Spot {
	type label struct {
		tool   string
		x, y   float64
		column int
	}
	var labels []label
	add := func(tool string, part []Word) {
		first, last := part[0], part[len(part)-1]
		labels = append(labels, label{tool, (first.X + last.X + last.W) / 2, first.Y + first.H/2, slices.Index(trayOrder, tool)})
	}
	for i := 0; i < len(words); {
		j := i + 1
		for j < len(words) && words[j].Line == words[i].Line && words[j].X-(words[j-1].X+words[j-1].W) < 0.6*max(words[j].H, words[j-1].H) {
			j++
		}
		part := words[i:j]
		text := ""
		for _, w := range part {
			text += w.Text
		}
		if tool := trayTool(text); tool != "" {
			add(tool, part)
		} else if !slices.ContainsFunc(part, func(w Word) bool { return trayTool(w.Text) == "" }) {
			for _, w := range part { // names that stand close together
				add(trayTool(w.Text), []Word{w})
			}
		}
		i = j
	}
	// The distance between two names in a row gives the size of everything.
	var pitches []float64
	for i, a := range labels {
		for _, b := range labels[i+1:] {
			if n := b.column - a.column; n != 0 && math.Abs(a.y-b.y) < 0.15*math.Abs(a.x-b.x) {
				if p := (b.x - a.x) / float64(n); p > 40 {
					pitches = append(pitches, p)
				}
			}
		}
	}
	if len(pitches) == 0 {
		return nil
	}
	slices.Sort(pitches)
	p := pitches[len(pitches)/2]
	tray := map[string]Spot{}
	for _, l := range labels {
		// A name that does not fit the row is ordinary text.
		if !slices.ContainsFunc(labels, func(o label) bool {
			rows := math.Round((l.y - o.y) / (0.845 * p))
			steps := math.Round((l.x - o.x) / p)
			return o.tool != l.tool && math.Abs(l.y-o.y-rows*0.845*p) < 0.12*p && math.Abs(l.x-o.x-steps*p) < 0.12*p && math.Abs(rows) <= 1
		}) {
			continue
		}
		tray[l.tool] = Spot{l.x - 0.305*p, l.y - 0.435*p - 0.255*p, 0.61 * p, 0.51 * p}
	}
	return tray
}
