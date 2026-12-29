package core

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestReadQuests(t *testing.T) {
	st := realState(t)
	for text, want := range map[string]string{
		"Bi-Weekly Quest Smash 1000 blocks (0/1000) Trap 1001bs. of sea life in Lobster Traps (O/100) Earn 3 Growtokens (3/3) 300 Grow Pass Points": "Smash 1000 blocks 0/1000 farming|Trap 100lbs. of sea life in Lobster Traps 0/100 lobster|Earn 3 Growtokens 3/3 growtokens done",
		"Deliver 20 Pinball Bumpers (5/20)":                                "Deliver 20 Pinball Bumpers 5/20 [Pinball Bumper]",
		"Deliver 20 Pinbal1 Bumper (5/20)":                                 "Deliver 20 Pinbal1 Bumper 5/20 [Pinball Bumper]",
		"Deliver 5,000 gems (1,250/5,000)":                                 "Deliver 5,000 gems 1250/5000 gems",
		"Defeat 5 players in a Game (l/5)":                                 "Defeat 5 players in a Game 1/5 pvp",
		"Harvest 30 providers (0/30)":                                      "Harvest 30 providers 0/30 providers",
		"Survive WolfWorld 2 times (0/2)":                                  "Survive WolfWorld 2 times 0/2 wolfworld",
		"Selling (1/2) Mint Julep 99 Dirt":                                 "",
		"Crazy Jim's Quest Emporium Daily Quest Goals Epic Quests 29 Dirt": "",
		"And today, what I want is this: 23 Checkpoint and 200 Cave Platform Seeds. You get a Growtoken": "Deliver 23 Checkpoint 0/23 [Checkpoint] daily|Deliver 200 Cave Platform Seed 0/200 [Cave Platform Seed] daily",
	} {
		var got []string
		for _, q := range st.readQuests(text) {
			s := q.Text + " " + number(float64(q.Have)) + "/" + number(float64(q.Need))
			s = strings.ReplaceAll(s, " "+number(float64(q.Have))+"/", " "+strings.ReplaceAll(number(float64(q.Have)), ",", "")+"/")
			s = strings.TrimSuffix(s, number(float64(q.Need))) + strings.ReplaceAll(number(float64(q.Need)), ",", "")
			if q.Guide != "" {
				s += " " + q.Guide
			}
			if q.Item != "" {
				s += " [" + q.Item + "]"
			}
			if q.Done {
				s += " done"
			}
			if q.Daily {
				s += " daily"
			}
			got = append(got, s)
		}
		if g := strings.Join(got, "|"); g != want {
			t.Errorf("%s\n got %s\nwant %s", text, g, want)
		}
	}
}

// Every link in the guides must open an item, and every guide a quest names must exist.
func TestGuides(t *testing.T) {
	st := realState(t)
	raw, err := fs.ReadFile(os.DirFS("../ui"), "guides.json")
	if err != nil {
		t.Fatal(err)
	}
	var guides []struct{ ID, Title string }
	if err := json.Unmarshal(raw, &guides); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{"": true}
	for _, g := range guides {
		if ids[g.ID] {
			t.Error("twice:", g.ID)
		}
		ids[g.ID] = true
	}
	for _, r := range questRules {
		if !ids[r.guide] {
			t.Errorf("no guide %q", r.guide)
		}
	}
	for _, m := range regexp.MustCompile(`\[\[(.*?)\]\]`).FindAllStringSubmatch(string(raw), -1) {
		if _, _, ok := st.resolve(m[1]); !ok {
			t.Errorf("no item %q", m[1])
		}
	}
}

type fakeTool struct {
	fights  bool
	joined  string
	auto    []AutoHelper
	sound   bool
	open    bool
	big     bool
	notices []string
	see     func(string) SurgeryView
	world   string
}

