package core

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // Windows has no list of time zones that Go can use
)

// Quest help: reads the game's quest windows and keeps a list for today. It only reads; the player plays.

// Quest is one entry of the player's list.
type Quest struct {
	ID    string `json:"id"`
	Daily bool   `json:"daily"` // the daily quest, which is gone after midnight
	Text  string `json:"text"`
	Have  int64  `json:"have"`
	Need  int64  `json:"need"`
	Item  string `json:"item"`  // what to bring, "" for other quests
	Guide string `json:"guide"` // a guide in ui/guides.json
	Tip   string `json:"tip"`
	Done  bool   `json:"done"`
}

type questBoard struct {
	Version int             `json:"version"`
	Day     string          `json:"day"`
	Quests  []Quest         `json:"quests"`
	Ticks   map[string]bool `json:"ticks"`
}

// questHelp is the part of App that belongs to quests.
type questHelp struct {
	mu    sync.Mutex
	board questBoard
	on    bool
	last  []Quest // the previous reading: only what is read twice counts
	view  SurgeryView
	good  time.Time
}

// questRules: the first rule whose words are all in the quest wins.
var questRules = []struct {
	words, guide, tip string
}{
	{"deliver gem", "gems", "Have the gems ready before you hand them in."},
	{"growtoken", "growtokens", "The daily quest and the first role quest of the day give one each."},
	{"wolf", "wolfworld", "Use a Wolf Whistle. You get 10 minutes for the parkour."},
	{"lobster", "lobster", "Put 5 bait in each trap. It takes a day or two, so set them early."},
	{"sea life", "lobster", "Put 5 bait in each trap. It takes a day or two, so set them early."},
	{"fish", "fishing", "Tap when you see the splash. Better bait catches heavier fish."},
	{"provider", "providers", "Many cows, chickens or other providers at once is the fastest."},
	{"harmonic", "crystals", "Five crystals on one tile, then match the chi around them."},
	{"crystal", "crystals", "Five crystals on one tile, then match the chi around them."},
	{"radioactive", "geiger", "Green rings mean you are close. Stand still on the spot."},
	{"villain", "villains", "Turn on Villain help. It shows the card to play."},
	{"surger", "surgery", "Turn on Surgery help. It shows the tool to use."},
	{"chemical", "chemsynth", "Match every tank to the colour in the small square under it."},
	{"forge", "forging", "Heat the Forge with 11 Nuclear Fuel first."},
	{"sew", "sewing", "Three Silk Bolts in the right order make one item."},
	{"fire", "fires", "A Fire Hose, Water Balloon or Water Bucket puts fire out."},
	{"cook", "cooking", "Pick a recipe whose ingredients are cheap."},
	{"meal", "cooking", "Pick a recipe whose ingredients are cheap."},
	{"voyage", "startopia", "Bring enough Star Fuel and a mix of star tools."},
	{"defeat player", "pvp", "Play short rounds in a game world with a friend."},
	{"xp", "xp", "Trees and blocks of high rarity give the most XP per hit."},
	{"rarity plant", "farming", "Rarity adds up: 100 seeds of rarity 20 count 2,000."},
	{"plant", "farming", "Rarity adds up: 100 seeds of rarity 20 count 2,000."},
	{"harvest", "farming", "Rarity adds up: high rarity trees need far fewer harvests."},
	{"rarity", "farming", "Rarity adds up: high rarity blocks need far fewer hits."},
	{"block", "farming", "Any block counts, so use cheap ones that break fast."},
	{"gem", "gems", "Breaking farmable blocks is the usual way to earn gems."},
	{"deliver", "", "Open it to see the cheapest way to get them."},
}

const questVerbs = `defeat|harvest|smash|break|build|deliver|submit|bring|plant|splice|earn|sew|catch|find|forge|trap|put out|create|cook|survive|complete|perform|train|win|collect|shatter|prepare|banish`

var (
	questGoal   = regexp.MustCompile(`(?i)\b((?:` + questVerbs + `)\b[^()]{2,90}?)\s*\(\s*([\doOlI][\doOlI,. ]*)\s*/\s*([\doOlI][\doOlI,. ]*)\s*\)`)
	questStart  = regexp.MustCompile(`(?i)\b(?:` + questVerbs + `)\s+[\d]`)
	questAmount = regexp.MustCompile(`(?i)^[a-z ]*?\s*([\d][\d,.]*)\s*(?:x\s+)?(.+)$`)
	questPounds = regexp.MustCompile(`(\d) ?[1Il]b`)
	questNumber = regexp.MustCompile(`\b\d[\d,.]*\b`)
)

// questInt reads a number in which letters were mistaken for digits.
func questInt(s string) int64 {
	s = strings.NewReplacer("o", "0", "O", "0", "l", "1", "I", "1", ",", "", ".", "", " ", "").Replace(s)
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n > 1e9 {
		return 0
	}
	return n
}

