package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
)

const (
	userAgent        = "GrowRoute/1.0 (personal desktop price helper)"
	defaultPriceBase = "https://www.tradetopia.net"
	defaultWikiBase  = "https://growtopiawiki.com"
	refreshEvery     = 30 * time.Minute
	manualGap        = 2 * time.Minute
	blockedPause     = 15 * time.Minute
	layoutMinShare   = 0.6
	maxPages         = 500
	maxBody          = 8 << 20
)

// PriceRow is one line of the market catalogue.
type PriceRow struct {
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Listings  int       `json:"listings"`
	Unit      float64   `json:"unit"`
	Entries   int       `json:"entries"`
	Accounts  int       `json:"accounts"`
	Window    string    `json:"window"`
	LastOffer time.Time `json:"last_offer"`
}

var (
	rePerItem  = regexp.MustCompile(`(?i)([\d.,]+)\s*WL\s*/\s*item`)
	rePerLock  = regexp.MustCompile(`(?i)^([\d.,]+)\s*/\s*(WL|DL|BGL)$`)
	reAmount   = regexp.MustCompile(`(?i)^([\d.,]+)\s*(WL|DL|BGL)$`)
	rePageOf   = regexp.MustCompile(`Page\s+[\d,]+\s+of\s+([\d,]+)`)
	rePageLink = regexp.MustCompile(`[?&]page=(\d+)`)
	reEntries  = regexp.MustCompile(`([\d,]+)\s+price entr`)
	reAccounts = regexp.MustCompile(`([\d,]+)\s+posting account`)
	reSlug     = regexp.MustCompile(`^/items/([A-Za-z0-9._~%-]+)$`)
)

var lockValue = map[string]float64{"WL": 1, "DL": 100, "BGL": 10000}

func parseNumber(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	return v, err == nil && v > 0 && !math.IsInf(v, 0)
}

func parseInt(s string) int {
	v, _ := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(s), ",", ""))
	return v
}

// parsePrice turns the primary and secondary price texts of a row into World Locks per item.
func parsePrice(primary string, secondary []string) (float64, bool) {
	for _, s := range append(append([]string{}, secondary...), primary) {
		if m := rePerItem.FindStringSubmatch(s); m != nil {
			if v, ok := parseNumber(m[1]); ok {
				return v, true
			}
		}
	}
	p := squash(strings.TrimLeft(strings.TrimSpace(primary), "≈~ "))
	if m := rePerLock.FindStringSubmatch(p); m != nil {
		if v, ok := parseNumber(m[1]); ok {
			return lockValue[strings.ToUpper(m[2])] / v, true
		}
		return 0, false
	}
	if p == "" {
		return 0, false
	}
	total := 0.0
	for _, part := range strings.Split(p, "+") {
		m := reAmount.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			return 0, false
		}
		v, ok := parseNumber(m[1])
		if !ok {
			return 0, false
		}
		total += v * lockValue[strings.ToUpper(m[2])]
	}
	return total, total > 0
}

// parsePricePage reads one catalogue page: its priced rows and the total number of pages (0 if not shown).
func parsePricePage(r io.Reader) ([]PriceRow, int, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, 0, err
	}
	var rows []PriceRow
	total, linkMax := 0, 0
	walk(doc, func(n *html.Node) bool {
		if n.Type == html.TextNode && total == 0 {
			if m := rePageOf.FindStringSubmatch(squash(n.Data)); m != nil {
				total = parseInt(m[1])
			}
		}
		if !isTag(n, "a") {
			return true
		}
		if m := rePageLink.FindStringSubmatch(attr(n, "href")); m != nil {
			linkMax = max(linkMax, parseInt(m[1]))
		}
		if !hasClass(n, "quote-row") {
			return true
		}
		if row, ok := parsePriceRow(n); ok {
			rows = append(rows, row)
		}
		return false
	})
	if total == 0 {
		total = linkMax
	}
	return rows, min(total, maxPages), nil
}

