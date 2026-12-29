package core

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	worldsFresh   = 30 * time.Second // pressing the button again sooner shows the same list
	worldsKeepFor = 3                // days an ad from the slower day-only page stays in the list
	liveKeepFor   = 24 * time.Hour   // a live ad older than this is left out: vends of cheap items sell out fast
	adDay         = "2 Jan 2006"
	baitShare     = 0.5 // asking less than this share of the usual price is suspicious
)

var reWorld = regexp.MustCompile(`^[A-Z0-9]{1,24}$`)

// WorldAd is a sell ad that names a world.
type WorldAd struct {
	World string    `json:"world"`
	Unit  float64   `json:"unit"`
	Day   string    `json:"day"` // UTC, like "27 Dec 2026"
	At    time.Time `json:"at"`  // when it was posted; zero if only the day is known
	Posts int       `json:"posts"`
}

type worldList struct {
	At      time.Time
	Ads     []WorldAd
	NoWorld int // sell ads of the last look that name no world
}

// parseWorldAds reads the "Recent offers" table of Tradetopia's text page for one item, newest first.
func parseWorldAds(page string) (ads []WorldAd, noWorld int, err error) {
	_, table, found := strings.Cut(page, "## Recent offers")
	if !found {
		if strings.HasPrefix(strings.TrimSpace(page), "#") {
			return nil, 0, nil // a real page of an item without ads
		}
		return nil, 0, errors.New("the page layout seems to have changed")
	}
	table, _, _ = strings.Cut(table, "\n## ")
	for line := range strings.Lines(table) {
		c := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(c) != 4 || strings.TrimSpace(c[0]) != "Selling" {
			continue
		}
		world, day := strings.ToUpper(strings.TrimSpace(c[2])), strings.TrimSpace(c[3])
		unit, ok := parsePrice(strings.TrimSpace(c[1]), nil)
		if _, bad := time.Parse(adDay, day); bad != nil || !ok {
			continue
		}
		if !reWorld.MatchString(world) {
			noWorld++
			continue
		}
		ads = append(ads, WorldAd{World: world, Unit: unit, Day: day})
	}
	return ads, noWorld, nil
}

// liveAds is the answer of Tradetopia's ad feed: single ads, newest first, minutes after they were posted.
type liveAds struct {
	OK      bool `json:"ok"`
	Sources []struct {
		Type  string  `json:"listing_type"`
		Price float64 `json:"price_wl"`
		World *string `json:"world"`
		At    string  `json:"discord_created_at"`
	} `json:"sources"`
}

// parseLiveAds reads the ad feed. Names of the posters are not read or kept.
func parseLiveAds(body []byte) (ads []WorldAd, noWorld int, err error) {
	var feed liveAds
	if err := json.Unmarshal(body, &feed); err != nil || !feed.OK {
		return nil, 0, errors.New("the ad feed seems to have changed")
	}
	for _, s := range feed.Sources {
		at, err := time.Parse(time.RFC3339Nano, s.At)
		if s.Type != "sell" || err != nil || !(s.Price > 0) || math.IsInf(s.Price, 0) {
			continue
		}
		world := ""
		if s.World != nil {
			world = strings.ToUpper(strings.TrimSpace(*s.World))
		}
		if !reWorld.MatchString(world) {
			noWorld++
			continue
		}
		ads = append(ads, WorldAd{World: world, Unit: s.Price, Day: at.UTC().Format(adDay), At: at.UTC()})
	}
	return ads, noWorld, nil
}

// mergeAds puts new ads before known ones, keeps the newest ad of every world, counts how often each world
// advertised, and drops old ads.
func mergeAds(now time.Time, fresh, known []WorldAd) []WorldAd {
	oldest := now.UTC().AddDate(0, 0, -worldsKeepFor)
	seen := map[string]int{}
	var out []WorldAd
	for _, ad := range slices.Concat(fresh, known) {
		day, err := time.Parse(adDay, ad.Day)
		if err != nil || day.Before(oldest) || !ad.At.IsZero() && now.Sub(ad.At) > liveKeepFor {
			continue
		}
		if i, ok := seen[ad.World]; ok {
			if ad.At.IsZero() || !ad.At.Equal(out[i].At) {
				out[i].Posts++
			}
			continue
		}
		seen[ad.World] = len(out)
		ad.Posts = 1
		out = append(out, ad)
	}
	return out
}

