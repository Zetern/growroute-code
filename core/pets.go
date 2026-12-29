package core

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// Battle pets: every pet that brings an ability to a Battle Leash, from the Growtopia Wiki (data/pets.json).
// The effects are short tags made from the wiki's descriptions.

// PetAbility is the one ability a pet gives to a battle pet.
type PetAbility struct {
	Name     string `json:"name"`
	Element  string `json:"element"`
	Cooldown int    `json:"cooldown"` // seconds; 0 for a passive or none listed, -1 unknown
	Effect   string `json:"effect"`
	Words    string `json:"words,omitempty"` // the name parts it gives to the battle pet, "prefix / suffix"
}

// PetData is one pet as stored in data/pets.json.
type PetData struct {
	Name      string       `json:"name"`
	Elements  []string     `json:"elements"`
	Abilities []PetAbility `json:"abilities"`
}

// PetBook is the whole of data/pets.json.
type PetBook struct {
	Source    string            `json:"source"`
	Chart     map[string]string `json:"chart"` // element -> the element it is strong against
	ChartNote string            `json:"chartNote"`
	Pets      []PetData         `json:"pets"`
}

func petLoad(fsys fs.FS) (*PetBook, error) {
	data, err := fs.ReadFile(fsys, "pets.json")
	if err != nil {
		return nil, err
	}
	var b PetBook
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

// petBooks holds one loader per App, so that apps with other data (as in tests) do not share it.
var petBooks sync.Map // *App -> func() (*PetBook, error)

// pets loads data/pets.json once.
func (a *App) pets() (*PetBook, error) {
	f, ok := petBooks.Load(a)
	if !ok {
		fsys := a.cfg.DataFS
		f, _ = petBooks.LoadOrStore(a, sync.OnceValues(func() (*PetBook, error) { return petLoad(fsys) }))
	}
	return f.(func() (*PetBook, error))()
}

const petLimit = 60

// petWords splits text into lower-case words of letters and digits.
func petWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
}

// petClose reports whether two words differ by at most one letter (changed, added or left out).
func petClose(a, b string) bool {
	if d := len(a) - len(b); d < -1 || d > 1 {
		return false
	}
	i, j, diff := 0, 0, 0
	for i < len(a) && j < len(b) {
		if a[i] == b[j] {
			i, j = i+1, j+1
			continue
		}
		if diff++; diff > 1 {
			return false
		}
		switch {
		case len(a) > len(b):
			i++
		case len(b) > len(a):
			j++
		default:
			i, j = i+1, j+1
		}
	}
	return diff+(len(a)-i)+(len(b)-j) <= 1
}

// petWordScore says how well one query word fits one word of a pet: 3 same, 2 start, 1 inside or one typo.
func petWordScore(q, w string) int {
	switch {
	case q == w:
		return 3
	case strings.HasPrefix(w, q):
		return 2
	case len(q) >= 3 && strings.Contains(w, q), len(q) >= 4 && petClose(q, w):
		return 1
	}
	return 0
}

// petScore is 0 if a query word is missing from the pet; words in the pet name count most.
func petScore(p *PetData, query []string) int {
	name := petWords(p.Name)
	var rest []string
	rest = append(rest, petWords(strings.Join(p.Elements, " "))...)
	for _, ab := range p.Abilities {
		rest = append(rest, petWords(ab.Name+" "+ab.Element+" "+ab.Effect+" "+ab.Words)...)
	}
	total := 0
	for _, q := range query {
		best := 0
		for _, w := range name {
			best = max(best, 3*petWordScore(q, w))
		}
		for _, w := range rest {
			best = max(best, petWordScore(q, w))
		}
		if best == 0 {
			return 0
		}
		total += best
	}
	// The whole query is a pet or ability name.
	whole := strings.Join(query, " ")
	if strings.Join(name, " ") == whole {
		total += 10
	}
	for _, ab := range p.Abilities {
		if strings.Join(petWords(ab.Name), " ") == whole {
			total += 10
		}
	}
	return total
}

// PetSearch returns the pets that fit the query, best first, at most limit. An empty query returns all in book order.
func PetSearch(pets []PetData, q string, limit int) []PetData {
	query := petWords(q)
	type hit struct {
		i, score int
	}
	var hits []hit
	for i := range pets {
		s := 1
		if len(query) > 0 {
			s = petScore(&pets[i], query)
		}
		if s > 0 {
			hits = append(hits, hit{i, s})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return b.score - a.score })
	out := []PetData{}
	for _, h := range hits {
		if len(out) == limit {
			break
		}
		out = append(out, pets[h.i])
	}
	return out
}

// handlePets answers GET /api/pets?q=TEXT with the pets that fit, their icons and prices, and the element chart.
func (a *App) handlePets(w http.ResponseWriter, r *http.Request) {
	book, err := a.pets()
	if err != nil {
		fail(w, 500, "the pet list could not be read")
		return
	}
	type line struct {
		PetData
		Icon   string   `json:"icon"`
		Worth  *float64 `json:"worth"` // in World Locks, if a price is known
		Rough  bool     `json:"rough"`
		Obtain string   `json:"obtain"` // how to get it, from the item list
	}
	st := a.st.Load()
	q := r.URL.Query().Get("q")
	found := PetSearch(book.Pets, q, petLimit)
	out := make([]line, 0, len(found))
	for _, p := range found {
		l := line{PetData: p}
		if st != nil {
			pr, icon := st.unit(p.Name)
			l.Icon = icon
			if pr != nil {
				l.Worth = ptr(round6(pr.Unit))
				l.Rough = pr.conf == confLow
			}
			if i, ok := st.find(p.Name); ok {
				l.Obtain = st.items[i].obtain
			}
		}
		out = append(out, l)
	}
	writeJSON(w, 200, map[string]any{"pets": out, "total": len(book.Pets), "chart": book.Chart,
		"chartNote": book.ChartNote, "source": book.Source})
}
