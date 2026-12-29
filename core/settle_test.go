package core

import (
	"testing"
	"time"
)

func TestSurgeryReaderIsSteady(t *testing.T) {
	const a = "Pulse: Strong Status: Unconscious Temp: 98.6 Operation site: Clean Incisions: 0 Lung Tumor"
	const b = "Pulse: Strong Status: Unconscious Temp: 98.6 Operation site: Clean Incisions: 1 Lung Tumor"
	now := time.Unix(1000, 0)
	var s SurgeryReader
	step := func(raw, want string) {
		t.Helper()
		now = now.Add(300 * time.Millisecond)
		if v, _ := s.Read(raw, nil, now); v.Advice.Tool != want || v.Found != (want != "") {
			t.Fatalf("got %+v, want %q", v, want)
		}
	}
	step(a, "")
	step(a, "Scalpel")
	step("nothing", "Scalpel") // one missed screen
	step(b, "Scalpel")         // one odd reading
	step(a, "Scalpel")
	step(b, "Scalpel")
	step(b, "Fix it!") // seen twice: now it counts
	for range 8 {
		step("chat", "Fix it!")
	}
	step("chat", "") // the surgery is over
}
