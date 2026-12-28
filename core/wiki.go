package core

import (
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const (
	guideEvery = 24 * time.Hour
	articleTTL = 7 * 24 * time.Hour
)

var guidePages = []string{"Guide:Splice/Recipe_T1", "Guide:Splice/Recipe_T6", "Guide:Splice/Recipe_T11"}

var (
	reSprite = regexp.MustCompile(`/sprites/(\d+)\.png`)
	reRarity = regexp.MustCompile(`\(Rarity:\s*(\d+)\)`)
	reTimes  = regexp.MustCompile(`[×x]\s*([\d,]+)`)
	reYield  = regexp.MustCompile(`(?i)\b(?:yield|give)s?\s+([\d,]+)\s+items?`)
	reTimer  = regexp.MustCompile(`(\d+)\s*([dhms])`)
	reNumber = regexp.MustCompile(`[\d,]*\d`)
)

// GuideRow is one line of a wiki recipe page: a recipe (A and B set) or an "obtain" text.
type GuideRow struct {
	Name   string `json:"name"`
	ID     int    `json:"id,omitempty"`
	A      string `json:"a,omitempty"`
	B      string `json:"b,omitempty"`
	Note   string `json:"note,omitempty"`
	Obtain string `json:"obtain,omitempty"`
}

func isMagicEgg(name string) bool { return looseKey(name) == "magic egg" }

// anchorName gives the page name an anchor points at; the title is more reliable than the text.
func anchorName(a *html.Node) string {
	t := squash(attr(a, "title"))
	t = strings.TrimSuffix(t, " (page does not exist)")
	if t == "" {
		t = textOf(a, nil)
	}
	return t
}

func spriteID(n *html.Node) int {
	if !isTag(n, "img") {
		return 0
	}
	if m := reSprite.FindStringSubmatch(attr(n, "src")); m != nil {
		id, _ := strconv.Atoi(m[1])
		return id
	}
	return 0
}

func parseGuidePage(r io.Reader) ([]GuideRow, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, err
	}
	var out []GuideRow
	walk(doc, func(n *html.Node) bool {
		if !isTag(n, "tr") {
			return true
		}
		var cells []*html.Node
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if isTag(c, "td") {
				cells = append(cells, c)
			}
		}
		if len(cells) < 2 {
			return true
		}
		if row, ok := parseGuideRow(cells[0], cells[1]); ok {
			out = append(out, row)
		}
		return true
	})
	return out, nil
}

func parseGuideRow(left, right *html.Node) (GuideRow, bool) {
	var row GuideRow
	walk(left, func(n *html.Node) bool {
		if row.ID == 0 {
			row.ID = spriteID(n)
		}
		if row.Name == "" && isTag(n, "a") && textOf(n, nil) != "" {
			row.Name = anchorName(n)
		}
		return true
	})
	if row.Name == "" {
		return row, false
	}
	text := textOf(right, nil)
	if !strings.HasPrefix(strings.ToLower(text), "splicing") {
		row.Obtain = text
		return row, text != ""
	}
	recipe, note, _ := strings.Cut(text, "→")
	row.Note = strings.TrimSpace(note)
	// Anchors before the arrow are the two ingredients.
	var names []string
	afterArrow := false
	walk(right, func(n *html.Node) bool {
		if n.Type == html.TextNode && strings.Contains(n.Data, "→") {
			afterArrow = true
		}
		if isTag(n, "a") && !afterArrow && textOf(n, nil) != "" {
			names = append(names, anchorName(n))
			return false
		}
		return true
	})
	if len(names) < 2 {
		// An ingredient without a link: fall back on the words.
		names = nil
		for _, part := range strings.SplitN(strings.TrimRight(strings.TrimSpace(recipe[len("splicing"):]), ". "), "+", 2) {
			part = strings.TrimSpace(part)
			part = strings.TrimSpace(strings.TrimSuffix(part, "Seed"))
			if part != "" {
				names = append(names, part)
			}
		}
		if len(names) < 2 {
			return row, false
		}
	}
	row.A, row.B = names[0], names[1]
	return row, true
}

// Ingredient is one part of a Chemical Combiner recipe.
type Ingredient struct {
	Name string `json:"name"`
	Qty  int    `json:"qty"`
}

// RecipeBox is one coloured box of a wiki article.
type RecipeBox struct {
	Type      string       `json:"type"`
	Text      string       `json:"text"`
	Condition string       `json:"condition,omitempty"`
	Gems      int          `json:"gems,omitempty"`
	Combine   []Ingredient `json:"combine,omitempty"`
	Yields    int          `json:"yields,omitempty"`
	A         string       `json:"a,omitempty"`
	B         string       `json:"b,omitempty"`
	AIsSeed   bool         `json:"a_is_seed,omitempty"`
	BIsSeed   bool         `json:"b_is_seed,omitempty"`
	AID       int          `json:"a_id,omitempty"`
	BID       int          `json:"b_id,omitempty"`
}

func (b *RecipeBox) unavailable() bool {
	return strings.Contains(strings.ToLower(b.Condition), "no longer available")
}

// Article is what we keep of a wiki article.
type Article struct {
	Name        string      `json:"name"`
	FetchedAt   time.Time   `json:"fetched_at"`
	ID          int         `json:"id,omitempty"`
	Rarity      int         `json:"rarity,omitempty"`
	GrowSeconds int64       `json:"grow_seconds,omitempty"`
	Boxes       []RecipeBox `json:"boxes"`
}

