package core

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

func petTestBook(t *testing.T) *PetBook {
	t.Helper()
	b, err := petLoad(os.DirFS("../data"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPetData(t *testing.T) {
	b := petTestBook(t)
	if len(b.Pets) < 150 {
		t.Fatalf("only %d pets", len(b.Pets))
	}
	elements := []string{"Air", "Earth", "Fire", "Water"}
	seen := map[string]bool{}
	for _, p := range b.Pets {
		if strings.TrimSpace(p.Name) == "" || seen[p.Name] {
			t.Errorf("bad or double name %q", p.Name)
		}
		seen[p.Name] = true
		if len(p.Abilities) == 0 || len(p.Elements) == 0 {
			t.Errorf("%s has no ability or element", p.Name)
		}
		for _, ab := range p.Abilities {
			if ab.Name == "" || ab.Effect == "" || !slices.Contains(elements, ab.Element) || ab.Cooldown < -1 || ab.Cooldown > 999 {
				t.Errorf("%s: bad ability %+v", p.Name, ab)
			}
		}
	}
	for _, e := range elements {
		if !slices.Contains(elements, b.Chart[e]) || b.Chart[e] == e {
			t.Errorf("chart for %s: %q", e, b.Chart[e])
		}
	}
}

func petNames(ps []PetData) []string {
	var n []string
	for _, p := range ps {
		n = append(n, p.Name)
	}
	return n
}

func TestPetSearch(t *testing.T) {
	pets := petTestBook(t).Pets
	first := func(q string) string {
		r := PetSearch(pets, q, 60)
		if len(r) == 0 {
			return ""
		}
		return r[0].Name
	}
	for q, want := range map[string]string{
		"chick leash":      "Chick Leash",
		"LEASH CHICK":      "Chick Leash", // any order, any case
		"chik leash":       "Chick Leash", // one typo
		"possession":       "Spiritual Resonator",
		"cosmic barrage":   "Cosmic Unicorn Bracelet",
		"cosmik barage":    "Cosmic Unicorn Bracelet",
		"zorbnik":          "Zorbnik Leash",
		"stun ray":         "Zorbnik Leash",
		"yeonnalligi":      "Yeonnalligi",
		"acrobatics":       "Butterfly Leash",
		"windspeed":        "Summer Kite",
		"hooti owl":        "Mid-Pacific Owl", // name parts
		"grey tyrannosaur": "Grey Pet Tyrannosaurus",
	} {
		if got := first(q); got != want {
			t.Errorf("%q: got %q, want %q", q, got, want)
		}
	}
	if n := len(PetSearch(pets, "", 1000)); n != len(pets) {
		t.Errorf("empty query gave %d of %d", n, len(pets))
	}
	if n := len(PetSearch(pets, "", 60)); n != 60 {
		t.Errorf("limit: %d", n)
	}
	for _, p := range PetSearch(pets, "water", 1000) {
		if !strings.Contains(strings.ToLower(strings.Join(p.Elements, " ")+p.Abilities[0].Effect+p.Name+p.Abilities[0].Name), "water") {
			t.Errorf("water search gave %s", p.Name)
		}
	}
	if r := PetSearch(pets, "stun earth", 1000); len(r) == 0 || r[0].Name != "Rhino Horn" {
		t.Errorf("stun earth gave %v", petNames(r))
	} else {
		for _, p := range r {
			if !slices.Contains(p.Elements, "Earth") {
				t.Errorf("stun earth gave %s %v", p.Name, p.Elements)
			}
		}
	}
	if r := PetSearch(pets, "qqqzzz", 60); len(r) != 0 {
		t.Errorf("nonsense found %v", petNames(r))
	}
}

func TestPetAPI(t *testing.T) {
	a, err := New(Config{DataFS: os.DirFS("../data"), UIFS: os.DirFS("../ui"), Offline: true, Surgery: &fakeTool{}, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Pets []struct {
			PetData
			Icon   string
			Worth  *float64
			Obtain string
		}
		Total int
		Chart map[string]string
	}
	get := func(q string) {
		w := httptest.NewRecorder()
		a.handlePets(w, httptest.NewRequest("GET", "/api/pets?q="+q, nil))
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		out.Pets = nil
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	get("")
	if len(out.Pets) != 60 || out.Total < 150 || out.Chart["Fire"] != "Earth" {
		t.Fatalf("all: %d of %d, chart %v", len(out.Pets), out.Total, out.Chart)
	}
	icons := 0
	for _, p := range out.Pets {
		if p.Icon != "" {
			icons++
		}
	}
	if icons < 40 {
		t.Errorf("only %d of 60 pets have an icon", icons)
	}
	get("chick+leash")
	if len(out.Pets) == 0 || out.Pets[0].Name != "Chick Leash" || out.Pets[0].Icon == "" {
		t.Errorf("chick leash: %+v", out.Pets)
	}
}
