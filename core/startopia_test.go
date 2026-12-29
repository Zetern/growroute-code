package core

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

var starT0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// starPanel lays out the tool buttons as the game draws them: two rows of names under icons.
func starPanel() []Word {
	row1 := []string{"Gigablaster", "Space Meds", "Q-Scanner", "Teleporter", "HyperShields", "Growton Torp.", "Galactibolt", "AI Brain"}
	row2 := []string{"Tac. Drone", "Stellar Docs", "Star Supplies", "Cy. Diplomat"}
	var words []Word
	line := 20
	for r, row := range [][]string{row1, row2} {
		for c, name := range row {
			x := 217 + 125*float64(c)
			for _, part := range strings.Fields(name) {
				w := 9 * float64(len(part))
				words = append(words, Word{Text: part, Line: line, X: x, Y: 463 + 100*float64(r), W: w, H: 16})
				x += w + 6
			}
			line++
		}
	}
	return words
}

func starScreen(title, result string, stats ...int) string {
	if len(stats) == 0 {
		stats = []int{100, 100, 100}
	}
	s := title + " Ship Health: " + strconv.Itoa(stats[0]) + "% Crew Health: " + strconv.Itoa(stats[1]) + "% Reputation: " + strconv.Itoa(stats[2]) + "% Tac-drone targets: Odd Mountains "
	return s + result + " WARNING: Emergency Warp warming up!"
}

// starSettle looks until the reader stops asking for another look.
func starSettle(t *testing.T, r *StarReader, text string, words []Word, now *time.Time) (SurgeryView, Spot, bool) {
	t.Helper()
	var view SurgeryView
	var mark Spot
	var ok, again bool
	for range 8 {
		*now = now.Add(150 * time.Millisecond)
		view, mark, ok, again = r.Look(Screen{Text: text, Words: words, Now: *now})
		if !again {
			break
		}
	}
	return view, mark, ok
}

func TestStarWarpDataSteps(t *testing.T) {
	r, now, panel := NewStarReader(), starT0, starPanel()
	steps := []struct{ result, want string }{
		{"Your crew report strange readings from a nearby planet.", "Tactical Drone"},
		{"[Skill Success] You scan the area with the Tactical Drone! The Tactical Drone reports oddly-organic mountains in the southern hemisphere!", "Teleporter Charge"},
		{"[Skill Success] You punch in the coordinates for the Teleporter Charge! Your away team beams down to the surface near the mountains.", "Quadriscanner"},
		{"[Skill Success] You scan the area with the Quadriscanner! Strange bones lie under the rock, the remains of a giant creature.", "Teleporter Charge"},
		{"[Skill Success] You punch in the coordinates for the Teleporter Charge! Cheering, your crew beam back with samples of the bones.", "Stellar Documents"},
		{"[Skill Success] You fill out the Stellar Documents! Your science team makes a full report and sends it to Imperial Command.", "Mission done"},
	}
	for i, s := range steps {
		view, mark, ok := starSettle(t, r, starScreen("Skeleton Data", s.result), panel, &now)
		if !view.Found || view.Advice.Tool != s.want {
			t.Fatalf("step %d: got %+v, want %s", i, view.Advice, s.want)
		}
		if len(view.Advice.Tool) > 22 || len(view.Advice.Why) > 95 || len(view.Facts) > 55 || view.Label != "STARTOPIA" {
			t.Errorf("step %d: too long or wrong label: %+v %q %q", i, view.Advice, view.Facts, view.Label)
		}
		if s.want != "Mission done" && (!ok || mark.W < 40) {
			t.Errorf("step %d: no button for %s", i, s.want)
		}
	}
}

func TestStarButtonPlace(t *testing.T) {
	b := starButtons(starPanel())
	if len(b) != 12 {
		t.Fatalf("found %d buttons: %v", len(b), b)
	}
	tp := b[starTeleporter] // the name is centred at x 637, y 463; the icon is above it
	if tp.X > 637 || tp.X+tp.W < 637 || tp.Y+tp.H > 463 || tp.Y+tp.H < 440 {
		t.Errorf("teleporter at %+v", tp)
	}
}

