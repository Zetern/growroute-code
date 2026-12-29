package core

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Surgery help: turns the text of the game's surgery window into one next step.
// The rules follow the surgery guide of the Growtopia Wiki.

// Advice is the next step.
type Advice struct {
	Tool   string `json:"tool"`
	Why    string `json:"why"`
	Urgent bool   `json:"urgent"`
}

// SurgeryView is what the overlay and the app show.
type SurgeryView struct {
	Found  bool   `json:"found"` // a surgery is on screen
	Label  string `json:"-"`     // small heading of the box; "" for a surgery
	Advice Advice `json:"advice"`
	Facts  string `json:"facts"`
	Text   string `json:"text"` // what was read, to find reading mistakes
	Ask    bool   `json:"-"`    // the box asks whether to help, with buttons
}

// SurgeryTool is the part that reads the screen and draws the overlay. It exists on Windows only.
type SurgeryTool interface {
	Set(on bool, corner string) error
	State() (on bool, game bool, corner string, view SurgeryView)
	// SetHelp and Help are the same for the other helpers, by name; nil switches one off. The corner is shared.
	SetHelp(id string, h Helper, corner string) error
	Help(id string) (on bool, view SurgeryView)
	// SetAuto lets these helpers notice by themselves; an empty list stops them. answer hears "always" when the
	// player chooses it over the game. AutoState tells each one's state: watching, asking, helping or muted.
	SetAuto(list []AutoHelper, answer func(id, choice string)) error
	AutoState() map[string]string
	// SetStyle turns the beep at each new step on or off, and makes the box larger.
	SetStyle(sound, big bool)
	// Join goes to a world: it types the name into the game. Only for users who chose that.
	Join(name string) error
	// SetQuests passes the text of the game to see, and shows what it returns. nil stops it.
	SetQuests(see func(text string) SurgeryView) error
	// ShowWorld brings the game to the front and shows a world's name over it for a while. "" hides it.
	ShowWorld(name string) error
	// Notice shows a message over the game for a while, as soon as the game is in front and nothing more
	// important is shown. An empty view takes the message back.
	Notice(id string, view SurgeryView)
	// GameOpen tells whether the game's window exists.
	GameOpen() bool
}

type surgeryFacts struct {
	pulse     int // 4 strong, 3 steady, 2 weak, 1 extremely weak, 0 unknown
	status    string
	temp      float64
	site      int // 0 clean or unknown, 1 not sanitized, 2 unclean, 3 unsanitary
	sight     int // 0 good, 1 hard to see, 2 cannot see
	incisions int // -1 unknown
	broken    int
	shattered int
	bleeding  int // 0 to 3
	fever     int // 0 to 3
	tray      trayFacts
}

// trayFacts says which of the telling buttons can be used now. known is false if too few names were read.
type trayFacts struct{ known, fix, scan, lab, antibiotics, scalpel, clamp bool }

func readTray(tray map[string]Spot) trayFacts {
	has := func(tool string) bool { _, ok := tray[tool]; return ok }
	return trayFacts{len(tray) >= 5, has("Fix it!"), has("Ultrasound"), has("Lab Kit"), has("Antibiotics"), has("Scalpel"), has("Clamp")}
}

type diagnosis struct {
	name  string
	words []string
	cuts  int
	noFix bool // never gets a Fix it button
}

var diagnoses = []diagnosis{
	{"Broken arm", []string{"brokenarm"}, 0, true}, {"Broken leg", []string{"brokenleg"}, 0, true},
	{"Flu", []string{"birdflu", "turtleflu", "monkeyflu"}, 0, true}, {"Nose job", []string{"nosejob"}, 1, false},
	{"Lung tumor", []string{"lungtumor"}, 1, false}, {"Heart attack", []string{"heartattack"}, 2, false},
	{"Brain tumor", []string{"braintumor"}, 5, false}, {"Liver infection", []string{"liverinfection"}, 2, false},
	{"Kidney failure", []string{"kidneyfailure"}, 1, false}, {"Appendicitis", []string{"appendicitis"}, 3, false},
	{"Swallowed a World Lock", []string{"swallowedaworldlock"}, 2, false},
	{"Herniated disc", []string{"herniateddisc", "damagedspine"}, 3, false},
	{"Broken everything", []string{"brokeneverything", "runoverbyatruck"}, 2, false},
	{"Serious head injury", []string{"seriousheadinjury", "headinjury"}, 1, false},
	{"Punctured lung", []string{"puncturedlung"}, 2, false}, {"Massive trauma", []string{"massivetrauma"}, 3, false},
	{"Torn punching muscle", []string{"tornpunchingmuscle"}, 1, false}, {"Gem cuts", []string{"gemcuts"}, 2, false},
	{"Broken heart", []string{"brokenheart"}, 2, false}, {"Grumbleteeth", []string{"grumbleteeth"}, 1, false},
	{"Chicken feet", []string{"chickenfeet"}, 2, false}, {"Chaos infection", []string{"chaosinfection"}, 3, false},
	{"Lupus", []string{"lupus"}, 3, false}, {"Brainworms", []string{"brainworms"}, 2, false},
	{"Moldy guts", []string{"moldyguts"}, 2, false}, {"Ecto-Bones", []string{"ectobones"}, 0, false},
}

