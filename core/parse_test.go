package core

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("../fixtures/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestParsePrice(t *testing.T) {
	for _, c := range []struct {
		primary   string
		secondary []string
		want      float64
	}{
		{"27.5 WL", nil, 27.5},
		{"2/WL", nil, 0.5},
		{"≈18.4/WL", nil, 1 / 18.4},
		{"≈130 WL", nil, 130},
		{"29 DL", []string{"2,900 WL / item"}, 2900},
		{"≈16.3 DL", []string{"1,625 WL / item"}, 1625},
		{"380 DL", []string{"3 BGL + 80 DL", "38,000 WL / item"}, 38000},
		{"20 BGL", []string{"2,000 DL", "200,000 WL / item"}, 200000},
		{"29 DL", nil, 2900},
		{"3 BGL + 80 DL", nil, 38000},
		{"1,234 WL", nil, 1234},
		{"4/DL", nil, 25},
		{"", nil, 0}, {"—", nil, 0}, {"0 WL", nil, 0}, {"0/WL", nil, 0}, {"5 coins", nil, 0}, {"WL", nil, 0},
	} {
		got, ok := parsePrice(c.primary, c.secondary)
		if ok != (c.want > 0) || math.Abs(got-c.want) > 1e-9 {
			t.Errorf("parsePrice(%q, %q) = %v, %v; want %v", c.primary, c.secondary, got, ok, c.want)
		}
	}
}

