package main

import (
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"growroute/core"
)

type seeHelper struct{ on bool }

func (h *seeHelper) Look(core.Screen) (core.SurgeryView, core.Spot, bool, bool) {
	if !h.on {
		return core.SurgeryView{}, core.Spot{}, false, false
	}
	return core.SurgeryView{Found: true, Label: "USE THIS TOOL", Advice: core.Advice{Tool: "Catalyst"}}, core.Spot{X: 5, Y: 5, W: 9, H: 9}, true, false
}

func TestAutoFlow(t *testing.T) {
	cook, synth := &seeHelper{}, &seeHelper{}
	var answers []string
	s := &surgeryTool{corner: "top-left"}
	s.auto = []*watching{{AutoHelper: core.AutoHelper{ID: "cook", Name: "Cooking", H: cook}}, {AutoHelper: core.AutoHelper{ID: "synth", Name: "Chemsynth", H: synth}}}
	s.answer = func(id, choice string) { answers = append(answers, id+" "+choice) }
	now := time.Now()
	look := func() core.SurgeryView {
		now = now.Add(time.Second)
		v, _, _, _ := s.lookAuto(core.Screen{Now: now}, nil)
		return v
	}
	if v := look(); v.Found {
		t.Fatal("shows something with nothing on the screen")
	}
	synth.on = true
	if v := look(); !v.Ask || v.Advice.Tool != "Chemsynth" || s.AutoState()["synth"] != "asking" {
		t.Fatal("did not ask", v, s.AutoState())
	}
	s.answered(answerHelp)
	if v := look(); v.Ask || v.Advice.Tool != "Catalyst" {
		t.Fatal("does not help after Help", v)
	}
	synth.on = false
	for range 25 {
		look()
	}
	if s.AutoState()["synth"] != "watching" {
		t.Fatal("did not start over", s.AutoState())
	}
	synth.on = true
	look()
	s.answered(answerNo)
	if v := look(); v.Found || s.AutoState()["synth"] != "muted" {
		t.Fatal("not quiet after Not now", v)
	}
	synth.on, cook.on = false, true
	look()
	s.answered(answerAlways)
	cook.on = false
	for range 25 {
		look()
	}
	cook.on = true
	if v := look(); v.Ask || !v.Found || len(answers) != 1 || answers[0] != "cook always" {
		t.Fatal("asked again after Always", v, answers)
	}
	if s.AutoState()["synth"] != "muted" {
		t.Error("the muted helper woke up too soon")
	}
}

// The box takes clicks only while it asks, and a click answers.
func TestAskClick(t *testing.T) {
	s := &surgeryTool{corner: "top-left", area: rect{-9000, -9000, -8000, -8300}}
	w := &watching{AutoHelper: core.AutoHelper{ID: "cook", Name: "Cooking", H: &seeHelper{}}, state: autoAsk}
	s.auto, s.asking = []*watching{w}, w
	s.view = core.SurgeryView{Found: true, Label: "NEED HELP?", Advice: core.Advice{Tool: "Cooking"}, Ask: true}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { s.overlay(stop); close(done) }()
	defer func() { close(stop); <-done }()
	time.Sleep(500 * time.Millisecond)
	name, _ := windows.UTF16PtrFromString("GrowRouteOverlay")
	var hwnd uintptr
	for next := uintptr(0); ; {
		if next = call(user32, "FindWindowExW", 0, next, uintptr(unsafe.Pointer(name)), 0); next == 0 {
			break
		}
		var r rect
		call(user32, "GetWindowRect", next, uintptr(unsafe.Pointer(&r)))
		if r.L < -8000 {
			hwnd = next
		}
	}
	if hwnd == 0 {
		t.Fatal("no box")
	}
	if style := call(user32, "GetWindowLongPtrW", hwnd, ^uintptr(19)); style&0x20 != 0 {
		t.Error("the question cannot be clicked")
	}
	var r rect
	call(user32, "GetClientRect", hwnd, uintptr(unsafe.Pointer(&r)))
	call(user32, "PostMessageW", hwnd, 0x202, 0, uintptr(r.R*5/6)|uintptr(r.B*3/4)<<16) // Not now
	time.Sleep(400 * time.Millisecond)
	if s.AutoState()["cook"] != "muted" {
		t.Fatal("the click did not answer", s.AutoState())
	}
	s.mu.Lock()
	s.view = core.SurgeryView{Found: true, Advice: core.Advice{Tool: "Scalpel"}}
	s.mu.Unlock()
	time.Sleep(400 * time.Millisecond)
	if style := call(user32, "GetWindowLongPtrW", hwnd, ^uintptr(19)); style&0x20 == 0 {
		t.Error("advice would block clicks on the game")
	}
}

// A countdown is one step; a new ingredient, tool or tank is a new one.
func TestStepKey(t *testing.T) {
	v := func(tool string) core.SurgeryView {
		return core.SurgeryView{Found: true, Label: "COOKING", Advice: core.Advice{Tool: tool}}
	}
	at, other := rect{100, 100, 140, 140}, rect{300, 100, 340, 140}
	if stepKey(v("Milk in 17s"), at) != stepKey(v("Milk in 3s"), at) {
		t.Error("a countdown would beep every second")
	}
	if stepKey(v("Milk in 3s"), at) == stepKey(v("Add Milk now"), at) {
		t.Error("no beep when it is time")
	}
	if stepKey(v("Catalyst"), at) == stepKey(v("Catalyst"), other) {
		t.Error("no beep for the same tool on another tank")
	}
	if stepKey(v("Catalyst"), at) != stepKey(v("Catalyst"), rect{105, 103, 145, 143}) {
		t.Error("a ring that moves a little would beep")
	}
}

// A new step shows at once, not at the box's next check.
func TestBoxIsQuick(t *testing.T) {
	s := &surgeryTool{corner: "top-left", area: rect{-9000, -9000, -8000, -8300}, wake: make(chan struct{}, 1)}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { s.overlay(stop); close(done) }()
	defer func() { close(stop); <-done }()
	time.Sleep(400 * time.Millisecond)
	name, _ := windows.UTF16PtrFromString("GrowRouteOverlay")
	find := func() uintptr {
		for next := uintptr(0); ; {
			if next = call(user32, "FindWindowExW", 0, next, uintptr(unsafe.Pointer(name)), 0); next == 0 {
				return 0
			}
			var r rect
			call(user32, "GetWindowRect", next, uintptr(unsafe.Pointer(&r)))
			if r.L < -8000 || r == (rect{0, 0, 10, 10}) {
				return next
			}
		}
	}
	var worst time.Duration
	for i := range 10 {
		time.Sleep(time.Duration(17+i*9) * time.Millisecond) // at different points of the box's own clock
		s.mu.Lock()
		s.view = core.SurgeryView{Found: true, Advice: core.Advice{Tool: "Scalpel"}}
		s.mu.Unlock()
		start := time.Now()
		s.wake <- struct{}{}
		for call(user32, "IsWindowVisible", find()) == 0 {
			if time.Since(start) > time.Second {
				t.Fatal("the box did not show")
			}
			time.Sleep(time.Millisecond)
		}
		worst = max(worst, time.Since(start))
		s.mu.Lock()
		s.view = core.SurgeryView{}
		s.mu.Unlock()
		s.wake <- struct{}{}
		for call(user32, "IsWindowVisible", find()) != 0 {
			time.Sleep(time.Millisecond)
		}
	}
	t.Logf("slowest of 10: %v", worst)
	if worst > 60*time.Millisecond {
		t.Errorf("the box took %v to show a new step", worst)
	}
}