func parsePriceRow(n *html.Node) (PriceRow, bool) {
	var row PriceRow
	row.Name = textOf(findClass(n, "q-name"), nil)
	if u, err := url.Parse(attr(n, "href")); err == nil {
		if m := reSlug.FindStringSubmatch(u.EscapedPath()); m != nil {
			row.Slug = m[1]
		}
	}
	row.Listings = parseInt(textOf(findClass(n, "q-shouts"), nil))
	price := findClass(n, "q-price")
	if row.Name == "" || price == nil {
		return row, false
	}
	var secondary []string
	if sec := findClass(price, "price-secondary"); sec != nil {
		walk(sec, func(x *html.Node) bool {
			if isTag(x, "span") {
				secondary = append(secondary, textOf(x, nil))
			}
			return true
		})
		secondary = append(secondary, textOf(sec, nil))
	}
	unit, ok := parsePrice(textOf(findClass(price, "price-amount"), nil), secondary)
	if !ok {
		return row, false
	}
	row.Unit = unit
	title := attr(price, "title")
	if m := reEntries.FindStringSubmatch(title); m != nil {
		row.Entries = parseInt(m[1])
	}
	if m := reAccounts.FindStringSubmatch(title); m != nil {
		row.Accounts = parseInt(m[1])
	}
	for _, w := range []string{"7 days", "30 days", "all history"} {
		if strings.HasSuffix(strings.TrimSpace(title), w) {
			row.Window = w
			break
		}
	}
	if t := findFirst(n, func(x *html.Node) bool { return isTag(x, "time") }); t != nil {
		row.LastOffer, _ = time.Parse(time.RFC3339, attr(t, "datetime"))
	}
	return row, true
}

// ---- polite HTTP fetching ----

type blockedError struct {
	code  int
	after time.Duration
}

func (e *blockedError) Error() string {
	return fmt.Sprintf("the site asked us to slow down (HTTP %d)", e.code)
}

var errNotFound = errors.New("page not found (HTTP 404)")

type fetcher struct {
	client  *http.Client
	spacing time.Duration
	backoff time.Duration
	retries int

	mu   sync.Mutex
	next time.Time
}

func newFetcher() *fetcher {
	return &fetcher{client: &http.Client{Timeout: 25 * time.Second}, spacing: 150 * time.Millisecond, backoff: time.Second, retries: 2}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// waitTurn keeps at least `spacing` between the starts of two requests.
func (f *fetcher) waitTurn(ctx context.Context) error {
	f.mu.Lock()
	now := time.Now()
	at := f.next
	if at.Before(now) {
		at = now
	}
	f.next = at.Add(f.spacing)
	f.mu.Unlock()
	return sleepCtx(ctx, at.Sub(now))
}

func (f *fetcher) get(ctx context.Context, address string) ([]byte, error) {
	var last error
	for try := 0; try <= f.retries; try++ {
		if try > 0 {
			if err := sleepCtx(ctx, f.backoff<<(try-1)); err != nil {
				return nil, err
			}
		}
		if err := f.waitTurn(ctx); err != nil {
			return nil, err
		}
		body, err := f.once(ctx, address)
		if err == nil {
			return body, nil
		}
		last = err
		var blocked *blockedError
		if errors.As(err, &blocked) || errors.Is(err, errNotFound) || ctx.Err() != nil {
			return nil, err
		}
	}
	return nil, last
}

func (f *fetcher) once(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html")
	resp, err := f.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // the address is noise for the player
		}
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		after := blockedPause
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
			after = max(after, time.Duration(min(s, 86400))*time.Second)
		}
		return nil, &blockedError{resp.StatusCode, after}
	case resp.StatusCode == http.StatusNotFound:
		return nil, errNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("the site answered HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBody))
}

// ---- the price book ----

type priceBook struct {
	Version   int                `json:"version"`
	FetchedAt time.Time          `json:"fetched_at"`
	Pages     map[int][]PriceRow `json:"pages"`
}

