package core

import "testing"

func TestWhereAmI(t *testing.T) {
	say := func(x, y float64, texts ...string) (out []Word) {
		for _, s := range texts {
			w := float64(20 * len(s))
			out = append(out, Word{Text: s, X: x, Y: y, W: w, H: 40})
			x += w + 15
		}
		return out
	}
	menu := append(say(60, 600, "Back"), say(755, 607, "Enter", "World")...)
	at, box, button := WhereAmI(menu, 720)
	if mid := box.Y + box.H/2; at != PlaceMenu || mid < 169 || mid > 218 || button.X != 755 {
		t.Errorf("menu: %v %v %v", at, box, button)
	}
	at, box, _ = WhereAmI(append(menu, say(100, 180, "World", "Name:")...), 720)
	if at != PlaceMenu || box.Y != 180 || box.X < 315 || box.X > 400 {
		t.Errorf("menu with its label: %v %v", at, box)
	}
	for want, words := range map[Place][][]Word{
		PlaceWorld:   {nil, say(10, 10, "Hello", "there"), say(10, 10, "World", "START", "entered.")},
		PlaceUnknown: {say(10, 300, "New", "World", "Name"), say(10, 10, "Growtopia", "Gazette"), say(10, 10, "Exit", "World"), say(10, 100, "Enter", "World")},
	} {
		for _, w := range words {
			if got, _, _ := WhereAmI(w, 720); got != want {
				t.Errorf("%v: got %v, want %v", w, got, want)
			}
		}
	}
}
