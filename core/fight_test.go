package core

import (
	"math/rand"
	"strings"
	"testing"
	"time"
)

// screen makes the words of a fight window with cards of 125 points apart; faded cards are dark.
func screen(names []string, faded string) ([]Word, Picture) {
	var words []Word
	dark := map[int]bool{}
	for i, name := range names {
		mid := 146 + 125*float64(i)
		if name == faded {
			dark[i] = true
		}
		parts, wide := strings.Fields(name), 7.4*float64(len(name))
		x := mid - wide/2
		for _, p := range parts {
			words = append(words, Word{Text: p, Line: 9, X: x, Y: 618, W: 7.4 * float64(len(p)), H: 14})
			x += 7.4 * float64(len(p)+1)
		}
	}
	return words, Picture{1280, 720, func(x, y int) int {
		col := (x - 146 + 62) / 125
		if x/4%2 == 0 || dark[col] {
			return 80
		}
		return 250
	}}
}

func fightText(top string, me, them, after string) string {
	return "Fighting Crime " + top + " PLAYER - Life: " + me + " Devil Ham - Life: " + them + " " + after + " Do Nothing"
}

func readTwice(r *FightReader, text string, words []Word, pic Picture, now time.Time) (SurgeryView, Spot, bool) {
	r.Read(text, words, pic, now)
	v, at, ok, _ := r.Read(text, words, pic, now.Add(60*time.Millisecond))
	return v, at, ok
}

func TestFightAdvice(t *testing.T) {
	deck := []string{"Frost Breath", "Frozen Mirror", "Super Speed", "Crush", "Regeneration"}
	now := time.Now()
	for _, c := range []struct{ name, text, faded, want, why string }{
		{"shown Fire card", fightText("", "7/8", "9/18", "Thanks to your Super Speed, you can see that Devil Ham is going to play Incinerate this turn..."), "Super Speed", "Frozen Mirror", "Incinerate"},
		{"shown Lightning card", fightText("", "7/8", "9/18", "Thanks to your Super Speed, you can see that Devil Ham is going to play Resuscitate this turn..."), "Super Speed", "Crush", "Resuscitate"},
		{"faded card is not used", fightText("PLAYER uses Frozen Mirror while Devil Ham uses Crush.", "7/8", "1/18", ""), "Frozen Mirror", "Super Speed", ""},
	} {
		words, pic := screen(deck, c.faded)
		v, at, ok := readTwice(&FightReader{}, c.text, words, pic, now)
		if v.Advice.Tool != c.want || !strings.Contains(v.Advice.Why, c.why) || !ok {
			t.Errorf("%s: %+v %v", c.name, v, ok)
			continue
		}
		for i, name := range deck {
			if mid := 146 + 125*float64(i); name == c.want && (at.X > mid-30 || at.X+at.W < mid+30 || at.Y > 550 || at.Y+at.H < 595) {
				t.Errorf("%s: the ring is at %v", c.name, at)
			}
		}
	}
	words, pic := screen(deck, "")
	pic.Luma = func(int, int) int { return 80 }
	if v, _, _ := readTwice(&FightReader{}, fightText("", "5/8", "9/18", "Frozen: You can't move a muscle. (this turn)"), words, pic, now); v.Advice.Tool != "Do Nothing" {
		t.Errorf("no card can be played: %+v", v)
	}
	for _, text := range []string{"Welcome to START. Life is good 3/4", "Devil Ham sells Crush and Frost Breath here", ""} {
		if v, _, _ := readTwice(&FightReader{}, text, words, pic, now); v.Found {
			t.Errorf("no fight in %q: %+v", text, v)
		}
	}
}

