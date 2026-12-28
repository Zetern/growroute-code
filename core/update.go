package core

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// DownloadPage is the public page with the finished app. The code itself lives elsewhere.
	DownloadPage     = "https://github.com/Zetern/growroute"
	defaultUpdateURL = "https://raw.githubusercontent.com/Zetern/growroute/main/version.json"
	updateEvery      = 6 * time.Hour
)

var reVersion = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)

// Update is a newer version than the one that runs.
type Update struct {
	Version string   `json:"version"`
	Notes   []string `json:"notes"`
	URL     string   `json:"url"`
}

// newer reports whether version a comes after b. Anything that is not like 1.2.3 is never newer.
func newer(a, b string) bool {
	if !reVersion.MatchString(a) || !reVersion.MatchString(b) {
		return false
	}
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}

// checkUpdate looks for a newer version. Failing is fine: the next check tries again.
func (a *App) checkUpdate(ctx context.Context) {
	body, err := a.fetch.once(ctx, a.cfg.UpdateURL)
	if err != nil {
		return
	}
	var u Update
	if json.Unmarshal(body, &u) != nil || !newer(u.Version, a.cfg.Version) {
		return
	}
	// The link is built here, so the file can never send anyone to another site.
	u.URL = DownloadPage + "/raw/main/GrowRoute-" + u.Version + ".exe"
	u.Notes = u.Notes[:min(len(u.Notes), 8)]
	a.mu.Lock()
	a.update = &u
	a.mu.Unlock()
}

func (a *App) watchUpdates(ctx context.Context) {
	for {
		a.checkUpdate(ctx)
		if sleepCtx(ctx, updateEvery) != nil {
			return
		}
	}
}

// AllowedLink reports whether the app may open a link in the browser.
func AllowedLink(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil {
		return false
	}
	switch u.Host {
	case "www.tradetopia.net", "growtopiawiki.com":
		return true
	}
	link := u.String()
	return (link == DownloadPage || strings.HasPrefix(link, DownloadPage+"/")) && !strings.Contains(u.Path, "..")
}