func parseArticle(r io.Reader) (*Article, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, err
	}
	return parseArticleNode(doc), nil
}

func isBox(n *html.Node) bool { return hasClass(n, "recipebox") }

func parseArticleNode(root *html.Node) *Article {
	art := &Article{Boxes: []RecipeBox{}}
	if info := findClass(root, "gtw-item-infobox"); info != nil {
		walk(info, func(n *html.Node) bool {
			if art.ID == 0 {
				art.ID = spriteID(n)
			}
			return true
		})
		if m := reRarity.FindStringSubmatch(textOf(info, nil)); m != nil {
			art.Rarity = parseInt(m[1])
		}
		if t := findClass(info, "timer"); t != nil {
			unit := map[string]int64{"d": 86400, "h": 3600, "m": 60, "s": 1}
			for _, m := range reTimer.FindAllStringSubmatch(textOf(t, nil), -1) {
				art.GrowSeconds += int64(parseInt(m[1])) * unit[m[2]]
			}
		}
	}
	walk(root, func(n *html.Node) bool {
		if isBox(n) {
			parseBox(n, nil, art)
			return false
		}
		return true
	})
	return art
}

func parseBox(box *html.Node, conditions []string, art *Article) {
	var inner []*html.Node
	for c := box.FirstChild; c != nil; c = c.NextSibling {
		walk(c, func(n *html.Node) bool {
			if isBox(n) {
				inner = append(inner, n)
				return false
			}
			return true
		})
	}
	head := findFirst(box, func(n *html.Node) bool { return isTag(n, "th") })
	title := textOf(head, isBox)
	kind := strings.ToLower(title)
	known := kind == "splicing" || kind == "combination" || kind == "growtopia store"
	if len(inner) == 0 || known {
		art.Boxes = append(art.Boxes, readBox(box, head, title, strings.Join(conditions, "; ")))
	}
	if len(inner) > 0 {
		next := conditions
		if title != "" && !known {
			next = append(append([]string{}, conditions...), title)
		}
		for _, b := range inner {
			parseBox(b, next, art)
		}
	}
}

func readBox(box, head *html.Node, title, condition string) RecipeBox {
	skip := func(n *html.Node) bool { return n == head || isBox(n) || hasClass(n, "desc") }
	out := RecipeBox{Type: title, Condition: condition, Text: strings.ReplaceAll(textOf(box, skip), " .", ".")}
	switch strings.ToLower(title) {
	case "splicing":
		type part struct {
			name string
			id   int
		}
		var parts []part
		sprite := 0
		walk(box, func(n *html.Node) bool {
			if n != box && skip(n) {
				return false
			}
			if id := spriteID(n); id != 0 {
				sprite = id
			}
			if isTag(n, "a") && !strings.Contains(attr(n, "href"), "Guide:") && textOf(n, nil) != "" {
				parts = append(parts, part{anchorName(n), sprite})
				sprite = 0
			}
			return true
		})
		if len(parts) >= 2 {
			a, b := parts[0], parts[1]
			out.A, out.B, out.AID, out.BID = a.name, b.name, a.id, b.id
			// Seeds have odd sprite numbers; an even one means the item itself goes in.
			seed := func(p part) bool { return !isMagicEgg(p.name) && (p.id == 0 || p.id%2 == 1) }
			out.AIsSeed, out.BIsSeed = seed(a), seed(b)
			out.Text = "Splice " + fullName(a.name, out.AIsSeed) + " + " + fullName(b.name, out.BIsSeed) + "."
		}
	case "combination":
		walk(box, func(n *html.Node) bool {
			if n != box && skip(n) {
				return false
			}
			if !isTag(n, "td") {
				return true
			}
			link := findFirst(n, func(x *html.Node) bool {
				return isTag(x, "a") && !strings.Contains(attr(x, "href"), "Guide:") && textOf(x, nil) != ""
			})
			m := reTimes.FindStringSubmatch(textOf(findFirst(n, func(x *html.Node) bool { return isTag(x, "b") }), nil))
			if link != nil && m != nil {
				out.Combine = append(out.Combine, Ingredient{anchorName(link), max(parseInt(m[1]), 1)})
			}
			return true
		})
	case "growtopia store":
		walk(box, func(n *html.Node) bool {
			if n != box && skip(n) {
				return false
			}
			if out.Gems == 0 && isTag(n, "b") {
				gem := findFirst(n, func(x *html.Node) bool { return spriteID(x) == 112 })
				if m := reNumber.FindString(textOf(n, nil)); gem != nil && m != "" {
					out.Gems = parseInt(m)
				}
			}
			return true
		})
	}
	if m := reYield.FindStringSubmatch(out.Text); m != nil {
		out.Yields = parseInt(m[1])
	}
	return out
}

func fullName(base string, seed bool) string {
	if seed {
		return base + " Seed"
	}
	return base
}

// wikiPath is the article path for an item name, for example "/w/Rayman's_Fist".
func wikiPath(name string) string {
	parts := strings.Split(strings.ReplaceAll(name, " ", "_"), "/")
	for i, p := range parts {
		parts[i] = strings.ReplaceAll(url.PathEscape(p), "%27", "'")
	}
	return "/w/" + strings.Join(parts, "/")
}
