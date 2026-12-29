package core

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Phone alerts: what GrowRoute shows over the game is also sent to the player's phone, through ntfy, a free
// push service with a phone app and no account. The player picks a long, hard to guess name for their channel;
// anyone who knows the name can read the alerts, so they hold only item names, timers and prices.

var rePhone = regexp.MustCompile(`^[A-Za-z0-9_-]{12,64}$`)

const (
	phoneBase  = "https://ntfy.sh"
	phoneEvery = 5 * time.Second // at most one alert in this time
	phoneHour  = 40              // and at most this many in an hour
)

type phone struct {
	mu   sync.Mutex
	sent []time.Time
	base string        // the service; a test server in tests
	send chan phoneMsg // one sender at a time, in order
	once sync.Once
}

type phoneMsg struct {
	topic, title, text string
	done               chan error // nil: nobody waits
}

// alert sends a message if the player chose a channel. It never waits for the network.
func (a *App) alert(title, text string) {
	a.mu.Lock()
	topic := a.settings.Phone
	a.mu.Unlock()
	if topic == "" || a.cfg.Offline {
		return
	}
	p := &a.phone
	p.mu.Lock()
	now := a.now()
	keep := p.sent[:0]
	for _, t := range p.sent {
		if now.Sub(t) < time.Hour {
			keep = append(keep, t)
		}
	}
	p.sent = keep
	if len(p.sent) >= phoneHour || len(p.sent) > 0 && now.Sub(p.sent[len(p.sent)-1]) < phoneEvery && title != "Growtopia closed" {
		p.mu.Unlock()
		return
	}
	p.sent = append(p.sent, now)
	p.mu.Unlock()
	a.queuePhone(phoneMsg{topic: topic, title: title, text: text})
}

func (a *App) queuePhone(m phoneMsg) {
	p := &a.phone
	p.once.Do(func() {
		p.send = make(chan phoneMsg, 16)
		go func() {
			for m := range p.send {
				err := a.postPhone(m)
				if m.done != nil {
					m.done <- err
				}
			}
		}()
	})
	select {
	case p.send <- m:
	default: // too many waiting: this one is dropped
		if m.done != nil {
			m.done <- errors.New("too many alerts at once")
		}
	}
}

func (a *App) postPhone(m phoneMsg) error {
	base := cmpOr(a.phone.base, phoneBase)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/"+m.topic, bytes.NewReader([]byte(m.text)))
	if err != nil {
		return err
	}
	req.Header.Set("Title", strings.Map(func(r rune) rune { // a header holds plain text only
		if r < 32 || r > 126 {
			return -1
		}
		return r
	}, m.title))
	req.Header.Set("Tags", "seedling")
	req.Header.Set("User-Agent", "GrowRoute")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("the alert service could not be reached")
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		return errors.New("the alert service said " + res.Status)
	}
	return nil
}

func cmpOr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// handlePhoneTest sends one alert now and says whether it arrived at the service.
func (a *App) handlePhoneTest(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	topic := a.settings.Phone
	a.mu.Unlock()
	if topic == "" {
		fail(w, 400, "choose a channel name first")
		return
	}
	if a.cfg.Offline {
		fail(w, 400, "offline mode: nothing is sent")
		return
	}
	done := make(chan error, 1)
	a.queuePhone(phoneMsg{topic: topic, title: "GrowRoute test", text: "Phone alerts work. You will get timers, price alerts and a message if Growtopia closes.", done: done})
	select {
	case err := <-done:
		if err != nil {
			fail(w, 502, err.Error())
			return
		}
	case <-time.After(20 * time.Second):
		fail(w, 504, "the alert service did not answer")
		return
	}
	writeJSON(w, 200, map[string]any{"sent": true})
}

// watchGame tells the phone when the game closes: a crash, an update or a lost connection that shut it.
type gameWatch struct {
	was  bool
	gone int
}

func (a *App) checkGame(g *gameWatch) {
	if a.cfg.Surgery == nil {
		return
	}
	open := a.cfg.Surgery.GameOpen()
	switch {
	case open:
		g.was, g.gone = true, 0
	case g.was:
		if g.gone++; g.gone == 2 { // closed for two checks in a row, not a blink
			g.was = false
			a.alert("Growtopia closed", "The game window is gone since "+a.now().Format("15:04")+". It may have crashed or lost the connection.")
		}
	}
}