// worlds looks up who sells an item. It only runs when the player asks for it.
func (a *App) worlds(ctx context.Context, name string) (worldList, error) {
	a.worldsMu.Lock() // one lookup at a time
	defer a.worldsMu.Unlock()
	now := a.now()
	old := a.worldAds[name]
	if !old.At.IsZero() && !older(now, old.At, worldsFresh) {
		return old, nil
	}
	a.mu.Lock()
	paused := now.Before(a.pausedUntil)
	a.mu.Unlock()
	if a.cfg.Offline {
		return old, errors.New("offline mode: ads are not looked up")
	}
	if paused {
		return old, errors.New("Tradetopia asked us to slow down, try again later")
	}
	pause := func(err error) {
		var blocked *blockedError
		if errors.As(err, &blocked) {
			a.mu.Lock()
			a.pausedUntil = now.Add(blocked.after)
			a.mu.Unlock()
		}
	}
	// The live feed first: single ads with the minute they were posted. The day-only page is the fallback.
	q := url.Values{"item": {name}, "scope": {"sell"}, "limit": {"100"}, "offset": {"0"}, "source_sort": {"date"},
		"source_order": {"desc"}, "gem_source": {"all"}}
	body, err := a.fetch.get(ctx, a.cfg.PriceBase+"/api/sources?"+q.Encode())
	var ads []WorldAd
	noWorld := 0
	if err == nil {
		ads, noWorld, err = parseLiveAds(body)
	}
	var blocked *blockedError
	if errors.As(err, &blocked) {
		pause(err)
		return old, err
	}
	if err != nil {
		if body, err = a.fetch.get(ctx, a.cfg.PriceBase+"/item.md?item="+url.PathEscape(name)); err != nil {
			pause(err)
			return old, err
		}
		if ads, noWorld, err = parseWorldAds(string(body)); err != nil {
			return old, err
		}
	} else {
		old.Ads = nil // the feed holds every recent ad, so nothing known is lost
	}
	list := worldList{At: now, Ads: mergeAds(now, ads, old.Ads), NoWorld: noWorld}
	a.worldAds[name] = list
	return list, nil
}

// WorldOffer is a WorldAd as it is shown.
type WorldOffer struct {
	World      string  `json:"world"`
	UnitWL     float64 `json:"unit_wl"`
	PriceText  string  `json:"price_text"`
	Day        string  `json:"day"`
	Minutes    int     `json:"minutes"` // how long ago the ad was posted; -1 if only the day is known
	Posts      int     `json:"posts"`   // ads from this world in the list: a world that posts often restocks
	Suspicious bool    `json:"suspicious"`
}

func (a *App) handleWorlds(w http.ResponseWriter, r *http.Request) {
	st, i, k, _, ok := a.wanted(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	list, err := a.worlds(ctx, st.fullName(i, k))
	out := struct {
		Offers    []WorldOffer `json:"offers"`
		NoWorld   int          `json:"no_world"`
		CheckedAt *time.Time   `json:"checked_at"`
		Error     string       `json:"error,omitempty"`
	}{Offers: []WorldOffer{}, NoWorld: list.NoWorld}
	if !list.At.IsZero() {
		out.CheckedAt = ptr(list.At.UTC())
	}
	if err != nil {
		out.Error = capital(err.Error()) + "."
	}
	usual := st.prices[i][k]
	now := a.now()
	for _, ad := range list.Ads {
		mins := -1
		if !ad.At.IsZero() {
			mins = max(0, int(now.Sub(ad.At)/time.Minute))
		}
		out.Offers = append(out.Offers, WorldOffer{ad.World, round6(ad.Unit), priceText(ad.Unit), ad.Day, mins, ad.Posts,
			usual != nil && ad.Unit < usual.Unit*baitShare})
	}
	// Newest first: a fresh ad is the one most likely to still have stock. Ads with only a day go last.
	slices.SortStableFunc(out.Offers, func(x, y WorldOffer) int {
		return cmp.Compare(cmp.Or(x.Minutes+1, 1<<30), cmp.Or(y.Minutes+1, 1<<30))
	})
	writeJSON(w, 200, out)
}