// Badly read words must not change what is shown, and the box must go when the fight ends.
func TestFightSteady(t *testing.T) {
	deck := []string{"Frost Breath", "Frozen Mirror", "Super Speed", "Crush", "Regeneration"}
	words, pic := screen(deck, "")
	text := fightText("PLAYER and Devil Ham stand face to face on an empty street.", "8/8", "18/18", "")
	rng := rand.New(rand.NewSource(1))
	r, now := &FightReader{}, time.Now()
	first, at, ok := readTwice(r, text, words, pic, now)
	if !first.Found || !ok {
		t.Fatalf("%+v", first)
	}
	for n := range 300 {
		now = now.Add(350 * time.Millisecond)
		seen, raw := append([]Word{}, words...), text
		if n%3 == 0 { // one name is lost
			i := rng.Intn(len(seen))
			seen = append(seen[:i], seen[i+1:]...)
		}
		if n%7 == 0 { // the whole text is lost
			raw, seen = "Fighting", nil
		}
		v, spot, found, _ := r.Read(raw, seen, pic, now)
		if v != first || !found || spot.X-at.X > 12 || at.X-spot.X > 12 {
			t.Fatalf("look %d changed: %+v %v %v", n, v, spot, found)
		}
	}
	if v, _, _, _ := r.Read(fightText("You have defeated Devil Ham!", "3/8", "0/18", ""), words, pic, now); v.Found {
		t.Error("the box stays after the fight")
	}
	r = &FightReader{}
	readTwice(r, text, words, pic, now)
	if v, _, _, _ := r.Read("", nil, pic, now.Add(4*time.Second)); v.Found {
		t.Error("the box stays when the window is closed")
	}
}

// Names that cannot be read are known from their place.
func TestFillGrid(t *testing.T) {
	var all []Card
	for i, c := range cardList[:20] {
		all = append(all, Card{Name: c.name, Spot: Spot{float64(100 + i%8*125), float64(200 + i/8*104), 82, 82}})
	}
	pic := Picture{1280, 720, func(x, y int) int { // Liquify and Super Speed are chosen
		if x/4%2 == 0 && (x >= 475 && x < 560 && y < 290 || x >= 475 && x < 560 && y > 300 && y < 390) {
			return 250
		}
		return 80
	}}
	seen := append([]Card{}, all[:3]...)
	seen = append(append(seen, all[5:10]...), all[13:]...)
	out, unknown := fillGrid(seen, pic)
	var names, on []string
	for _, c := range out {
		names = append(names, c.Name)
		if c.Bright {
			on = append(on, c.Name)
		}
	}
	if len(out) != 20 || unknown != 0 || strings.Join(on, ",") != "Liquify,Super Speed" {
		t.Errorf("%d %v, chosen %v, unknown %d", len(out), names, on, unknown)
	}
	// Without Overheat among the player's cards the gap is not clear, so nothing is guessed.
	short := append(append([]Card{}, all[:3]...), all[5:8]...)
	for i := 3; i < 6; i++ {
		short[i].Spot.X -= 125
	}
	if out, unknown = fillGrid(short, pic); len(out) != 6 || unknown != 1 {
		t.Errorf("guessed: %v %d", out, unknown)
	}
}

func TestFightPicking(t *testing.T) {
	deck := []string{"Crush", "Megawatt Pulse", "Frost Breath", "Frozen Mirror", "Shocking Fist", "Resuscitate", "Puddle"}
	text := "Crime in Progress Devil Ham is robbing players. Threat Level: Supervillain Select 5 Superpowers you will use to defeat this villain!"
	words, pic := screen(deck, "")
	on := map[string]bool{}
	pic.Luma = func(x, y int) int {
		if i := (x - 146 + 62) / 125; i < len(deck) && on[deck[i]] && x/4%2 == 0 {
			return 250
		}
		return 80
	}
	r, now := &FightReader{}, time.Now()
	for _, want := range []string{"Frost Breath", "Frozen Mirror", "Megawatt Pulse", "Shocking Fist", "Resuscitate", "Battle!"} {
		now = now.Add(time.Second)
		v, _, ok := readTwice(r, text, words, pic, now)
		if v.Advice.Tool != want || !ok && want != "Battle!" {
			t.Fatalf("want %s, got %+v %v", want, v, ok)
		}
		on[want] = true
	}
}