var (
	reTemp      = regexp.MustCompile(`(?i)temp\w*\W{0,4}(\d{2,4})(?:[.,]\s?(\d))?`)
	reAnyTemp   = regexp.MustCompile(`\b(9\d|1[01]\d)[.,](\d)\b`)
	reIncisions = regexp.MustCompile(`(?i)incisions?\W{0,4}([0-9oil|]{1,2})\b`)
	reBroken    = regexp.MustCompile(`(?i)\b([0-9oil|]{1,2})\s*broken`)
	reShattered = regexp.MustCompile(`(?i)\b([0-9oil|]{1,2})\s*shattered`)
	reBoneNames = regexp.MustCompile(`(?i)broken\s*(arm|leg|everything|heart)`)
	reLetters   = regexp.MustCompile(`[^a-z]+`)
)

func readDigit(m []string) (int, bool) {
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.NewReplacer("o", "0", "i", "1", "l", "1", "|", "1").Replace(strings.ToLower(m[1])))
	return n, err == nil
}

// near reports whether word is in text, forgiving one wrong letter per eight.
func near(text, word string) bool {
	if strings.Contains(text, word) {
		return true
	}
	allowed := len(word) / 8
	if allowed == 0 {
		return false
	}
	row := make([]int, len(word)+1)
	for i := range row {
		row[i] = i
	}
	for i := range len(text) {
		diag := row[0]
		for j := 1; j <= len(word); j++ {
			c := diag
			if text[i] != word[j-1] {
				c = min(diag, row[j], row[j-1]) + 1
			}
			diag, row[j] = row[j], c
		}
		if row[len(word)] <= allowed {
			return true
		}
	}
	return false
}

func level(text string, words ...string) int { // the first match wins; words go from worst to mildest
	for i, w := range words {
		if near(text, w) {
			return len(words) - i
		}
	}
	return 0
}

func readSurgery(raw string) (f surgeryFacts, flat string, ok bool) {
	flat = reLetters.ReplaceAllString(strings.ToLower(raw), "")
	labels := 0
	for _, w := range []string{"pulse", "temp", "status", "operationsite", "incisions"} {
		if near(flat, w) {
			labels++
		}
	}
	if labels < 3 {
		return f, flat, false
	}
	switch {
	case near(flat, "extremelyweak"):
		f.pulse = 1
	case strings.Contains(flat, "weak"):
		f.pulse = 2
	case strings.Contains(flat, "steady"):
		f.pulse = 3
	case strings.Contains(flat, "strong"):
		f.pulse = 4
	}
	for _, s := range [][2]string{{"heartstopped", "stopped"}, {"nearcoma", "coma"}, {"comingto", "waking"}, {"unconscious", "asleep"}, {"awake", "awake"}} {
		if near(flat, s[0]) {
			f.status = s[1]
			break
		}
	}
	if m := reTemp.FindStringSubmatch(raw); m != nil {
		f.temp, _ = strconv.ParseFloat(m[1]+"."+m[2]+"0", 64)
	} else if m := reAnyTemp.FindStringSubmatch(raw); m != nil {
		f.temp, _ = strconv.ParseFloat(m[1]+"."+m[2], 64)
	}
	if f.temp > 200 { // 98.6 read as 986
		f.temp /= 10
	}
	if f.temp < 80 || f.temp > 115 {
		f.temp = 0
	}
	f.site = level(flat, "unsanitary", "unclean", "notsanitized")
	f.sight = level(flat, "youcantseewhatyouaredoing", "becominghardtosee")
	if f.sight == 0 && near(flat, "hardertosee") {
		f.sight = 1
	}
	f.bleeding = level(flat, "losingbloodquickly", "losingblood")
	if f.bleeding == 2 { // quickly
		f.bleeding = 3
	} else if f.bleeding == 1 && !near(flat, "losingbloodslowly") {
		f.bleeding = 2
	}
	switch {
	case near(flat, "climbingrapidly"):
		f.fever = 3
	case near(flat, "feverisclimbing"):
		f.fever = 2
	case near(flat, "feverisslowlyrising"):
		f.fever = 1
	}
	f.incisions = -1
	if n, ok := readDigit(reIncisions.FindStringSubmatch(raw)); ok {
		f.incisions = n
	}
	bones := reBoneNames.ReplaceAllString(raw, "") // "Incisions: 0 Broken Arm" is not "0 broken"
	f.broken, _ = readDigit(reBroken.FindStringSubmatch(bones))
	f.shattered, _ = readDigit(reShattered.FindStringSubmatch(bones))
	return f, flat, true
}

