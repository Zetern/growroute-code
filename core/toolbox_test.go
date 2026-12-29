package core

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type toolboxAnswer struct {
	Timers []Timer
	Alerts []struct {
		Alert
		Now *float64
	}
	Own struct {
		Lines []WorthLine
		Total float64
		Days  []struct {
			Day string
			WL  float64
		}
	}
	Error string
}

func TestToolbox(t *testing.T) {
	dir := t.TempDir()
	book := &priceBook{Version: 1, FetchedAt: time.Now(), Pages: map[int][]PriceRow{1: {
		{Name: "Dirt", Unit: 0.01, Entries: 9, Accounts: 9, Window: "7 days", LastOffer: time.Now()},
		{Name: "Rainbow Wings", Unit: 500, Entries: 9, Accounts: 9, Window: "7 days", LastOffer: time.Now()},
	}}}
	if err := writeJSONFile(filepath.Join(dir, "prices.json"), book); err != nil {
		t.Fatal(err)
	}
	tool := &fakeTool{}
	open := func() *App {
		a, err := New(Config{DataFS: os.DirFS("../data"), UIFS: os.DirFS("../ui"), CacheDir: dir, Offline: true, Surgery: tool})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := open()
	now := time.Now()
	a.now = func() time.Time { return now }
	do := func(body string) (out toolboxAnswer) {
		req := httptest.NewRequest("POST", "http://127.0.0.1/api/tools", strings.NewReader(body))
		if body == "" {
			req = httptest.NewRequest("GET", "http://127.0.0.1/api/tools", nil)
		}
		req.Header.Set("X-Token", a.Token())
		rec := httptest.NewRecorder()
		a.Handler().ServeHTTP(rec, req)
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err, rec.Body)
		}
		return out
	}

	got := do(`{"do":"trees","name":"dirt"}`)
	if len(got.Timers) != 1 || got.Timers[0].Label != "Dirt trees" || got.Timers[0].Again <= 0 {
		t.Fatalf("%+v", got)
	}
	do(`{"do":"provider","name":"Cow"}`)
	do(`{"do":"timer","name":"Tea","minutes":1440}`)
	for _, bad := range []string{`{"do":"trees","name":"no such thing"}`, `{"do":"timer","minutes":0}`, `{"do":"alert","name":"Dirt","wl":0}`, `{"do":"own","name":"Dirt","qty":-4}`, `{"do":"x"}`} {
		if do(bad).Error == "" {
			t.Errorf("%s was accepted", bad)
		}
	}
	// The trees ring once, also after a restart.
	now = now.Add(time.Duration(got.Timers[0].Again+1) * time.Second)
	a.checkToolbox()
	a.checkToolbox()
	if len(tool.notices) != 1 || tool.notices[0] != "t1 READY" || a.status().Ready != 1 {
		t.Fatalf("%v ready %d", tool.notices, a.status().Ready)
	}
	a = open()
	a.now = func() time.Time { return now }
	a.checkToolbox()
	if got = do(""); len(got.Timers) != 3 || len(tool.notices) != 1 {
		t.Fatalf("after a restart: %+v %v", got.Timers, tool.notices)
	}
	do(`{"do":"again","id":1}`)
	if a.status().Ready != 0 {
		t.Error("still ready after starting again")
	}
	do(`{"do":"untimer","id":1}`)

	// Alerts ring when the price is right, not before, and again only after it was wrong.
	tool.notices = nil
	do(`{"do":"alert","name":"Rainbow Wings","below":true,"wl":400}`)
	if len(tool.notices) != 0 {
		t.Fatal(tool.notices)
	}
	got = do(`{"do":"alert","name":"Rainbow Wings","below":false,"wl":500}`)
	if len(tool.notices) != 1 || !got.Alerts[1].Told || got.Alerts[0].Told || *got.Alerts[0].Now != 500 {
		t.Fatalf("%v %+v", tool.notices, got.Alerts)
	}

	do(`{"do":"own","name":"rainbow wings","qty":2}`)
	do(`{"do":"own","name":"Dirt","qty":100}`)
	if got = do(`{"do":"own","name":"Rainbow Wings","qty":3}`); got.Own.Total != 1501 || len(got.Own.Lines) != 2 || got.Own.Days[0].WL != 1501 {
		t.Errorf("%+v", got.Own)
	}
	if got = do(`{"do":"own","name":"Dirt","qty":0}`); len(got.Own.Lines) != 1 {
		t.Errorf("%+v", got.Own)
	}
}

func TestProfits(t *testing.T) {
	now := time.Now()
	data, err := loadBundle(os.DirFS("../data"))
	if err != nil {
		t.Fatal(err)
	}
	row := func(name string, unit float64, accounts int) PriceRow {
		return PriceRow{Name: name, Unit: unit, Entries: 9, Accounts: accounts, Window: "7 days", LastOffer: now}
	}
	st := buildState(sources{bundle: data, now: now, book: &priceBook{Version: 1, Pages: map[int][]PriceRow{1: {
		row("Red Glass Block Seed", 0.5, 9), row("Blue Glass Block Seed", 0.5, 9), row("3D Glasses", 10, 30),
		row("Plumbing Seed", 0.5, 9), row("Cactus Seed", 0.5, 9), row("Acid", 10, 30), row("Lava", 10, 3),
	}}}})
	got := st.profits(4, 100, 0, 0)
	if len(got) != 1 || got[0].Name != "Acid" || got[0].Cost != 100 || got[0].Income != 2000 || got[0].Profit != 1900 {
		t.Fatalf("%+v", got)
	}
	if got = st.profits(4, 100, 50, 0); len(got) != 0 {
		t.Errorf("over the budget: %+v", got)
	}
}

func TestCrystals(t *testing.T) {
	data, _ := loadBundle(os.DirFS("../data"))
	st := buildState(sources{bundle: data, now: time.Now()})
	seen := map[[5]int64]string{}
	for _, c := range crystalRecipes {
		sum := int64(0)
		for _, n := range c.need {
			sum += n
		}
		if _, ok := st.find(c.name); !ok || sum != 5 || seen[c.need] != "" {
			t.Errorf("%s: known %v, %d crystals, same as %q", c.name, ok, sum, seen[c.need])
		}
		seen[c.need] = c.name
	}
	for _, p := range providers {
		if _, ok := st.find(p.name); !ok {
			t.Errorf("%s is not an item", p.name)
		}
	}
}
