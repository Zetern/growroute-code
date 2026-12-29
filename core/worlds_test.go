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
	if err != nil || none != 2 || len(ads) != 4 || ads[0] != (WorldAd{World: "YAGMER", Unit: 0.25, Day: "27 Dec 2026"}) || ads[1].World != "BAIT1" || ads[3].Unit != 850000 {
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
	ad := func(w string, u float64, day string) WorldAd { return WorldAd{World: w, Unit: u, Day: day} }
	got := mergeAds(now, []WorldAd{ad("A", 2, "28 Dec 2026"), ad("A", 1, "27 Dec 2026")},
		[]WorldAd{ad("A", 9, "26 Dec 2026"), ad("B", 3, "26 Dec 2026"), ad("OLD", 1, "20 Dec 2026")})
	if len(got) != 2 || got[0].Unit != 2 || got[0].Posts != 3 || got[1].World != "B" {
		t.Error(got)
	}
	live := func(w string, ago time.Duration) WorldAd {
		at := now.Add(-ago)
		return WorldAd{World: w, Unit: 1, Day: at.Format(adDay), At: at}
	}
	got = mergeAds(now, []WorldAd{live("NEW", time.Minute), live("NEW", time.Hour), live("STALE", 25*time.Hour)}, nil)
	if len(got) != 1 || got[0].World != "NEW" || got[0].Posts != 2 {
		t.Error("a live ad over a day old must go, and repeats count", got)
	}
}

const adFeed = `{"ok": true, "total": 9, "sources": [
 {"listing_type": "sell", "price_wl": 0.3333333333333333, "world": "asepvendt", "author_name": "someone", "discord_created_at": "2026-12-28T11:55:10.559000+00:00", "content": "SELL 3/1 AT ASEPVENDT"},
 {"listing_type": "sell", "price_wl": 0.25, "world": null, "discord_created_at": "2026-12-28T11:50:00+00:00"},
 {"listing_type": "buy", "price_wl": 0.5, "world": "BUYER", "discord_created_at": "2026-12-28T11:49:00+00:00"},
 {"listing_type": "sell", "price_wl": 0.3333333333333333, "world": "YROYS", "discord_created_at": "2026-12-28T10:00:48.709000+00:00"},
 {"listing_type": "sell", "price_wl": 0.5, "world": "ASEPVENDT", "discord_created_at": "2026-12-28T09:00:00+00:00"},
 {"listing_type": "sell", "price_wl": 0, "world": "FREE", "discord_created_at": "2026-12-28T09:00:00+00:00"},
 {"listing_type": "sell", "price_wl": 1, "world": "NOTIME", "discord_created_at": "soon"},
 {"listing_type": "sell", "price_wl": 0.2, "world": "OLDONE", "discord_created_at": "2026-12-26T09:00:00+00:00"}
]}`

func TestParseLiveAds(t *testing.T) {
	ads, none, err := parseLiveAds([]byte(adFeed))
	if err != nil || none != 1 || len(ads) != 4 || ads[0].World != "ASEPVENDT" || ads[0].At.Minute() != 55 || ads[3].World != "OLDONE" {
		t.Fatal(ads, none, err)
	}
	if _, _, err := parseLiveAds([]byte(`{"ok": false}`)); err == nil {
		t.Error("a refused answer must be an error")
	}
	if _, _, err := parseLiveAds([]byte(`<html>`)); err == nil {
		t.Error("a changed feed must be an error")
	}
}

// The live feed is used and shown newest first, with how long ago each ad was posted.
func TestWorldsLive(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/api/sources" || q.Get("item") != "Venus Guytrap Seed" || q.Get("scope") != "sell" || q.Get("source_sort") != "date" {
			t.Error(r.URL)
		}
		_, _ = w.Write([]byte(adFeed))
	}))
	defer srv.Close()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	a := &App{cfg: Config{PriceBase: srv.URL}, fetch: newFetcher(), now: func() time.Time { return now }, worldAds: map[string]worldList{}}
	l, err := a.worlds(context.Background(), "Venus Guytrap Seed")
	if err != nil || len(l.Ads) != 2 || l.Ads[0].World != "ASEPVENDT" || l.Ads[0].Posts != 2 || l.Ads[1].World != "YROYS" || l.NoWorld != 1 {
		t.Fatal(l, err)
	}
}

func TestWorldsLookup(t *testing.T) {
	hits, code := 0, 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/sources" { // the feed is down: the day-only page is used
			w.WriteHeader(500)
			return
		}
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
