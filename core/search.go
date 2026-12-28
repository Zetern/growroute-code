package core

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"
)

type searchEntry struct {
	item     int
	kind     kind
	key      string // looseKey of the full name
	words    []string
	listings int
}

// SearchHit is one search result.
type SearchHit struct {
	Name      string   `json:"name"`
	Base      string   `json:"base"`
	Kind      string   `json:"kind"`
	Icon      string   `json:"icon"`
	UnitWL    *float64 `json:"unit_wl"`
	PriceText string   `json:"price_text"`
	HasRecipe bool     `json:"has_recipe"`
}

// buildSearch lists every item, and every seed that is sold or can be spliced.
func (s *state) buildSearch() {
	for i := range s.items {
		for _, k := range [2]kind{kindItem, kindSeed} {
			p := s.prices[i][k]
			if k == kindSeed && p == nil && (len(s.recipes[i]) == 0 || !s.items[i].breakable()) {
				continue
			}
			e := searchEntry{item: i, kind: k, key: looseKey(s.fullName(i, k))}
			e.words = strings.Fields(e.key)
			if p != nil {
				e.listings = p.Listings
			}
			s.search = append(s.search, e)
		}
	}
	slices.SortStableFunc(s.search, func(a, b searchEntry) int {
		return cmp.Or(cmp.Compare(b.listings, a.listings), cmp.Compare(len(a.key), len(b.key)), cmp.Compare(a.key, b.key))
	})
}

const (
	rankExact = iota
	rankPrefix
	rankWordPrefix
	rankSubstring
	rankFuzzy
	rankNone
)

func rankEntry(e *searchEntry, q string, words []string) int {
	switch {
	case e.key == q:
		return rankExact
	case strings.HasPrefix(e.key, q):
		return rankPrefix
	case strings.Contains(e.key, " "+q):
		return rankWordPrefix
	}
	all := len(words) > 1
	for _, w := range words {
		if !slices.ContainsFunc(e.words, func(x string) bool { return strings.HasPrefix(x, w) }) {
			all = false
			break
		}
	}
	if all {
		return rankWordPrefix
	}
	if strings.Contains(e.key, q) || strings.Contains(strings.ReplaceAll(e.key, " ", ""), strings.ReplaceAll(q, " ", "")) {
		return rankSubstring
	}
	return rankNone
}

// Search ranks by how well the name matches, then by popularity.
func (s *state) Search(query string, limit int) []SearchHit {
	hits := []SearchHit{}
	q := looseKey(query)
	raw := exactKey(query)
	words := strings.Fields(q)
	var ranked [rankNone][]*searchEntry
	found := 0
	for n := range s.search {
		e := &s.search[n]
		rank := rankExact
		if q != "" {
			rank = rankEntry(e, q, words)
		} else if raw != "" && !strings.Contains(exactKey(s.items[e.item].name), raw) {
			rank = rankNone
		}
		if rank < rankNone {
			ranked[rank] = append(ranked[rank], e)
			found++
		}
	}
	if n := utf8.RuneCountInString(q); n >= 4 && found < limit {
		allowed := 1
		if n >= 7 {
			allowed = 2
		}
		type near struct {
			e *searchEntry
			d int
		}
		var close []near
		qr := []rune(q)
		for i := range s.search {
			e := &s.search[i]
			if rankEntry(e, q, words) != rankNone {
				continue
			}
			if d := typoDistance(qr, e, allowed); d <= allowed {
				close = append(close, near{e, d})
			}
		}
		slices.SortStableFunc(close, func(a, b near) int { return cmp.Compare(a.d, b.d) })
		for _, c := range close {
			ranked[rankFuzzy] = append(ranked[rankFuzzy], c.e)
		}
	}
	for _, group := range ranked {
		for _, e := range group {
			if len(hits) >= limit {
				return hits
			}
			h := SearchHit{Name: s.fullName(e.item, e.kind), Base: s.items[e.item].name, Kind: e.kind.String(),
				Icon: s.icon(e.item, e.kind), HasRecipe: len(s.recipes[e.item]) > 0}
			if p := s.prices[e.item][e.kind]; p != nil {
				h.UnitWL, h.PriceText = ptr(round6(p.Unit)), priceText(p.Unit)
			}
			hits = append(hits, h)
		}
	}
	return hits
}

// typoDistance compares the query with the start of the name and with the start of every later word.
func typoDistance(q []rune, e *searchEntry, allowed int) int {
	best := allowed + 1
	key := []rune(e.key)
	for start := 0; start < len(key); start++ {
		if start > 0 && key[start-1] != ' ' {
			continue
		}
		best = min(best, prefixDistance(q, key[start:], best))
		if best == 0 {
			break
		}
	}
	return best
}

// prefixDistance is the edit distance (with swaps) between q and the best prefix of s that ends at a
// word end or in the middle of a word; results of limit or more are not exact.
func prefixDistance(q, s []rune, limit int) int {
	if len(s) > len(q)+limit {
		s = s[:len(q)+limit]
	}
	if len(q)-len(s) >= limit {
		return limit
	}
	var rows [3][64]int
	if len(s) >= 64 {
		s = s[:63]
	}
	prev2, prev, cur := rows[0][:], rows[1][:], rows[2][:]
	for j := 0; j <= len(s); j++ {
		prev[j] = j
	}
	for i := 1; i <= len(q); i++ {
		cur[0] = i
		low := i
		for j := 1; j <= len(s); j++ {
			c := 1
			if q[i-1] == s[j-1] {
				c = 0
			}
			v := min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
			if i > 1 && j > 1 && q[i-1] == s[j-2] && q[i-2] == s[j-1] {
				v = min(v, prev2[j-2]+1)
			}
			cur[j] = v
			low = min(low, v)
		}
		if low >= limit {
			return limit
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return min(limit, slices.Min(prev[:len(s)+1]))
}
