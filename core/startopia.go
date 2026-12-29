package core

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Startopia help: reads the star voyage window and names the next tool. Like the other helpers it only reads
// and shows; it never presses anything.
//
// The mission window shows the mission's name, Ship Health, Crew Health and Reputation, the result of the
// last tool ("[Skill Success] You scan the area with the Tactical Drone!") and a button for each tool. The
// Growtopia Wiki (Guide:Startopia, "Types of Missions") lists the tools each mission needs, in order. A skill
// fail repeats the step.

// The twelve star tools.
const (
	starDrone = iota
	starTeleporter
	starScanner
	starBlaster
	starDocs
	starShields
	starTorpedo
	starDiplomat
	starBolt
	starMeds
	starBrain
	starSupplies
)

type starTool struct {
	name    string
	what    string   // what it does, from the wiki's tool list
	names   []string // letters of its name in the story text
	buttons []string // letters of its button's label
}

var starTools = []starTool{
	{"Tactical Drone", "Scans around the ship.", []string{"tacticaldrone"}, []string{"tacdrone", "tacticaldrone", "tdrone", "tacticaldr"}},
	{"Teleporter Charge", "Sends or brings back the crew.", []string{"teleportercharge", "teleporter"}, []string{"teleporter", "teleportercharge"}},
	{"Quadriscanner", "Scans for details.", []string{"quadriscanner"}, []string{"qscanner", "quadriscanner"}},
	{"Gigablaster", "Fights aliens near the crew.", []string{"gigablaster"}, []string{"gigablaster"}},
	{"Stellar Documents", "Handles reports and diplomacy.", []string{"stellardocuments", "stellardocs"}, []string{"stellardocs", "stellardocuments"}},
	{"HyperShields", "Shields the ship.", []string{"hypershields", "hypershield"}, []string{"hypershields", "hshields"}},
	{"Growton Torpedo", "Fires at ships and beasts.", []string{"growtontorpedo", "torpedoes", "torpedo"}, []string{"growtontorp", "growtontorpedo"}},
	{"Cyborg Diplomat", "Talks with aliens.", []string{"cyborgdiplomat"}, []string{"cydiplomat", "cyborgdiplomat"}},
	{"Galactibolt", "Repairs the ship.", []string{"galactibolt"}, []string{"galactibolt"}},
	{"Space Meds", "Heals the crew.", []string{"spacemeds"}, []string{"spacemeds"}},
	{"AI Brain", "Fights and guards computers.", []string{"aibrain", "albrain"}, []string{"aibrain", "albrain"}},
	{"Star Supplies", "Raises reputation, distracts beasts.", []string{"starsupplies"}, []string{"starsupplies", "supplies"}},
}

// starCode turns the letters of the mission table into tools.
var starCode = map[rune]int{'D': starDrone, 'T': starTeleporter, 'Q': starScanner, 'G': starBlaster, 'S': starDocs, 'H': starShields,
	'P': starTorpedo, 'C': starDiplomat, 'B': starBolt, 'M': starMeds, 'A': starBrain, 'U': starSupplies}

type starMission struct {
	name   string
	titles []string // the names the window shows
	steps  []int
}