// SurgeryTracker remembers what earlier screens of the same surgery said.
type SurgeryTracker struct {
	seen      time.Time
	scanned   bool
	lab       bool
	fixed     bool
	fixSeen   bool
	most      int
	incisions int
	diag      *diagnosis
}

// Read turns one screen into the next step.
func (t *SurgeryTracker) Read(raw string, tray map[string]Spot, now time.Time) SurgeryView {
	f, flat, ok := readSurgery(raw)
	f.tray = readTray(tray)
	if !ok {
		return SurgeryView{Text: raw}
	}
	if now.Sub(t.seen) > 12*time.Second {
		*t = SurgeryTracker{}
	}
	t.seen = now
	if near(flat, "notbeendiagnosed") && f.incisions == 0 && t.diag != nil {
		*t = SurgeryTracker{seen: now} // the next patient
	}
	if near(flat, "youscannedthepatient") {
		t.scanned = true
	}
	if near(flat, "performedlabwork") || near(flat, "antibioticsattheready") || near(flat, "youusedantibiotics") {
		t.lab = true
	}
	// The Ultrasound and the Lab Kit can be used once, and then their buttons are empty.
	if f.tray.known {
		t.scanned = t.scanned || !f.tray.scan
	}
	if f.tray.antibiotics {
		t.lab = true
	} else if f.tray.lab {
		t.lab = false
	}
	if t.diag == nil {
		for i := range diagnoses {
			for _, w := range diagnoses[i].words {
				if t.diag == nil && near(flat, w) {
					t.diag, t.scanned = &diagnoses[i], true
				}
			}
		}
	}
	if f.incisions < 0 {
		f.incisions = t.incisions
	}
	// Closing a cut after all cuts were made means the cause has been fixed.
	if t.diag != nil && t.diag.cuts > 0 && t.most >= t.diag.cuts && f.incisions < t.incisions {
		t.fixed = true
	}
	if t.diag == nil && t.scanned && t.most > 0 && f.incisions < t.incisions {
		t.fixed = true
	}
	// The glove shows exactly when the cause can be fixed.
	if f.tray.fix {
		t.fixSeen, t.fixed = true, false
	} else if f.tray.known && t.fixSeen {
		t.fixed = true
	}
	t.incisions, t.most = f.incisions, max(t.most, f.incisions)
	return SurgeryView{Found: true, Advice: t.advise(f), Facts: t.facts(f), Text: raw}
}

func (t *SurgeryTracker) facts(f surgeryFacts) string {
	parts := []string{}
	if t.diag != nil {
		parts = append(parts, t.diag.name)
	}
	if f.temp > 0 {
		parts = append(parts, fmt.Sprintf("%.1f°F", f.temp))
	}
	parts = append(parts, plural(int64(f.incisions), "cut"))
	if s := map[string]string{"asleep": "Asleep", "awake": "Awake", "waking": "Waking up", "coma": "Deep sleep", "stopped": "Heart stopped"}[f.status]; s != "" {
		parts = append(parts, s)
	}
	return strings.Join(parts, "  ·  ")
}