func TestStarSkillFail(t *testing.T) {
	r, now, panel := NewStarReader(), starT0, starPanel()
	starSettle(t, r, starScreen("Rebel Hunt", "A rebel base hides on the moon."), panel, &now)
	starSettle(t, r, starScreen("Rebel Hunt", "[Skill Success] You scan the area with the Tactical Drone! Rebels hide in a derelict."), panel, &now)
	starSettle(t, r, starScreen("Rebel Hunt", "[Skill Success] You punch in the coordinates for the Teleporter Charge! The crew arrive at the derelict."), panel, &now)
	view, _, _ := starSettle(t, r, starScreen("Rebel Hunt", "[Skill Fail] You fumble with the Quadriscanner! It sparks and goes dark."), panel, &now)
	if view.Advice.Tool != "Quadriscanner" || !strings.Contains(view.Advice.Why, "Skill fail") {
		t.Fatalf("got %+v", view.Advice)
	}
	view, _, _ = starSettle(t, r, starScreen("Rebel Hunt", "[Skill Success] You scan the area with the Quadriscanner! AMBUSH! A band of rebels attack our people!"), panel, &now)
	if view.Advice.Tool != "Gigablaster" {
		t.Fatalf("after the fail: %+v", view.Advice)
	}
}

func TestStarTypos(t *testing.T) {
	r, now := NewStarReader(), starT0
	text := "Rebel Hunl Shlp Health: 10O% Crew Hea1th: 100% Reputatlon: 100% Toc-drone targets; Infested Derelict " +
		"(Skill success) You scan the area with the Guadriscannerl Movement! The Quadriscanner picks up signs of activity."
	words := []Word{{Text: "G1gablaster", Line: 1, X: 46, Y: 501, W: 90, H: 16}, {Text: "space", Line: 2, X: 174, Y: 501, W: 40, H: 16},
		{Text: "MedS", Line: 2, X: 218, Y: 501, W: 36, H: 16}}
	view, mark, ok := starSettle(t, r, text, words, &now)
	if !view.Found || view.Advice.Tool != "Gigablaster" || !ok || mark.X > 91 || mark.X+mark.W < 91 {
		t.Fatalf("got %+v %+v %v", view, mark, ok)
	}
	if !strings.HasPrefix(view.Facts, "Rebel Hunt") {
		t.Errorf("facts %q", view.Facts)
	}
}

func TestStarGuessedStep(t *testing.T) {
	r, now := NewStarReader(), starT0
	view, _, _ := starSettle(t, r, starScreen("Energy Data", "[Skill Success] You punch in the coordinates for the Teleporter Charge! The team lands."), nil, &now)
	if view.Advice.Tool != "Quadriscanner" || !strings.Contains(view.Advice.Why, "Stellar Documents") {
		t.Fatalf("got %+v", view.Advice)
	}
}

func TestStarEveryMission(t *testing.T) {
	for _, m := range starMissions {
		r, now := NewStarReader(), starT0
		view, _, _ := starSettle(t, r, "chat: hi all "+starScreen(m.name, "A new mission begins."), starPanel(), &now)
		if want := starTools[m.steps[0]].name; view.Advice.Tool != want || r.mission == nil || r.mission.name != m.name {
			t.Errorf("%s: got %+v", m.name, view.Advice)
		}
	}
}

func TestStarDanger(t *testing.T) {
	cases := []struct {
		stats       []int
		tool, label string
	}{{[]int{20, 100, 100}, "Galactibolt", "LOW HULL"}, {[]int{100, 9, 100}, "Space Meds", "LOW CREW"}, {[]int{100, 100, 30}, "Star Supplies", "LOW REP"}}
	for _, c := range cases {
		r, now := NewStarReader(), starT0
		view, _, _ := starSettle(t, r, starScreen("Dark Ship", "Something moves in the dark.", c.stats...), starPanel(), &now)
		if view.Advice.Tool != c.tool || view.Label != c.label || !view.Advice.Urgent {
			t.Errorf("%v: got %+v %s", c.stats, view.Advice, view.Label)
		}
	}
}

func TestStarEvent(t *testing.T) {
	r, now := NewStarReader(), starT0
	view, _, _ := starSettle(t, r, starScreen("Dark Ship", "Rabid space dogs are loose on deck 3!"), starPanel(), &now)
	if view.Advice.Tool != "Gigablaster" || view.Label != "SHIP EVENT" {
		t.Fatalf("got %+v %s", view.Advice, view.Label)
	}
}

func TestStarRestock(t *testing.T) {
	r, now := NewStarReader(), starT0
	text := "Not Enough Star Tools! You have 16 Glgablaster. 15 Space Meds. 15 Quadriseanner, 4 Teleporter Charge. 21 HyperShlelds. 14 Growton Torpedo. " +
		"7 Galactibolt, 15 AI Brain. 19 Tactical Drone, 23 Stellar Documents. 13 Star Supplies. 17 Cyborg Diplomat. Warning: We recommend at least 10 of each item."
	view, _, ok := starSettle(t, r, text, nil, &now)
	if !view.Found || ok || view.Advice.Why != "Under 10 (wiki advises 10 of each): Teleporter Charge 4, Galactibolt 7" {
		t.Fatalf("got %+v", view.Advice)
	}
}