// From the wiki's "Types of Missions" table: names, then the tools in order (letters as in starCode).
var starMissions = func() []starMission {
	table := []struct{ names, steps string }{
		{"Set a Course", "DS"},
		{"Parasite Hunt/Rebel Hunt/Bug Hunt/Spider Hunt/Smuggler Hunt/Xenoid Hunt/Hive Hunt/Pirate Hunt/Greezak Hunt/Robot Hunt", "DTQGT"},
		{"Warp Data/Pilot Data/Warfare Data/Storm Data/Collision Data/Asteroid Data/Skeleton Data/Moon Data/Cargo Data/Energy Data/" +
			"Devastation Data/Radiation Data/Weapons Data/Debris Data/Literary Data/Relic Data/Mineral Data/Weird Contraption", "DTQTS"},
		{"Rebel Attack/Alien Attack/Mafia Attack/Greezak Attack/Robot Attack/Pirate Attack/Junker Attack/Smuggler Attack/Volcanix Attack/Xenoid Attack", "DHPP"},
		{"A Challenge?!", "DHHHH"},
		{"Outpost Attack/One Angry Ship", "DPCTST"},
		{"Solar Impact!", "HBMAD"},
		{"Salvage Run/Windy Days", "DTQT"},
		{"Starachnid Attack", "DPUPG"},
		{"Miner Rescue", "BDTQTT"},
		{"Hunter and Prey", "DATGT"},
		{"Life Pod", "TQMU"},
		{"Ancient Temple", "DCUS"},
		{"Dark Ship", "DTAPP"},
		{"Experimental Salvage", "DTTT"},
		{"Ship Rescue", "DTQMT"},
		{"Bad Taste", "TCSG"},
		{"A Strange One", "DCBAS"},
		{"Skeleton Crew", "TQAS"},
		{"Tasty Cakes", "DTQAQGT"},
		{"Ghost Ship", "DTQCST"},
		{"Giant Skeleton", "DAHU"},
		{"Cryonite Crisis", "TQGQAAHST"},
		{"Pit O' Trouble", "DTQGTP"},
		{"Close Encounter", "DACCQA"},
		{"Boarding Party", "QGG"},
		{"Taking Aim", "DTGT"},
		{"Junk Punks", "ADPA"},
		{"Escape Pod", "DHTQGMQTP"},
		{"Growlactus", "DHPCGATQGT"},
		{"Xenoid Duel/Junker Duel/Rebel Duel/Raider Duel/Pirate Duel", "DHPAP"},
		{"Space Station Extermination/Moon Extermination/Cargo Ship Extermination/Mining Colony Extermination", "DTQUGS"},
		{"Shadow Stalkers", "DTQAGTQTP"},
		{"Planet Calamity", "DTATHPT"},
		{"Scientific Outpost Delivery/Missile Base Delivery/Mining Colony Delivery/Moon Base Delivery", "DTQGUT"},
		{"Who's There?/She's Gonna Blow!", "DTQAQGT"},
		{"Doing The Right Thing!/Secret Stash", "DHTGQT"},
		{"Putting Down Roots", "DTQCSU"},
		{"Daydreamer", "DTCG"},
		{"A Tasty Bite", "DCBQABP"},
		{"Asteroid Rescue/Cargo Ship Rescue/Mining Colony Rescue/Space Station Rescue/Moon Rescue", "DTCMS"},
		{"Planet Of Echoes", "DCTQGT"},
		{"Prevent War", "HDCTSBU"},
		{"Stuck In The Middle", "DHACA"},
		{"Space Detective", "DTSP"},
		{"Doctor In The House!", "DTCMGC"},
		{"Space Junk Cleanup/Asteroid Cleanup/Radiation Cleanup/Rocket Parts Cleanup", "DHPHS"},
		{"Gross Mistake", "DTQGUT"},
		{"Blackout", "BDHPPB"},
		{"Lonely Little Droid", "CTUQG"},
		{"Doing The Job!", "DCTUST"},
		{"Space Opera", "DTCCGS"},
		{"A New Home", "DCPCUMHPC"},
	}
	var out []starMission
	for _, row := range table {
		var steps []int
		for _, c := range row.steps {
			steps = append(steps, starCode[c])
		}
		for _, title := range strings.Split(row.names, "/") {
			out = append(out, starMission{title, []string{letters(title)}, steps})
		}
	}
	return out
}()

// Events during a voyage that need one tool, from the wiki's "External Missions & Encounters" table.
var starEvents = []struct {
	words []string
	tool  int
}{
	{[]string{"grumpyambassador", "itsyourmother"}, starDiplomat},
	{[]string{"hackingourcomputer", "alltheyseearethepopups"}, starBrain},
	{[]string{"leakingradiation"}, starMeds},
	{[]string{"misfileddocuments", "bureaucratfromlaymtak"}, starDocs},
	{[]string{"wingofpirateships", "grindingsoundcomingfromoutside", "testfireofthetorpedoes"}, starTorpedo},
	{[]string{"siliccoidworms", "silicoidworms", "shieldgeneratorstillfluctuating", "spacedebris"}, starShields},
	{[]string{"rabidspacedogs", "disloyalcrew", "spacesnakesattack"}, starBlaster},
	{[]string{"maincargodoorisntopening", "leftengineisalmosthangingoff", "lightsthroughouttheshiparefailing",
		"shipsplumbingisntworking", "losingpressuretothatoxygenleak"}, starBolt},
	{[]string{"starvationcrisis"}, starSupplies},
}