func (t *SurgeryTracker) advise(f surgeryFacts) Advice {
	const (
		sponge, stitches, clamp = "Sponge", "Stitches", "Clamp"
		anesthetic, scalpel     = "Anesthetic", "Scalpel"
	)
	medicine := func(urgent bool, why string) Advice {
		if !t.lab {
			return Advice{"Lab Kit", "Unlocks Antibiotics for the fever. Already used it? Use Antibiotics.", urgent}
		}
		return Advice{"Antibiotics", why, urgent}
	}
	asleep := f.status == "asleep" || f.status == "coma"
	fixed := t.fixed || (t.diag != nil && t.diag.noFix && !f.tray.fix)
	cut := func(why string) Advice {
		switch f.status {
		case "asleep", "coma":
			return Advice{scalpel, why, false}
		case "awake", "waking":
			return Advice{anesthetic, "The patient must be asleep before you cut.", false}
		}
		return Advice{"Wait", "I can't read whether the patient is asleep. Never cut an awake patient.", true}
	}
	switch {
	case f.status == "stopped":
		return Advice{"Defibrillator", "The heart stopped! You have 2 moves.", true}
	case f.sight == 2:
		return Advice{sponge, "You can't see. Nothing else works until you clean up.", true}
	case f.pulse == 1:
		return Advice{"Transfusion", "The pulse is extremely weak.", true}
	case f.bleeding == 3 && (f.incisions == 0 || fixed):
		return Advice{stitches, "The patient is losing blood quickly.", true}
	case f.bleeding == 3 && f.tray.known && !f.tray.clamp:
		return Advice{stitches, "The patient is losing blood quickly.", true}
	case f.bleeding == 3:
		return Advice{clamp, "The patient is losing blood quickly.", true}
	case f.temp >= 106 && f.fever > 0:
		return medicine(true, "The fever is dangerously high.")
	case f.incisions > 0 && (f.status == "awake" || f.status == "waking"):
		return Advice{anesthetic, "The patient is waking up with open cuts.", true}
	case f.pulse == 2:
		return Advice{"Transfusion", "The pulse is weak.", false}
	case f.bleeding > 0 && f.incisions == 0:
		return Advice{stitches, "Stops the bleeding.", false}
	case f.bleeding == 2 && !fixed && (f.tray.clamp || !f.tray.known):
		return Advice{clamp, "Slows the bleeding while you work.", false}
	case f.sight == 1:
		return Advice{sponge, "It is getting hard to see, which causes mistakes.", false}
	case f.fever > 0 || f.temp > 100.4:
		return medicine(false, "Brings the fever down.")
	case !t.scanned && t.diag == nil:
		return Advice{"Ultrasound", "Finds out what is wrong.", false}
	case f.site >= 2 || (f.site == 1 && f.incisions == 0 && !fixed):
		return Advice{"Antiseptic", "Clean the operation site to prevent a fever.", false}
	case f.shattered > 0 && f.incisions > 0:
		return Advice{"Pins", "Fixes " + plural(int64(f.shattered), "shattered bone") + ".", false}
	case f.shattered > 0 && fixed:
		return cut("One cut, to reach the shattered bones.")
	case f.broken > 0:
		return Advice{"Splint", "Fixes " + plural(int64(f.broken), "broken bone") + ".", false}
	case f.tray.fix:
		return Advice{"Fix it!", "Press the glove to fix the cause.", false}
	case !fixed && t.diag != nil && f.incisions < t.diag.cuts:
		return cut(fmt.Sprintf("Cut %d of %d.", f.incisions+1, t.diag.cuts))
	case !fixed && t.diag != nil:
		return Advice{"Fix it!", "Press the glove. Already done, or no glove? Use Stitches.", false}
	case !fixed && f.incisions == 0:
		return cut("Make the first cut.")
	case !fixed && f.tray.known && f.tray.scalpel:
		return cut("No glove yet, so make one more cut.")
	case !fixed && asleep:
		return Advice{"Fix it!", "Press the glove if you see it. No glove yet? Use the Scalpel once more.", false}
	case f.incisions > 0:
		return Advice{stitches, "Close " + plural(int64(f.incisions), "cut") + ".", false}
	}
	return Advice{"All done", "The patient looks healthy.", false}
}

// SurgeryCorner checks a corner name.
func SurgeryCorner(s string) bool {
	return s == "top-left" || s == "top-right" || s == "bottom-left" || s == "bottom-right"
}