// One odd reading must not change the view, a short miss keeps it, a long one ends it.
func TestStarSteady(t *testing.T) {
	r, now, panel := NewStarReader(), starT0, starPanel()
	good := starScreen("Ghost Ship", "A silent ship drifts ahead.")
	odd := starScreen("Ghost Ship", "A silent ship drifts ahead.", 12, 100, 100)
	starSettle(t, r, good, panel, &now)
	for i := range 150 {
		now = now.Add(200 * time.Millisecond)
		text := good
		switch {
		case i%7 == 3:
			text = odd
		case i%5 == 1:
			text = "" // the game was hidden for a moment
		case i%11 == 0:
			text = "Ghost Shlp Sh1p Health 1OO% Crew Hea|th: 100% Reputation: 100% A silent ship drifts ahead."
		}
		view, _, _, _ := r.Look(Screen{Text: text, Words: panel, Now: now})
		if !view.Found || view.Advice.Tool != "Tactical Drone" || view.Advice.Urgent {
			t.Fatalf("look %d (%q): %+v", i, text, view)
		}
	}
	for i := range 12 {
		now = now.Add(250 * time.Millisecond)
		view, _, _, _ := r.Look(Screen{Now: now})
		if i >= 10 && view.Found {
			t.Fatalf("still shown after %d misses", i+1)
		}
	}
}

func TestStarNoFalseAlarm(t *testing.T) {
	texts := []string{
		"", "Welcome to Growtopia! Ship your items to friends. Your reputation is great.",
		"Pulse: Steady Status: Unconscious Temp: 98.6 Operation site: Not sanitized Incisions: 0",
		"Life: 10/10 Life: 8/10 Frost Bite Regen Overheat",
		"Begin a Star Voyage Set your sights on the stars and prepare for a voyage! This ship's Reactor has 300/300 Star Fuel.",
		"[Skill Success] You scan the area with the Tactical Drone!",
		"Crew health guide: buy Space Meds for 500 gems. Teleporter Charge 4 wl",
	}
	for _, text := range texts {
		r, now := NewStarReader(), starT0
		for range 5 {
			now = now.Add(200 * time.Millisecond)
			if view, _, ok, _ := r.Look(Screen{Text: text, Words: starPanel(), Now: now}); view.Found || ok {
				t.Errorf("fired on %q: %+v", text, view)
			}
		}
	}
}

func TestStarMissionEnd(t *testing.T) {
	r, now := NewStarReader(), starT0
	end := "Xenoid Hunt [Skill Success] You punch in the coordinates for the Teleporter Charge! Cheering and laughing, your crew beam back to the ship. The voyage continues!"
	words := []Word{{Text: "The", Line: 9, X: 97, Y: 485, W: 60, H: 30}, {Text: "voyage", Line: 9, X: 165, Y: 485, W: 120, H: 30},
		{Text: "continues!", Line: 9, X: 295, Y: 485, W: 230, H: 30}}
	view, mark, ok := starSettle(t, r, end, words, &now)
	if !view.Found || view.Advice.Tool != "The voyage continues!" || view.Facts != "Xenoid Hunt" || !ok || mark.X > 97 || mark.X+mark.W < 525 {
		t.Fatalf("got %+v %+v", view, mark)
	}
	// The same words in the middle of a mission are no end.
	for _, text := range []string{
		"Xenoid Hunt [Skill Success] You scan the area with the Tactical Drone! Beasts nest in the caves.",
		"Xenoid Hunt [Skill Fail] You punch in the coordinates for the Teleporter Charge! Nothing happens.",
	} {
		r, now := NewStarReader(), starT0
		if view, _, _ := starSettle(t, r, text, nil, &now); view.Found {
			t.Errorf("fired on %q: %+v", text, view)
		}
	}
}

func TestStarUnknownMission(t *testing.T) {
	r, now := NewStarReader(), starT0
	view, _, _ := starSettle(t, r, starScreen("Zorblax Quest", "Something strange is out there."), starPanel(), &now)
	if !view.Found || view.Advice.Tool != "Tactical Drone" || !strings.Contains(view.Advice.Why, "can't read the mission") {
		t.Fatalf("got %+v", view.Advice)
	}
}