var (
	reStarShip   = regexp.MustCompile(`(?i)sh[il1]p\W{0,2}h\w{3,6}\W{0,3}([0-9oil]{1,3})\s*%?`)
	reStarCrew   = regexp.MustCompile(`(?i)crew\W{0,2}h\w{3,6}\W{0,3}([0-9oil]{1,3})\s*%?`)
	reStarRep    = regexp.MustCompile(`(?i)rep\w{4,9}\W{0,3}([0-9oil]{1,3})\s*%?`)
	reStarResult = regexp.MustCompile(`(?i)sk[il1]{2,3}\s*(succ?e?ss?|fa[il1]{1,2}e?d?)`)
	reStarHave   = regexp.MustCompile(`(\d{1,4})\s*([A-Za-z][A-Za-z .]{2,22}?)\s*[.,;]`)
	reStarWord   = regexp.MustCompile(`[a-z]{4,}`)
)

const (
	starHold   = 2500 * time.Millisecond // a missed reading keeps the last view this long
	starForget = 2 * time.Minute         // the step count is forgotten after this long without a mission
	starLow    = 30                      // a stat at or below this is in danger [assumed]
)

// starReading is what one screen says.
type starReading struct {
	restock string // the "Not Enough Star Tools!" screen: what is short
	stats   [3]int // ship, crew, reputation; -1 unknown
	mission *starMission
	result  int // 0 none, 1 success, 2 fail
	tool    int // the tool of the last result, -1 unknown
	msg     map[string]bool
	event   int  // a tool an event asks for, -1 none
	tools   bool // the "Not Enough Star Tools!" screen
	done    bool // the last story of a mission, without stats
}

// StarReader gives a steady view of a star voyage.
type StarReader struct {
	mission  *starMission
	step     int  // tools done
	sure     bool // false if the step was guessed from a single screen
	msg      map[string]bool
	pendMsg  map[string]bool
	pendMis  *starMission
	lastSeen time.Time

	key   string
	next  string
	tries int
	view  SurgeryView
	want  int
	good  time.Time
	spot  Spot
}

// NewStarReader makes a Startopia helper.
func NewStarReader() *StarReader { return &StarReader{want: -1} }

// starNear compares two strings of letters, forgiving one mistake per six letters.
func starNear(a, b string) bool {
	if a == b {
		return true
	}
	allowed := len(b) / 6
	if allowed == 0 || starAbs(len(a)-len(b)) > allowed {
		return false
	}
	return starDistance(a, b) <= allowed
}

func starAbs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func starDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diag := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			c := diag
			if a[i-1] != b[j-1] {
				c = min(diag, row[j], row[j-1]) + 1
			}
			diag, row[j] = row[j], c
		}
	}
	return row[len(b)]
}

func starNum(m []string) int {
	if m == nil {
		return -1
	}
	n, err := strconv.Atoi(strings.NewReplacer("o", "0", "O", "0", "i", "1", "l", "1", "I", "1").Replace(m[1]))
	if err != nil || n > 100 {
		return -1
	}
	return n
}

// starMissionAt finds the mission whose name ends the text before "Ship Health".
func starMissionAt(before string) *starMission {
	var best *starMission
	for i := range starMissions {
		m := &starMissions[i]
		for _, t := range m.titles {
			if best != nil && len(t) <= len(best.titles[0]) {
				continue
			}
			ok := strings.HasSuffix(before, t)
			for n := len(t) - 1; !ok && n <= len(t)+1 && len(t) >= 6; n++ {
				ok = n <= len(before) && starNear(before[len(before)-n:], t)
			}
			if ok {
				best = m
			}
		}
	}
	return best
}

// starToolIn returns the first tool named in the letters, -1 if none.
func starToolIn(flat string) int {
	best, at := -1, len(flat)
	for i, t := range starTools {
		for _, n := range t.names {
			if k := strings.Index(flat, n); k >= 0 && k < at {
				best, at = i, k
			}
		}
	}
	if best >= 0 {
		return best
	}
	for i, t := range starTools { // a misread letter
		for _, n := range t.names {
			if len(n) >= 10 && near(flat, n) {
				return i
			}
		}
	}
	return -1
}

