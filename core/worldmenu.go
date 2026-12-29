package core

import (
	"math"
	"strings"
)

// Place is where the player is.
type Place int

const (
	PlaceUnknown Place = iota // type nothing
	PlaceMenu                 // choosing a world
	PlaceWorld                // in a world
)

// WhereAmI tells whether the world menu or a world is on the screen. For the menu it also gives the box for the
// name and the button that enters.
func WhereAmI(words []Word, h int) (at Place, box, button Spot) {
	var all strings.Builder
	for _, w := range words {
		all.WriteString(letters(w.Text))
	}
	flat := all.String()
	pair := func(a, b string) (Spot, bool) {
		for i, x := range words {
			for _, y := range words[i+1:] {
				if gap := y.X - x.X - x.W; letters(x.Text) == a && letters(y.Text) == b && gap > -x.H && gap < 2*x.H && math.Abs(y.Y-x.Y) < x.H {
					return Spot{x.X, min(x.Y, y.Y), y.X + y.W - x.X, max(x.H, y.H)}, true
				}
			}
		}
		return Spot{}, false
	}
	button, found := pair("enter", "world")
	found = found && button.Y > 0.6*float64(h)
	if found {
		if label, ok := pair("world", "name"); ok && label.Y < button.Y {
			return PlaceMenu, Spot{label.X + label.W + 1.5*label.H, label.Y, 3 * label.H, label.H}, button
		}
		// Measured on a picture of the whole menu: the box is 0.61 of the height above the button.
		mid := button.Y + button.H/2 - 0.61*float64(h)
		if mid > 0 {
			return PlaceMenu, Spot{button.X + button.W/2 - 20, mid - 5, 40, 10}, button
		}
	}
	for _, s := range []string{"enterworld", "worldname", "gazette", "playonline", "exitworld", "respawn", "topworlds", "enteringworld", "connecting", "crimeinprogress", "fightingcrime", "runaway"} {
		if strings.Contains(flat, s) {
			return PlaceUnknown, Spot{}, Spot{}
		}
	}
	return PlaceWorld, Spot{}, Spot{}
}
