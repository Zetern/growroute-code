package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const adPage = `# Acid price in Growtopia

## Recent offers

| Offer | Price / item | World | Day (UTC) |
|---|---|---|---|
| Selling | 4/WL | YAGMER | 27 Dec 2026 |
| Buying | 9/WL | NOTME | 27 Dec 2026 |
| Selling | 4/WL | — | 27 Dec 2026 |
| Selling | 20/WL | bait1 | 27 Dec 2026 |
| Selling | 2/WL | YAGMER | 26 Dec 2026 |
| Selling | 85 BGL | RICH | 26 Dec 2026 |
| Selling | — | NOPRICE | 26 Dec 2026 |
| Selling | 1/WL | <b>x</b> | 26 Dec 2026 |

## Related items
| Selling | 1/WL | WRONG | 27 Dec 2026 |
`

func TestParseWorldAds(t *testing.T) {
	ads, none, err := parseWorldAds(adPage)
	if err != nil || none != 2 || len(ads) != 4 || ads[0] != (WorldAd{"YAGMER", 0.25, "27 Dec 2026"}) || ads[1].World != "BAIT1" || ads[3].Unit != 850000 {
		t.Fatal(ads, none, err)
	}
	if _, _, err := parseWorldAds("<html>changed</html>"); err == nil {
		t.Error("a changed layout must be an error")
	}
	if ads, _, err := parseWorldAds("# Item without ads\n"); err != nil || len(ads) != 0 {
		t.Error(ads, err)
	}
}

func TestMergeAds(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	got := mergeAds(now, []WorldAd{{"A", 2, "28 Dec 2026"}, {"A", 1, "27 Dec 2026"}},
		[]WorldAd{{"A", 9, "26 Dec 2026"}, {"B", 3, "26 Dec 2026"}, {"OLD", 1, "20 Dec 2026"}})
	if len(got) != 2 || got[0].Unit != 2 || got[1].World != "B" {
		t.Error(got)
	}
}

func TestWorldsLookup(t *testing.T) {
	hits, code := 0, 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path != "/item.md" || r.URL.Query().Get("item") != "Orange Wallpaper" {
			t.Error(r.URL)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(adPage))
	}))
	defer srv.Close()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	a := &App{cfg: Config{PriceBase: srv.URL}, fetch: newFetcher(), now: func() time.Time { return now }, worldAds: map[string]worldList{}}
	for range 2 { // the second look is served from memory
		if l, err := a.worlds(context.Background(), "Orange Wallpaper"); err != nil || len(l.Ads) != 3 || hits != 1 {
			t.Fatal(l, err, hits)
		}
	}
	now, code = now.Add(5*time.Minute), 429
	if l, err := a.worlds(context.Background(), "Orange Wallpaper"); err == nil || len(l.Ads) != 3 {
		t.Error("a refusal must keep the known list", l, err)
	}
	if _, err := a.worlds(context.Background(), "Orange Wallpaper"); err == nil || hits != 2 {
		t.Error("no request may follow a refusal", err, hits)
	}
}
