package core

import (
	"strings"
	"testing"
	"time"
)

func TestSurgeryAdvice(t *testing.T) {
	head := func(pulse, status, temp, site, cuts string) string {
		return "Pulse: " + pulse + " Status: " + status + " Temp: " + temp + " Operation site: " + site + " Incisions: " + cuts + " "
	}
	ok := head("Strong", "Unconscious", "98.6", "Clean", "0")
	now := time.Unix(1000, 0)
	for _, c := range []struct {
		name, want string
		screens    []string
	}{
		{"start", "Ultrasound", []string{head("Strong", "Awake", "98.6", "Clean", "0") + "The patient has not been diagnosed."}},
		{"heart", "Defibrillator", []string{head("Weak", "Heart stopped!", "98.6", "Clean", "2") + "Patient is losing blood quickly!"}},
		{"blind", "Sponge", []string{ok + "You can't see what you are doing!"}},
		{"pulse", "Transfusion", []string{head("Extremely weak", "Unconscious", "98.6", "Clean", "0")}},
		{"fever without lab", "Lab Kit", []string{head("Strong", "Awake", "103.2", "Clean", "0") + "Patient's fever is climbing."}},
		{"fever with lab", "Antibiotics", []string{ok + "You performed lab work on the patient, and have antibiotics at the ready. Patient's fever is climbing rapidly!"}},
		{"bleeding, no cuts", "Stitches", []string{ok + "Patient is losing blood slowly."}},
		{"bleeding, cuts", "Clamp", []string{head("Strong", "Unconscious", "98.6", "Clean", "1") + "Heart Attack Patient is losing blood."}},
		{"never cut awake", "Anesthetic", []string{head("Strong", "Awake", "98.6", "Clean", "0") + "Lung Tumor"}},
		{"unreadable status", "Wait", []string{head("Strong", "???", "98.6", "Clean", "0") + "Lung Tumor"}},
		{"cut", "Scalpel", []string{ok + "Lung Tumor"}},
		{"waking", "Anesthetic", []string{head("Strong", "Coming to", "98.6", "Clean", "1") + "Lung Tumor"}},
		{"fix", "Fix it!", []string{ok + "Lung Tumor", head("Strong", "Unconscious", "98.6", "Clean", "1")}},
		{"close", "Stitches", []string{ok + "Heart Attack", head("Strong", "Unconscious", "98.6", "Clean", "2"), head("Strong", "Unconscious", "98.6", "Clean", "1")}},
		{"done", "All done", []string{ok + "Lung Tumor", head("Strong", "Unconscious", "98.6", "Clean", "1"), ok}},
		{"dirty", "Antiseptic", []string{head("Strong", "Unconscious", "98.6", "Unsanitary", "0") + "Appendicitis"}},
		{"splint", "Splint", []string{ok + "Broken Arm Bones: 1 broken"}},
		{"leg needs a cut", "Scalpel", []string{ok + "Broken Leg Bones: 1 broken, 1 shattered"}},
		{"pins", "Pins", []string{ok + "Broken Leg Bones: 1 broken, l shattered", head("Strong", "Unconscious", "98.6", "Clean", "1") + "1 broken, l shattered"}},
		{"misread letters", "Defibrillator", []string{"Pu1se: Weak Status: Heart st0pped! Temp: 986 Operati0n site: C1ean Incisions: O"}},
	} {
		tr := SurgeryTracker{}
		var v SurgeryView
		for _, s := range c.screens {
			v = tr.Read(s, nil, now)
		}
		if !v.Found || v.Advice.Tool != c.want {
			t.Errorf("%s: %+v, want %s", c.name, v.Advice, c.want)
		}
	}
	tr := SurgeryTracker{}
	if tr.Read("Chat: my pulse shop sells temp items", nil, now).Found {
		t.Error("ordinary text is not a surgery")
	}
}

// Names as the game places them, on a picture of 1456 by 819.
func trayWords(names ...string) []Word {
	words := []Word{{"Scalpel", 0, 300, 365, 60, 18}, {"wound.", 0, 366, 365, 60, 18}} // part of a sentence
	for _, n := range names {
		for i, o := range trayOrder {
			if n == o {
				x, y := 244+141.6*float64(i%8), 485+120*float64(i/8)
				if a, b, two := strings.Cut(n, " "); two {
					words = append(words, Word{a, 1 + i/8, x - 41, y, 40, 18}, Word{b, 1 + i/8, x + 7, y, 34, 18})
				} else {
					words = append(words, Word{n, 1 + i/8, x - 60, y, 120, 18})
				}
			}
		}
	}
	return words
}

func TestTray(t *testing.T) {
	tray := Tray(trayWords("Sponge", "Anesthetic", "Stitches", "Scalpel", "Ultrasound", "Antiseptic", "Lab Kit"))
	if len(tray) != 7 {
		t.Fatalf("read %v", tray)
	}
	for tool, at := range map[string][2]float64{"Sponge": {386, 431}, "Ultrasound": {952, 431}, "Lab Kit": {244, 551}} {
		s := tray[tool]
		if x, y := s.X+s.W/2-at[0], s.Y+s.H/2-at[1]; x*x > 16 || y*y > 16 || s.W < 80 || s.W > 92 {
			t.Errorf("%s at %+v", tool, s)
		}
	}
	if Tray([]Word{{"Sponge", 0, 10, 10, 60, 18}}) != nil {
		t.Error("a lone word is not a button")
	}
}

func TestTrayAdvice(t *testing.T) {
	base := []string{"Sponge", "Anesthetic", "Stitches", "Scalpel", "Antiseptic", "Transfusion"}
	text := func(cuts, more string) string {
		return "Pulse: Strong Status: Unconscious Temp: 98.6 Operation site: Clean Incisions: " + cuts + " " + more
	}
	now := time.Unix(1000, 0)
	var tr SurgeryTracker
	step := func(raw, want string, extra ...string) {
		t.Helper()
		if v := tr.Read(raw, Tray(trayWords(append(extra, base...)...)), now); v.Advice.Tool != want {
			t.Errorf("got %+v, want %s", v.Advice, want)
		}
	}
	step(text("0", "Patient's fever is climbing."), "Lab Kit", "Lab Kit", "Ultrasound")
	step(text("0", "Patient's fever is climbing."), "Antibiotics", "Antibiotics", "Ultrasound")
	step(text("0", ""), "Ultrasound", "Antibiotics", "Ultrasound")
	step(text("0", ""), "Scalpel", "Antibiotics")          // scanned, an unknown illness
	step(text("1", ""), "Scalpel", "Antibiotics", "Clamp") // no glove yet
	step(text("2", ""), "Fix it!", "Fix it!", "Clamp")
	step(text("2", ""), "Stitches", "Clamp") // the glove is gone: fixed, never cut again
	step(text("0", ""), "All done")
}
