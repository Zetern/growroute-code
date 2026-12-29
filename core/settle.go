package core

import "time"

// Text recognition now and then misreads a letter or misses a whole screen. Showing every reading made the
// box flash, so a changed reading has to be seen twice, and a missing one is ignored for a moment.

const surgeryGone = 2500 * time.Millisecond

// SurgeryReader gives a steady view of a surgery.
type SurgeryReader struct {
	tracker SurgeryTracker
	last    surgeryFacts // the reading that is shown
	next    surgeryFacts // a new reading that waits for confirmation
	tries   int
	view    SurgeryView
	good    time.Time
}

// Read takes the text of one screen. again asks for another look right away.
func (s *SurgeryReader) Read(raw string, tray map[string]Spot, now time.Time) (view SurgeryView, again bool) {
	f, _, ok := readSurgery(raw)
	if !ok {
		if s.view.Found && now.Sub(s.good) < surgeryGone {
			return s.view, true
		}
		s.view, s.tries = SurgeryView{Text: raw}, 0
		return s.view, false
	}
	f.tray = readTray(tray)
	s.good = now
	if (!s.view.Found || f != s.last) && !(s.tries > 0 && f == s.next) && s.tries < 4 {
		s.next, s.tries = f, s.tries+1
		if s.view.Found {
			return s.view, true
		}
		return SurgeryView{Text: raw}, true
	}
	s.last, s.tries = f, 0
	s.view = s.tracker.Read(raw, tray, now)
	return s.view, false
}