func starRead(raw string) (r starReading, ok bool) {
	r.tool, r.event = -1, -1
	flat := letters(raw)
	if near(flat, "notenoughstartools") {
		r.tools, r.restock = true, starShort(raw)
		return r, true
	}
	labels := 0
	for _, w := range []string{"shiphealth", "crewhealth", "reputation"} {
		if near(flat, w) || starNearIn(flat, w) {
			labels++
		}
	}
	r.stats = [3]int{starNum(reStarShip.FindStringSubmatch(raw)), starNum(reStarCrew.FindStringSubmatch(raw)), starNum(reStarRep.FindStringSubmatch(raw))}
	nums := 0
	for _, n := range r.stats {
		if n >= 0 {
			nums++
		}
	}
	if labels < 2 || nums == 0 {
		return starDone(raw)
	}
	if at := reStarShip.FindStringIndex(raw); at != nil {
		r.mission = starMissionAt(letters(raw[:at[0]]))
	}
	if m := reStarResult.FindStringSubmatchIndex(raw); m != nil {
		r.result = 1
		if strings.HasPrefix(strings.ToLower(raw[m[2]:m[3]]), "fa") {
			r.result = 2
		}
		rest := raw[m[1]:]
		line := letters(rest[:min(len(rest), 90)])
		r.tool = starToolIn(line)
		story := strings.ToLower(rest)
		if end := strings.Index(story, "warning"); end >= 0 { // the warp warning stays under every story
			story = story[:end]
		}
		// The kind and the tool are part of the message, so a fail and the success after it differ.
		r.msg = map[string]bool{fmt.Sprint("#", r.result, r.tool): true}
		for _, w := range reStarWord.FindAllString(story, -1) {
			r.msg[w] = true
		}
	}
	for _, e := range starEvents {
		for _, w := range e.words {
			if strings.Contains(flat, w) || len(w) >= 12 && near(flat, w) {
				r.event = e.tool
			}
		}
	}
	return r, true
}

// starDone reads the end of a mission: its name, then the success of its last tool, and no stats.
func starDone(raw string) (r starReading, ok bool) {
	r.tool, r.event = -1, -1
	m := reStarResult.FindStringSubmatchIndex(raw)
	if m == nil || strings.HasPrefix(strings.ToLower(raw[m[2]:m[3]]), "fa") {
		return r, false
	}
	r.mission = starMissionAt(letters(raw[:m[0]]))
	rest := raw[m[1]:]
	r.tool = starToolIn(letters(rest[:min(len(rest), 90)]))
	if r.mission == nil || r.tool < 0 || r.tool != r.mission.steps[len(r.mission.steps)-1] {
		return r, false
	}
	r.done, r.result, r.stats = true, 1, [3]int{-1, -1, -1}
	return r, true
}

// starNearIn finds a short label with one wrong letter ("shiphea1th" has no letter there, so it is gone).
func starNearIn(flat, w string) bool {
	for n := len(w) - 1; n <= len(w)+1; n++ {
		for at := 0; at+n <= len(flat); at++ {
			if starDistance(flat[at:at+n], w) <= 1 {
				return true
			}
		}
	}
	return false
}

// starShort reads "You have 16 Gigablaster, 4 Teleporter Charge, ..." and names the tools under 10.
func starShort(raw string) string {
	i := strings.Index(strings.ToLower(raw), "you have")
	if i < 0 {
		return ""
	}
	var low []string
	seen := map[int]bool{}
	for _, m := range reStarHave.FindAllStringSubmatch(raw[i:]+".", -1) {
		t := starToolIn(letters(m[2]))
		n, _ := strconv.Atoi(m[1])
		if t >= 0 && !seen[t] {
			seen[t] = true
			if n < 10 {
				low = append(low, fmt.Sprintf("%s %d", starTools[t].name, n))
			}
		}
	}
	return strings.Join(low, ", ")
}

func starSimilar(a, b map[string]bool) bool {
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	same := 0
	for w := range a {
		if strings.HasPrefix(w, "#") && !b[w] {
			return false
		}
		if b[w] {
			same++
		}
	}
	return float64(same) >= 0.6*float64(min(len(a), len(b)))
}