func (f *fakeTool) Set(bool, string) error { return nil }
func (f *fakeTool) State() (bool, bool, string, SurgeryView) {
	return false, true, "top-left", SurgeryView{}
}
func (f *fakeTool) SetQuests(see func(string) SurgeryView) error     { f.see = see; return nil }
func (f *fakeTool) Notice(id string, v SurgeryView)                  { f.notices = append(f.notices, id+" "+v.Label) }
func (f *fakeTool) SetHelp(id string, h Helper, corner string) error { f.fights = h != nil; return nil }
func (f *fakeTool) SetAuto(list []AutoHelper, answer func(id, choice string)) error {
	f.auto = list
	return nil
}
func (f *fakeTool) AutoState() map[string]string    { return nil }
func (f *fakeTool) GameOpen() bool                  { return f.open }
func (f *fakeTool) SetStyle(sound, big bool)        { f.sound, f.big = sound, big }
func (f *fakeTool) Join(name string) error          { f.joined = name; return nil }
func (f *fakeTool) Help(string) (bool, SurgeryView) { return f.fights, SurgeryView{} }
func (f *fakeTool) ShowWorld(name string) error     { f.world = name; return nil }

func TestToday(t *testing.T) {
	tool := &fakeTool{}
	dir := t.TempDir()
	cfg := Config{DataFS: os.DirFS("../data"), UIFS: os.DirFS("../ui"), Offline: true, Surgery: tool, CacheDir: dir}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 29, 4, 30, 0, 0, time.UTC) // 23:30 on the 28th in New York
	a.now = func() time.Time { return now }
	post := func(path, body string) (int, map[string]any) {
		return callAPI(t, a, "POST", path, body)
	}
	if code, _ := post("/api/today", `{"do":"read","on":true}`); code != 200 || tool.see == nil {
		t.Fatal("reading did not start", code)
	}
	const screen = "Smash 1000 blocks (0/1000) Earn 3 Growtokens (3/3)"
	if tool.see(screen).Found {
		t.Error("shown after one look")
	}
	if v := tool.see(screen); !v.Found || v.Advice.Tool != "1 quest to do" {
		t.Errorf("%+v", v)
	}
	now = now.Add(time.Second)
	if !tool.see("").Found {
		t.Error("one missed look hides the box")
	}
	now = now.Add(5 * time.Second)
	if tool.see("").Found {
		t.Error("the box stays")
	}
	if code, out := post("/api/today", `{"do":"add","id":"200 cave platform seeds"}`); code != 200 || len(out["quests"].([]any)) != 3 {
		t.Error(code, out)
	}
	if code, _ := post("/api/today", `{"do":"add","id":"20 nosuchthing"}`); code != 400 {
		t.Error("unknown item accepted")
	}
	_, out := post("/api/today", `{"do":"tick","id":"daily","on":true}`)
	if out["day"] != "2026-12-28" || out["ticks"].(map[string]any)["daily"] != true {
		t.Error(out)
	}
	b, err := New(cfg) // a restart keeps the list
	if err != nil {
		t.Fatal(err)
	}
	b.now = func() time.Time { return now.Add(time.Hour) } // past midnight: ticks and finished quests go
	_, out = callAPI(t, b, "GET", "/api/today", "")
	if out["day"] != "2026-12-29" || len(out["quests"].([]any)) != 2 || len(out["ticks"].(map[string]any)) != 0 {
		t.Error(out)
	}
	if code, _ := post("/api/world", `{"name":"BUYDIRT1"}`); code != 200 || tool.world != "BUYDIRT1" {
		t.Error("world not shown", code)
	}
	if code, _ := post("/api/world", `{"name":"no spaces"}`); code != http.StatusBadRequest {
		t.Error("bad world name accepted")
	}
	if tool.joined != "" {
		t.Error("typed into the game without being asked to")
	}
	a.mu.Lock()
	a.settings.AutoJoin = true
	a.mu.Unlock()
	if code, out := post("/api/world", `{"name":"BUYDIRT2"}`); code != 200 || out["joined"] != true || tool.joined != "BUYDIRT2" || tool.world != "BUYDIRT1" {
		t.Error("did not join", code, out, tool.joined, tool.world)
	}
	if code, _ := post("/api/world", `{"name":"no spaces"}`); code != http.StatusBadRequest || tool.joined != "BUYDIRT2" {
		t.Error("bad world name typed into the game")
	}
}

func callAPI(t *testing.T, a *App, method, path, body string) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
	r.Header.Set("X-Token", a.Token())
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return w.Code, out
}