// questItem finds an item by the name used in a quest: often plural, sometimes with a misread letter.
func (s *state) questItem(name string, typos bool) (string, bool) {
	name = strings.Trim(squash(name), " .,:;!")
	for _, try := range []string{name, strings.TrimSuffix(name, "s"), strings.TrimSuffix(name, "es"), strings.TrimSuffix(name, "ies") + "y"} {
		if i, k, ok := s.resolve(try); ok {
			return s.fullName(i, k), true
		}
	}
	key := []rune(looseKey(name))
	if !typos || len(key) < 6 {
		return "", false
	}
	found := ""
	for n := range s.search {
		e := &s.search[n]
		full := s.fullName(e.item, e.kind)
		if d := len([]rune(full)) - len(key); d > 2 || d < -2 || !oneTypo(key, []rune(looseKey(full))) {
			continue
		}
		if found != "" && found != full {
			return "", false // two items are as close: do not guess
		}
		found = full
	}
	return found, found != ""
}

// oneTypo reports whether one changed, missing or extra letter turns a into b.
func oneTypo(a, b []rune) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) == len(b) {
		return i == len(a) || slices.Equal(a[i+1:], b[i+1:])
	}
	return slices.Equal(a[i:], b[i+1:])
}

func (s *state) newQuest(text string, have, need int64, daily bool) Quest {
	text = questPounds.ReplaceAllString(squash(text), "${1}lb")
	q := Quest{Text: text, Have: min(have, need), Need: need, Daily: daily, Done: need > 0 && have >= need}
	low := strings.ToLower(text)
	first, _, _ := strings.Cut(low, " ")
	if first == "deliver" || first == "submit" || first == "bring" {
		if m := questAmount.FindStringSubmatch(text); m != nil {
			if q.Item, _ = s.questItem(m[2], true); q.Item == "Gems" {
				q.Item = ""
			}
		}
	}
	if q.Item != "" {
		q.Tip = "Open it to see the cheapest way to get them."
	} else {
		for _, r := range questRules {
			if !slices.ContainsFunc(strings.Fields(r.words), func(w string) bool { return !strings.Contains(low, w) }) {
				q.Guide, q.Tip = r.guide, r.tip
				break
			}
		}
	}
	// Not the text itself: a letter that is read differently next time must not make a second entry.
	q.ID = looseKey(text)
	if about := q.Guide + q.Item; about != "" {
		q.ID = strings.Join([]string{first, strconv.FormatInt(need, 10), about, strconv.FormatBool(strings.Contains(low, "rarity"))}, " ")
	}
	return q
}

// readQuests finds the quests in the text of one screen.
func (s *state) readQuests(raw string) []Quest {
	raw = squash(raw)
	var out []Quest
	add := func(q Quest) {
		if len(out) < 12 && !slices.ContainsFunc(out, func(o Quest) bool { return o.ID == q.ID }) {
			out = append(out, q)
		}
	}
	for _, m := range questGoal.FindAllStringSubmatch(raw, -1) {
		text, have, need := m[1], questInt(m[2]), questInt(m[3])
		if at := questStart.FindAllStringIndex(text, -1); len(at) > 0 {
			text = text[at[len(at)-1][0]:] // words before it belong to something else
		}
		if need > 0 {
			add(s.newQuest(text, have, need, false))
		}
	}
	low := strings.ToLower(raw)
	if strings.Contains(low, "emporium") || strings.Contains(low, "surg-e") {
		return out // the menu, which names every kind of quest
	}
	from := strings.Index(low, "what i want is this")
	if from < 0 {
		from = strings.Index(low, "daily quest")
	}
	if from < 0 || from > len(raw) || len(out) > 0 {
		return out
	}
	rest := raw[from:]
	for _, at := range questNumber.FindAllStringIndex(rest, -1) {
		need := questInt(rest[at[0]:at[1]])
		words := strings.Fields(rest[at[1]:])
		if need < 1 || need > 5000 || len(out) == 2 {
			continue
		}
		for n := min(len(words), 7); n > 0; n-- { // the longest name wins
			if name, ok := s.questItem(strings.Join(words[:n], " "), false); ok {
				add(s.newQuest("Deliver "+strconv.FormatInt(need, 10)+" "+name, 0, need, true))
				break
			}
		}
	}
	return out
}

var gameZone = sync.OnceValue(func() *time.Location {
	if z, err := time.LoadLocation("America/New_York"); err == nil {
		return z
	}
	return time.FixedZone("EST", -5*3600)
})

// gameDay is the date in Growtopia and when the next one starts.
func gameDay(now time.Time) (string, time.Time) {
	t := now.In(gameZone())
	return t.Format("2006-01-02"), time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
}

// roll starts a new day if it is time. The caller holds h.mu.
func (h *questHelp) roll(now time.Time) {
	day, _ := gameDay(now)
	b := &h.board
	if b.Ticks == nil || b.Day != day {
		b.Ticks = map[string]bool{}
		b.Quests = slices.DeleteFunc(b.Quests, func(q Quest) bool { return q.Daily || q.Done })
	}
	b.Version, b.Day = 1, day
}