// track counts the steps done. A new result must be read twice before it counts.
func (r *StarReader) track(f starReading, now time.Time) (pending bool) {
	if now.Sub(r.lastSeen) > starForget {
		r.mission, r.step, r.sure, r.msg, r.pendMsg, r.pendMis = nil, 0, false, nil, nil, nil
	}
	r.lastSeen = now
	if f.mission != nil && f.mission != r.mission {
		if r.pendMis != f.mission {
			r.pendMis = f.mission
			return true
		}
		r.mission, r.step, r.sure, r.msg, r.pendMsg = f.mission, 0, true, nil, nil
		if f.result != 0 { // started in the middle
			r.sure = false
		}
	}
	r.pendMis = nil
	if f.done && r.mission == f.mission {
		r.step, r.sure = len(r.mission.steps), true
		return false
	}
	if r.mission == nil || f.result == 0 || f.tool < 0 || starSimilar(f.msg, r.msg) {
		return false
	}
	if !starSimilar(f.msg, r.pendMsg) {
		r.pendMsg = f.msg
		return true
	}
	r.msg, r.pendMsg = f.msg, nil
	if f.event == f.tool { // the answer to an event, not a step
		return false
	}
	steps := r.mission.steps
	at := -1
	for i := r.step; i < len(steps); i++ {
		if steps[i] == f.tool {
			at = i
			break
		}
	}
	if at < 0 {
		return false // a repair or heal on the side
	}
	if at != r.step {
		r.sure = false
	}
	if f.result == 1 {
		r.step = at + 1
	} else {
		r.step = at
	}
	return false
}

// Look reads one screen.
func (r *StarReader) Look(s Screen) (view SurgeryView, mark Spot, ok, again bool) {
	f, found := starRead(s.Text)
	if !found {
		if r.view.Found && s.Now.Sub(r.good) < starHold {
			return r.view, r.spot, r.spot != Spot{}, true
		}
		r.key, r.next, r.tries, r.view, r.want, r.spot = "", "", 0, SurgeryView{}, -1, Spot{}
		return SurgeryView{Text: s.Text}, Spot{}, false, false
	}
	r.good = s.Now
	if !f.tools {
		again = r.track(f, s.Now)
	}
	buttons := starButtons(s.Words)
	key := r.keyOf(f)
	if key != r.key && !(r.tries > 0 && key == r.next) && r.tries < 4 {
		r.next, r.tries = key, r.tries+1
		again = true
	} else if !again {
		if key != r.key {
			r.key = key
			r.view, r.want = r.advise(f, buttons)
		}
		r.tries = 0
	}
	r.spot = Spot{}
	if r.want == starContinue {
		buttons = starContinueButton(s.Words)
	}
	if b, has := buttons[r.want]; has && r.want >= 0 {
		r.spot = b
	}
	view = r.view
	view.Text = s.Text
	if !view.Found { // not confirmed yet
		return SurgeryView{Text: s.Text}, Spot{}, false, again
	}
	return view, r.spot, r.spot != Spot{}, again
}

func starBucket(n int) int {
	switch {
	case n < 0:
		return -1
	case n <= starLow:
		return n
	}
	return 100
}

func (r *StarReader) keyOf(f starReading) string {
	if f.tools {
		return "restock|" + f.restock
	}
	name := ""
	if r.mission != nil {
		name = r.mission.name
	}
	return fmt.Sprint(name, r.step, r.sure, f.result == 2, f.event, f.tool == f.event, starBucket(f.stats[0]), starBucket(f.stats[1]), starBucket(f.stats[2]), f.result != 0)
}

func (r *StarReader) facts(f starReading) string {
	stats := []string{}
	for i, n := range f.stats {
		if n >= 0 {
			stats = append(stats, fmt.Sprintf("%s %d%%", [3]string{"Hull", "Crew", "Rep"}[i], n))
		}
	}
	out := strings.Join(stats, " ")
	if r.mission != nil && out == "" {
		return r.mission.name
	}
	if r.mission != nil {
		if s := r.mission.name + "  ·  " + out; len(s) <= 55 {
			out = s
		}
	}
	return out
}