// rows returns every row once, in page order.
func (b *priceBook) rows() []PriceRow {
	if b == nil {
		return nil
	}
	top := 0
	for p := range b.Pages {
		top = max(top, p)
	}
	var out []PriceRow
	seen := map[string]bool{}
	for p := 1; p <= top; p++ {
		for _, r := range b.Pages[p] {
			if k := exactKey(r.Name); !seen[k] {
				seen[k] = true
				out = append(out, r)
			}
		}
	}
	return out
}

type fetchResult struct {
	book    *priceBook
	message string        // a problem worth showing, "" if all went well
	failed  bool          // nothing usable came back: keep the old book
	pause   time.Duration // the site asked for a break
}

// fetchPrices downloads the whole catalogue. Pages that fail keep their rows from old.
func fetchPrices(ctx context.Context, f *fetcher, base string, old *priceBook, now time.Time, progress func(done, total int)) fetchResult {
	pageURL := func(p int) string { return fmt.Sprintf("%s/items?page=%d", strings.TrimRight(base, "/"), p) }
	load := func(ctx context.Context, p int) ([]PriceRow, int, error) {
		body, err := f.get(ctx, pageURL(p))
		if err != nil {
			return nil, 0, err
		}
		return parsePricePage(strings.NewReader(string(body)))
	}
	problem := func(err error) fetchResult {
		res := fetchResult{failed: true, message: "Could not get prices from Tradetopia: " + err.Error()}
		var blocked *blockedError
		if errors.As(err, &blocked) {
			res.pause = blocked.after
		}
		return res
	}
	first, total, err := load(ctx, 1)
	if err != nil {
		return problem(err)
	}
	total = max(total, 1)
	progress(1, total)

	fresh := map[int][]PriceRow{1: first}
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		firstErr error
		blocked  *blockedError
		done     = 1
	)
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	pages := make(chan int)
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range pages {
				rows, _, err := load(workCtx, p)
				mu.Lock()
				if err == nil {
					fresh[p] = rows
				} else {
					var be *blockedError
					if errors.As(err, &be) && blocked == nil {
						blocked = be
						cancel()
					}
					if firstErr == nil {
						firstErr = err
					}
				}
				done++
				progress(done, total)
				mu.Unlock()
			}
		}()
	}
feed:
	for p := 2; p <= total; p++ {
		select {
		case pages <- p:
		case <-workCtx.Done():
			break feed
		}
	}
	close(pages)
	wg.Wait()
	if ctx.Err() != nil {
		return problem(ctx.Err())
	}

	parsed := map[string]bool{}
	for _, rows := range fresh {
		for _, r := range rows {
			parsed[exactKey(r.Name)] = true
		}
	}
	known := len(old.rows())
	expected := layoutMinShare * float64(known) * float64(len(fresh)) / float64(total)
	if len(parsed) == 0 || float64(len(parsed)) < expected {
		return fetchResult{failed: true, message: fmt.Sprintf(
			"Tradetopia's page layout seems to have changed (only %d prices could be read), so the saved prices were kept.", len(parsed))}
	}

	book := &priceBook{Version: 1, FetchedAt: now, Pages: fresh}
	missing := total - len(fresh)
	if missing > 0 && old != nil {
		for p := 1; p <= total; p++ {
			if _, ok := fresh[p]; ok {
				continue
			}
			for _, r := range old.Pages[p] {
				if !parsed[exactKey(r.Name)] {
					book.Pages[p] = append(book.Pages[p], r)
				}
			}
		}
		// The catalogue is mostly old: do not claim it is current.
		if float64(len(fresh)) < layoutMinShare*float64(total) {
			book.FetchedAt = old.FetchedAt
		}
	}
	res := fetchResult{book: book}
	if missing > 0 {
		res.message = fmt.Sprintf("%d of %d price pages could not be loaded, so older prices are shown for those", missing, total)
		if blocked != nil {
			res.pause = blocked.after
			firstErr = blocked
		}
		if firstErr != nil {
			res.message += " (" + firstErr.Error() + ")"
		}
		res.message += "."
	}
	return res
}

// ---- cache files ----

func writeJSONFile(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no effect once renamed
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func readJSONFile(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