func TestPriceText(t *testing.T) {
	for in, want := range map[float64]string{0.125: "8/WL", 1 / 18.4: "18.4/WL", 1: "1 WL", 27.5: "27.5 WL", 100: "1 DL", 3250: "32.5 DL", 38000: "3.8 BGL", 1e8: "10,000 BGL"} {
		if got := priceText(in); got != want {
			t.Errorf("priceText(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestParsePricePage(t *testing.T) {
	rows, total, err := parsePricePage(strings.NewReader(fixture(t, "tradetopia_rows.html")))
	if err != nil || total != 70 || len(rows) != 9 {
		t.Fatalf("%d rows, %d pages, %v", len(rows), total, err)
	}
	want := PriceRow{"Acid Seed", "acid-seed", 2453, 0.5, 46, 46, "7 days", time.Date(2026, 12, 27, 22, 42, 31, 0, time.UTC)}
	if rows[1] != want {
		t.Errorf("got %+v, want %+v", rows[1], want)
	}
	if r := rows[2]; r.Window != "all history" || r.Accounts != 3 || r.Unit != 1 {
		t.Errorf("jeans: %+v", r)
	}
	if r := rows[3]; r.Name != "Adventure's End" || r.Entries != 31 || r.Accounts != 36 {
		t.Errorf("adventure: %+v", r)
	}
	if r := rows[4]; r.Window != "30 days" {
		t.Errorf("barrier: %+v", r)
	}
	for i, unit := range map[int]float64{5: 1625, 6: 38000, 7: 200000, 8: 130} {
		if rows[i].Unit != unit {
			t.Errorf("%s: %v, want %v", rows[i].Name, rows[i].Unit, unit)
		}
	}
}

func TestConfidence(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		window   string
		accounts int
		days     int
		want     string
	}{
		{"7 days", 8, 1, "high"}, {"7 days", 7, 1, "medium"}, {"30 days", 5, 9, "medium"},
		{"30 days", 4, 9, "low"}, {"all history", 99, 9, "low"}, {"7 days", 99, 31, "low"},
	} {
		r := PriceRow{Window: c.window, Accounts: c.accounts, LastOffer: now.AddDate(0, 0, -c.days)}
		if got := confName(confidence(&r, now)); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

func TestParseGuide(t *testing.T) {
	rows, err := parseGuidePage(strings.NewReader(fixture(t, "wiki_recipe_guide.html")))
	if err != nil {
		t.Fatal(err)
	}
	want := []GuideRow{
		{Name: "Cave Background", ID: 14, Obtain: "In a newly-created world."},
		{Name: "Boulder", ID: 944, Obtain: "In a Desert-blasted world."},
		{Name: "Afro", ID: 72, A: "Bush", B: "Black Block"},
		{Name: "Pastel Bricks", ID: 1000, A: "Magic Egg", B: "Bricks"},
		{Name: "Ice Sculptures", ID: 1001, A: "Ice", B: "Glass Block", Note: "Requires Growch heart size 6."},
		{Name: "Clapboard", ID: 1002, A: "Traffic Barricade", B: "Checker Wallpaper"},
		{Name: "Barky's Mask", ID: 1003, A: "Barrel", B: "Painting: Yerfdog"},
	}
	if len(rows) != len(want) {
		t.Fatalf("%d rows: %+v", len(rows), rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d: %+v, want %+v", i, rows[i], want[i])
		}
	}
}

// fixtureArticles splits the wiki fixture into its articles.
func fixtureArticles(t *testing.T) map[string]*Article {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(fixture(t, "wiki_boxes.html")))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*Article{}
	walk(doc, func(n *html.Node) bool {
		if n.Type == html.ElementNode && attr(n, "data-article") != "" {
			out[attr(n, "data-article")] = parseArticleNode(n)
			return false
		}
		return true
	})
	return out
}

func TestParseArticles(t *testing.T) {
	arts := fixtureArticles(t)
	if len(arts) != 5 {
		t.Fatalf("%d articles", len(arts))
	}
	acid := arts["Acid"]
	if acid.ID != 726 || acid.Rarity != 35 || acid.GrowSeconds != 43925 {
		t.Errorf("acid: %+v", acid)
	}
	if b := acid.Boxes[0]; len(acid.Boxes) != 1 || b.Type != "Splicing" || b.A != "Cactus" || b.B != "Plumbing" || !b.AIsSeed || !b.BIsSeed || b.AID != 331 || b.BID != 439 || b.Condition != "" {
		t.Errorf("acid box: %+v", b)
	}
	grid := arts["Laser Grid"].Boxes
	if len(grid) != 1 || grid[0].Type != "Combination" || grid[0].Yields != 1 || len(grid[0].Combine) != 3 ||
		grid[0].Combine[0] != (Ingredient{"Cyclopean Visor", 10}) || grid[0].Combine[2] != (Ingredient{"Portcullis", 1}) {
		t.Errorf("grid: %+v", grid)
	}
	lock := arts["World Lock"].Boxes
	if len(lock) != 1 || lock[0].Type != "Growtopia Store" || lock[0].Gems != 2000 || lock[0].Yields != 1 || strings.Contains(lock[0].Text, "description") {
		t.Errorf("lock: %+v", lock)
	}
	slime := arts["Burnt Slime"].Boxes
	if len(slime) != 1 || slime[0].Type != "Splicing" || slime[0].Condition != "During Mutant Kitchen" || slime[0].A != "Acid" || slime[0].B != "Ruined Sign" {
		t.Errorf("slime: %+v", slime)
	}
	fist := arts["Rayman's Fist"].Boxes
	if len(fist) != 1 || !fist[0].unavailable() || fist[0].Gems != 200000 || fist[0].Type != "Growtopia Store" {
		t.Errorf("fist: %+v", fist)
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{"Acid-Washed  Skinny Jeans": "acid washed skinny jeans", "Adventure’s End": "adventures end", "Painting: Yerfdog": "painting yerfdog", "Café!": "cafe", "???": ""} {
		if got := looseKey(in); got != want {
			t.Errorf("looseKey(%q) = %q", in, got)
		}
	}
	if got := wikiPath("Rayman's Fist"); got != "/w/Rayman's_Fist" {
		t.Error(got)
	}
	if got := wikiPath("What? 50% / A"); got != "/w/What%3F_50%25_/_A" {
		t.Error(got)
	}
}