func (r *StarReader) advise(f starReading, buttons map[int]Spot) (SurgeryView, int) {
	view := SurgeryView{Found: true, Label: "STARTOPIA", Facts: r.facts(f)}
	if f.tools {
		view.Facts = ""
		view.Advice = Advice{Tool: "Tools ready", Why: "You have at least 10 of each tool, as the wiki advises."}
		if f.restock != "" {
			view.Advice = Advice{Tool: "Restock tools", Why: starCut("Under 10 (wiki advises 10 of each): " + f.restock)}
		}
		return view, -1
	}
	use := func(tool int, why string, urgent bool) (SurgeryView, int) {
		view.Advice = Advice{Tool: starTools[tool].name, Why: starCut(why), Urgent: urgent}
		return view, tool
	}
	// A stat near zero ends the voyage, so it comes first.
	for i, low := range [3]struct {
		tool  int
		label string
		what  string
	}{{starBolt, "LOW HULL", "Ship health"}, {starMeds, "LOW CREW", "Crew health"}, {starSupplies, "LOW REP", "Reputation"}} {
		if n := f.stats[i]; n >= 0 && n <= starLow {
			view.Label = low.label
			return use(low.tool, fmt.Sprintf("%s is %d%%. At 0 the voyage fails and costs Star Fuel.", low.what, n), true)
		}
	}
	if f.event >= 0 && f.tool != f.event {
		view.Label = "SHIP EVENT"
		return use(f.event, "The wiki says this event needs the "+starTools[f.event].name+".", false)
	}
	if r.mission == nil {
		if f.result == 0 {
			return use(starDrone, "I can't read the mission. Most voyages start with the Tactical Drone.", false)
		}
		view.Advice = Advice{Tool: "Read the story", Why: "I can't read the mission. Teleporter moves the crew, Q-Scanner scans, Gigablaster fights."}
		return view, -1
	}
	steps := r.mission.steps
	if f.done {
		view.Advice = Advice{Tool: "The voyage continues!", Why: "Mission complete. That button under the story starts the next one."}
		return view, starContinue
	}
	if r.step >= len(steps) {
		view.Advice = Advice{Tool: "Mission done", Why: "All " + strconv.Itoa(len(steps)) + " steps are done. Wait for the reward."}
		return view, -1
	}
	tool := steps[r.step]
	why := fmt.Sprintf("Step %d of %d. %s", r.step+1, len(steps), starTools[tool].what)
	if f.result == 2 && f.tool == tool {
		why = fmt.Sprintf("Skill fail: use it again. Step %d of %d.", r.step+1, len(steps))
	}
	if !r.sure && r.step > 0 {
		// The last tool comes again later: the screen alone can't tell which time it was.
		done := steps[r.step-1]
		for k := r.step; k < len(steps); k++ {
			if steps[k] == done {
				then := "the mission is done"
				if k+1 < len(steps) {
					then = "use " + starTools[steps[k+1]].name
				}
				why = fmt.Sprintf("Step %d of %d, if the %s was its first use. If not, %s.", r.step+1, len(steps), starTools[done].name, then)
				break
			}
		}
	}
	return use(tool, why, false)
}

func starCut(s string) string {
	if len(s) <= 95 {
		return s
	}
	return strings.TrimSpace(s[:92]) + "..."
}

// starContinue is the button that ends a mission, as a tool number.
const starContinue = 100

func starContinueButton(words []Word) map[int]Spot {
	for i, w := range words {
		if starNear(letters(w.Text), "continues") {
			a, b := i, i
			for a > 0 && words[a-1].Line == w.Line {
				a--
			}
			for b+1 < len(words) && words[b+1].Line == w.Line {
				b++
			}
			x0, x1 := words[a].X, words[b].X+words[b].W
			return map[int]Spot{starContinue: {x0 - 0.3*w.H, w.Y - 0.3*w.H, x1 - x0 + 0.6*w.H, 1.6 * w.H}}
		}
	}
	return nil
}

// starButtons finds the tool buttons by the names under them. The picture is the icon above the name.
func starButtons(words []Word) map[int]Spot {
	type label struct {
		tool    int
		x, y, h float64
	}
	var labels []label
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
		flat := letters(text)
		for t, tool := range starTools {
			if slices.ContainsFunc(tool.buttons, func(b string) bool { return starNear(flat, b) }) {
				first, last := part[0], part[len(part)-1]
				labels = append(labels, label{t, (first.X + last.X + last.W) / 2, first.Y, first.H})
				break
			}
		}
		i = j
	}
	if len(labels) == 0 {
		return nil
	}
	hs := []float64{}
	for _, l := range labels {
		hs = append(hs, l.h)
	}
	slices.Sort(hs)
	h := hs[len(hs)/2]
	out := map[int]Spot{}
	for _, l := range labels {
		size := 4.4 * h
		out[l.tool] = Spot{l.x - size/2, l.y - 0.5*h - size, size, size}
	}
	return out
}
