package main

import (
	"slices"
	"time"

	"growroute/core"
)

// Noticing: every helper looks at the game, and the box asks before one starts to help.

const (
	autoWatch = iota
	autoAsk
	autoHelp
	autoMute
)

var autoNames = [...]string{"watching", "asking", "helping", "muted"}

// How long a screen may be gone before its helper starts over.
var autoGrace = [...]time.Duration{0, 8 * time.Second, 20 * time.Second, time.Minute}

type watching struct {
	core.AutoHelper
	state int
	seen  time.Time
	view  core.SurgeryView
}

// The buttons of the question, left to right.
const (
	answerHelp = iota
	answerAlways
	answerNo
)

func (s *surgeryTool) SetAuto(list []core.AutoHelper, answer func(id, choice string)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.auto
	s.auto, s.answer, s.asking = nil, answer, nil
	for _, h := range list {
		w := &watching{AutoHelper: h}
		if i := slices.IndexFunc(old, func(o *watching) bool { return o.ID == h.ID }); i >= 0 {
			w.state, w.seen, w.view, w.H = old[i].state, old[i].seen, old[i].view, old[i].H // keep what it knows
			if w.state == autoAsk {
				s.asking = w
			}
		}
		s.auto = append(s.auto, w)
	}
	s.run()
	return nil
}

func (s *surgeryTool) AutoState() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for _, w := range s.auto {
		out[w.ID] = autoNames[w.state]
	}
	return out
}

// answered is called with the button the player clicked in the box.
func (s *surgeryTool) answered(button int) {
	s.mu.Lock()
	w, answer := s.asking, s.answer
	s.asking = nil
	if w != nil {
		w.state = autoHelp
		switch button {
		case answerAlways:
			w.Always = true
		case answerNo:
			w.state = autoMute
		}
	}
	s.mu.Unlock()
	if w != nil && button == answerAlways && answer != nil {
		answer(w.ID, "always")
	}
}

// look lets the noticing helpers look, and gives what the box shows. The caller does not hold s.mu; skip are the
// helpers that are switched on by hand.
func (s *surgeryTool) lookAuto(look core.Screen, skip []*helping) (view core.SurgeryView, mark core.Spot, ok, again bool) {
	s.mu.Lock()
	list := slices.Clone(s.auto)
	s.mu.Unlock()
	busy := false
	for _, w := range list {
		if slices.ContainsFunc(skip, func(x *helping) bool { return x.id == w.ID }) {
			continue
		}
		var v core.SurgeryView
		var m core.Spot
		var hit, more bool
		if !busy { // only one thing can be on the screen
			v, m, hit, more = w.H.Look(look)
			again = again || more
		}
		s.mu.Lock()
		if v.Found {
			busy, w.seen, w.view = true, look.Now, v
			if w.state == autoWatch {
				w.state = autoAsk
				if w.Always {
					w.state = autoHelp
				}
			}
			if w.state == autoAsk && (s.asking == nil || s.asking.state != autoAsk) {
				s.asking = w
			}
			switch {
			case w.state == autoHelp:
				view, mark, ok = v, m, hit
			case w.state == autoAsk && s.asking == w:
				view = core.SurgeryView{Found: true, Label: "NEED HELP?", Advice: core.Advice{Tool: w.Name}, Ask: true}
			}
		} else if w.state != autoWatch && look.Now.Sub(w.seen) > autoGrace[w.state] {
			if s.asking == w {
				s.asking = nil
			}
			w.state, w.view = autoWatch, core.SurgeryView{}
		}
		s.mu.Unlock()
	}
	return view, mark, ok, again
}
