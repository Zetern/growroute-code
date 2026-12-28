package core

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	worldsFresh   = 2 * time.Minute // pressing the button again sooner shows the same list
	worldsKeepFor = 3               // days an ad stays in the list
	adDay         = "2 Jan 2006"
	baitShare     = 0.5 // asking less than this share of the usual price is suspicious
)

var reWorld = regexp.MustCompile(`^[A-Z0-9]{1,24}$`)

// WorldAd is a sell ad that names a world.
type WorldAd struct {
	World string  `json:"world"`
	Unit  float64 `json:"unit"`
	Day   string  `json:"day"` // UTC, like "27 Dec 2026"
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
		ads = append(ads, WorldAd{world, unit, day})
	}
	return ads, noWorld, nil
}

// mergeAds puts new ads before known ones, keeps the newest ad of every world and drops old ads.
func mergeAds(now time.Time, fresh, known []WorldAd) []WorldAd {
	oldest := now.UTC().AddDate(0, 0, -worldsKeepFor)
	seen := map[string]bool{}
	var out []WorldAd
	for _, ad := range slices.Concat(fresh, known) {
		day, err := time.Parse(adDay, ad.Day)
		if err != nil || day.Before(oldest) || seen[ad.World] {
			continue
		}
		seen[ad.World] = true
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
	body, err := a.fetch.get(ctx, a.cfg.PriceBase+"/item.md?item="+url.PathEscape(name))
	if err != nil {
		var blocked *blockedError
		if errors.As(err, &blocked) {
			a.mu.Lock()
			a.pausedUntil = now.Add(blocked.after)
			a.mu.Unlock()
		}
		return old, err
	}
	ads, noWorld, err := parseWorldAds(string(body))
	if err != nil {
		return old, err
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
	for _, ad := range list.Ads {
		out.Offers = append(out.Offers, WorldOffer{ad.World, round6(ad.Unit), priceText(ad.Unit), ad.Day,
			usual != nil && ad.Unit < usual.Unit*baitShare})
	}
	// Cheapest first; the newest ad wins a tie because the list is newest first.
	slices.SortStableFunc(out.Offers, func(x, y WorldOffer) int { return cmp.Compare(x.UnitWL, y.UnitWL) })
	writeJSON(w, 200, out)
}