// put adds quests or updates their progress, and reports whether something changed. The caller holds h.mu.
func (h *questHelp) put(list []Quest) bool {
	changed := false
	for _, q := range list {
		i := slices.IndexFunc(h.board.Quests, func(o Quest) bool { return o.ID == q.ID })
		switch {
		case i < 0 && len(h.board.Quests) < 40:
			h.board.Quests = append(h.board.Quests, q)
			changed = true
		case i >= 0 && (!q.Daily && h.board.Quests[i] != q): // the daily quest shows no progress
			h.board.Quests[i] = q
			changed = true
		}
	}
	return changed
}

// seeQuests takes the text of one screen and returns what to show over the game.
func (a *App) seeQuests(raw string) SurgeryView {
	list, now, h := a.st.Load().readQuests(raw), a.now(), &a.quests
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(list) == 0 {
		h.last = nil
		if now.Sub(h.good) > surgeryGone {
			h.view = SurgeryView{}
		}
		return h.view
	}
	h.good = now
	if !slices.Equal(list, h.last) {
		h.last = list
		return h.view // wait for the second look
	}
	h.roll(now)
	if h.put(list) {
		a.save("quests.json", h.board)
	}
	left := slices.DeleteFunc(slices.Clone(list), func(q Quest) bool { return q.Done })
	h.view = SurgeryView{Found: true, Label: "SAVED TO YOUR LIST", Advice: Advice{Tool: "All done", Why: "Collect your reward."}}
	if len(left) > 0 {
		h.view.Advice = Advice{Tool: plural(int64(len(left)), "quest") + " to do", Why: left[0].Text + ". " + left[0].Tip}
		h.view.Facts = "Open GrowRoute, Today, for the quickest way"
	}
	return h.view
}

// handleToday reports on the list of today; POST changes one thing.
func (a *App) handleToday(w http.ResponseWriter, r *http.Request) {
	h := &a.quests
	if r.Method == http.MethodPost {
		var body struct {
			Do string `json:"do"`
			ID string `json:"id"`
			On bool   `json:"on"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.ID) > 200 {
			fail(w, 400, "the change could not be read")
			return
		}
		if body.Do == "read" {
			if a.cfg.Surgery == nil {
				fail(w, 501, "reading quests only works on Windows")
				return
			}
			see := a.seeQuests
			if !body.On {
				see = nil
			}
			if err := a.cfg.Surgery.SetQuests(see); err != nil {
				fail(w, 500, "quest reading could not start: "+err.Error())
				return
			}
		}
		st := a.st.Load()
		h.mu.Lock()
		h.roll(a.now())
		problem := ""
		switch at := slices.IndexFunc(h.board.Quests, func(q Quest) bool { return q.ID == body.ID }); body.Do {
		case "read":
			h.on, h.last, h.view = body.On, nil, SurgeryView{}
		case "tick":
			if len(h.board.Ticks) < 100 {
				h.board.Ticks[body.ID] = body.On
			}
		case "done":
			if at >= 0 {
				h.board.Quests[at].Done = body.On
			}
		case "remove":
			if at >= 0 {
				h.board.Quests = slices.Delete(h.board.Quests, at, at+1)
			}
		case "add":
			text := squash(body.ID)
			m := questAmount.FindStringSubmatch(text)
			switch {
			case m == nil || questInt(m[1]) < 1:
				problem = "start with how many, for example: 200 Dirt Seed"
			case !questStart.MatchString(text):
				name, ok := st.questItem(m[2], true)
				if !ok {
					problem = "no item is called " + strconv.Quote(m[2])
					break
				}
				text = "Deliver " + m[1] + " " + name
				fallthrough
			default:
				h.put([]Quest{st.newQuest(text, 0, questInt(m[1]), false)})
			}
		default:
			problem = "unknown change"
		}
		if problem == "" {
			a.save("quests.json", h.board)
		}
		h.mu.Unlock()
		if problem != "" {
			fail(w, 400, problem)
			return
		}
	}
	game := false
	if a.cfg.Surgery != nil {
		_, game, _, _ = a.cfg.Surgery.State()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.roll(a.now())
	_, next := gameDay(a.now())
	writeJSON(w, 200, map[string]any{"day": h.board.Day, "next": next, "quests": append([]Quest{}, h.board.Quests...),
		"ticks": h.board.Ticks, "reading": h.on, "game": game})
}

var worldName = regexp.MustCompile(`^[A-Z0-9]{1,24}$`)

// handleWorld shows the name of a world over the game, to type it there. The game's rules forbid macros, so
// the app only types it itself for players who chose that in the settings.
func (a *App) handleWorld(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"` // "" hides it
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || (body.Name != "" && !worldName.MatchString(body.Name)) {
		fail(w, 400, "this is not a world name")
		return
	}
	if a.cfg.Surgery == nil {
		fail(w, 501, "this only works on Windows")
		return
	}
	if body.Name != "" && a.currentSettings().AutoJoin {
		if err := a.cfg.Surgery.Join(body.Name); err != nil {
			fail(w, 409, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"joined": true})
		return
	}
	if err := a.cfg.Surgery.ShowWorld(body.Name); err != nil {
		fail(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
