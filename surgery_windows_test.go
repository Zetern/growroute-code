package main

import (
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"growroute/core"
)

// Draws a surgery screen into memory, reads it with Windows and asks for advice.
func TestReadsSurgeryPicture(t *testing.T) {
	runtime.LockOSThread()
	r, err := newReader()
	if err != nil {
		t.Skip("no text recognition here:", err)
	}
	for want, lines := range map[string][]string{
		"Sponge":        {"Surg-E", "You can't see what you are doing!", "Pulse: Strong", "Status: Unconscious", "Temp: 98.6", "Operation site: Unclean", "Incisions: 1"},
		"Defibrillator": {"Heart Attack", "Pulse: Weak", "Status: Heart stopped!", "Temp: 101.3", "Operation site: Not sanitized", "Incisions: 2"},
		"Lab Kit":       {"The patient has not been diagnosed.", "Pulse: Steady", "Status: Awake", "Temp: 103.4", "Operation site: Clean", "Incisions: 0", "Patient's fever is climbing."},
	} {
		w, h := 900, 60+len(lines)*44
		dc := call(gdi32, "CreateCompatibleDC", 0)
		bi := bitmapInfo{Size: 40, W: int32(w), H: int32(-h), Planes: 1, Bits: 32}
		var bits unsafe.Pointer
		bmp := call(gdi32, "CreateDIBSection", dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
		call(gdi32, "SelectObject", dc, bmp)
		face, _ := windows.UTF16PtrFromString("Century Gothic")
		call(gdi32, "SelectObject", dc, call(gdi32, "CreateFontW", ^uintptr(27), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(face))))
		call(gdi32, "SetBkMode", dc, 1)
		for i, l := range lines {
			call(gdi32, "SetTextColor", dc, []uintptr{0xFFFFFF, 0x55FF55, 0x40B0FF}[i%3])
			u, _ := windows.UTF16FromString(l)
			call(gdi32, "TextOutW", dc, 30, uintptr(24+i*44), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1))
		}
		call(gdi32, "GdiFlush")
		pix := append([]byte{}, unsafe.Slice((*byte)(bits), w*h*4)...)
		for i := 3; i < len(pix); i += 4 {
			pix[i] = 255
		}
		start := time.Now()
		text, _, err := r.read(pix, w, h)
		var tr core.SurgeryTracker
		v := tr.Read(text, nil, time.Now())
		t.Logf("%s in %v: %s", v.Advice.Tool, time.Since(start), strings.ReplaceAll(text, "\n", " "))
		if err != nil || !v.Found || v.Advice.Tool != want {
			t.Errorf("want %s, got %+v %v", want, v.Advice, err)
		}
	}
}

// Shows the real overlay outside the visible screen: it must appear, take no focus and go away.
// Set GROWROUTE_OVERLAY_PNG to a file name to get a picture of the box.
func TestOverlay(t *testing.T) {
	views := []core.SurgeryView{
		{Found: true, Advice: core.Advice{Tool: "Scalpel", Why: "Cut 2 of 5."}, Facts: "Brain tumor  ·  98.6°F  ·  1 cut  ·  Asleep"},
		{Found: true, Advice: core.Advice{Tool: "Defibrillator", Why: "The heart stopped! You have 2 moves.", Urgent: true}, Facts: "Heart attack  ·  101.3°F  ·  2 cuts  ·  Heart stopped"},
		{Found: true, Advice: core.Advice{Tool: "Wait", Why: "I can't read whether the patient is asleep. Never cut an awake patient.", Urgent: true}, Facts: "Swallowed a World Lock  ·  98.6°F  ·  0 cuts"},
		worldView("BUYDIRT123"),
		{Found: true, Label: "PLAY THIS CARD", Advice: core.Advice{Tool: "Frozen Mirror", Why: "Hits, and sends Fire back at them. Stops 2 of the 4 cards they can play."}, Facts: "You 8 of 8  ·  Professor Pummel 10 of 10"},
		{Found: true, Label: "PICK THIS CARD", Advice: core.Advice{Tool: "Megawatt Pulse", Why: "One of the best against Paddy O'Malice. Scroll to find it."}, Facts: "Not seen: Regeneration, Incinerate. Scroll to look for it"},
		{Found: true, Label: "SAVED TO YOUR LIST", Advice: core.Advice{Tool: "3 quests to do", Why: "Trap 100lbs. of sea life in Lobster Traps. Put 5 bait in each trap. It takes a day or two, so set them early."}, Facts: "Open GrowRoute, Today, for the quickest way"},
		{Found: true, Label: "NEED HELP?", Advice: core.Advice{Tool: "Chemsynth"}, Ask: true},
		{Found: true, Advice: core.Advice{Tool: "Lab Kit", Why: "Unlocks Antibiotics for the fever. Already used it? Use Antibiotics."}, Facts: "103.4°F  ·  0 cuts  ·  Awake"},
	}
	if name := os.Getenv("GROWROUTE_OVERLAY_PNG"); name != "" {
		const w, h = overlayW * 2, overlayH * 2
		img := image.NewRGBA(image.Rect(0, 0, w, (h+16)*len(views)))
		for n, v := range views {
			dc := call(gdi32, "CreateCompatibleDC", 0)
			bi := bitmapInfo{Size: 40, W: w, H: -h, Planes: 1, Bits: 32}
			var bits unsafe.Pointer
			call(gdi32, "SelectObject", dc, call(gdi32, "CreateDIBSection", dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0))
			drawOverlay(dc, overlayPaint{v, 192})
			call(gdi32, "GdiFlush")
			pix := unsafe.Slice((*byte)(bits), w*h*4)
			for i := 0; i < w*h; i++ {
				img.Set(i%w, i/w+n*(h+16), color.RGBA{pix[i*4+2], pix[i*4+1], pix[i*4], 255})
			}
		}
		f, err := os.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	front := call(user32, "GetForegroundWindow")
	s := &surgeryTool{corner: "bottom-right", view: views[0], area: rect{-9000, -9000, -8000, -8300}}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { s.overlay(stop); close(done) }()
	time.Sleep(700 * time.Millisecond)
	name, _ := windows.UTF16PtrFromString("GrowRouteOverlay")
	var hwnd uintptr
	for next := uintptr(0); ; { // our own box, not the one of a running GrowRoute
		if next = call(user32, "FindWindowExW", 0, next, uintptr(unsafe.Pointer(name)), 0); next == 0 {
			break
		}
		var pid uint32
		call(user32, "GetWindowThreadProcessId", next, uintptr(unsafe.Pointer(&pid)))
		if pid == windows.GetCurrentProcessId() && call(user32, "IsWindowVisible", next) != 0 {
			hwnd = next
		}
	}
	var r rect
	call(user32, "GetWindowRect", hwnd, uintptr(unsafe.Pointer(&r)))
	if hwnd == 0 || call(user32, "IsWindowVisible", hwnd) == 0 || r.R > -8000 || r.B > -8300 || r.R < -8100 || r.R-r.L < overlayW {
		t.Errorf("overlay window %x at %+v", hwnd, r)
	}
	if hwnd != 0 && call(user32, "GetForegroundWindow") == hwnd && front != hwnd {
		t.Error("the overlay took the focus")
	}
	s.mu.Lock()
	s.view = core.SurgeryView{}
	s.mu.Unlock()
	time.Sleep(400 * time.Millisecond)
	if call(user32, "IsWindowVisible", hwnd) != 0 {
		t.Error("the overlay stayed after the surgery")
	}
	close(stop)
	<-done
}

// How long one look at a full HD game takes.
func BenchmarkRead(b *testing.B) {
	runtime.LockOSThread()
	r, err := newReader()
	if err != nil {
		b.Skip(err)
	}
	pix := make([]byte, 1920*1080*4)
	for i := range pix {
		pix[i] = byte(i / 4 % 1920 / 9)
	}
	for b.Loop() {
		if _, _, err := r.read(pix, 1920, 1080); err != nil {
			b.Fatal(err)
		}
	}
}

// The highlight must leave the button itself visible, move without jumps and stay cheap.
// Set GROWROUTE_RING_PNG to a file name to get a picture of some frames.
func TestRing(t *testing.T) {
	const size, pad = 64, 64*6/10 + 12
	const w = size + 2*pad
	bits := make([]byte, w*w*4)
	start := time.Now()
	for i := range 20 {
		paintRing(bits, w, w, pad, i%2 == 0, float64(i)/10)
		for y := pad + 4; y < pad+size-4; y++ { // the corners are round
			for x := pad + 4; x < pad+size-4; x++ {
				if a := bits[(y*w+x)*4+3]; a > 0 {
					t.Fatalf("covers the button at %d,%d (%d)", x-pad, y-pad, a)
				}
			}
		}
	}
	t.Log("one frame:", time.Since(start)/20)
	r := ring{from: rect{0, 0, 64, 64}, to: rect{200, 0, 264, 64}, moved: time.Now()}
	last := int32(0)
	for ms := 0; ms <= 240; ms += 40 {
		at := r.at(r.moved.Add(time.Duration(ms) * time.Millisecond))
		if at.L < last {
			t.Errorf("moved back to %d", at.L)
		}
		last = at.L
	}
	if last != 200 {
		t.Errorf("ended at %d", last)
	}
	name := os.Getenv("GROWROUTE_RING_PNG")
	if name == "" {
		return
	}
	icon := func(file string) image.Image {
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}(os.Getenv("GROWROUTE_RING_ICON"))
	out := image.NewRGBA(image.Rect(0, 0, w*6, w))
	for n := range 6 {
		paintRing(bits, w, w, pad, n > 3, []float64{0, 0.3, 0.55, 0.85, 0.1, 0.33}[n])
		for y := range w {
			for x := range w {
				c := color.RGBA{58, 104, 132, 255}
				if x >= pad && x < pad+size && y >= pad && y < pad+size {
					b := icon.Bounds()
					r, g, bl, a := icon.At((x-pad)*b.Dx()/size, (y-pad)*b.Dy()/size).RGBA()
					if a > 0x8000 {
						c = color.RGBA{byte(r >> 8), byte(g >> 8), byte(bl >> 8), 255}
					}
				}
				p := bits[(y*w+x)*4:]
				k := 255 - int(p[3])
				out.Set(n*w+x, y, color.RGBA{byte(int(c.R)*k/255 + int(p[2])), byte(int(c.G)*k/255 + int(p[1])), byte(int(c.B)*k/255 + int(p[0])), 255})
			}
		}
	}
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, out); err != nil {
		t.Fatal(err)
	}
}

// Reads real screenshots, marks the button to press and saves the result. The pictures are not part of the
// project: name a folder of jpg files in GROWROUTE_SHOTS.
func TestRealShots(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(os.Getenv("GROWROUTE_SHOTS"), "*.jpg"))
	if os.Getenv("GROWROUTE_SHOTS") == "" {
		t.Skip("no folder given")
	}
	runtime.LockOSThread()
	r, err := newReader()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		out := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(out, out.Rect, img, img.Bounds().Min, draw.Src)
		pix := make([]byte, len(out.Pix))
		for i := 0; i < len(pix); i += 4 {
			pix[i], pix[i+1], pix[i+2], pix[i+3] = out.Pix[i+2], out.Pix[i+1], out.Pix[i], 255
		}
		text, words, err := r.read(pix, w, h)
		if err != nil {
			t.Fatal(err)
		}
		tray := core.Tray(words)
		var tr core.SurgeryTracker
		v := tr.Read(text, tray, time.Now())
		names := []string{}
		for n := range tray {
			names = append(names, n)
		}
		at, ok := tray[v.Advice.Tool]
		t.Logf("%s\n  text %s\n  buttons %v\n  advice %+v, button found %v %v", filepath.Base(file), text, names, v.Advice, ok, at)
		if ok {
			pad := int(at.W)*6/10 + 12
			rw, rh := int(at.W)+2*pad, int(at.H)+2*pad
			bits := make([]byte, rw*rh*4)
			paintRing(bits, rw, rh, pad, v.Advice.Urgent, 0.4)
			layer := image.NewRGBA(image.Rect(0, 0, rw, rh))
			for i := 0; i < len(bits); i += 4 {
				layer.Pix[i], layer.Pix[i+1], layer.Pix[i+2], layer.Pix[i+3] = bits[i+2], bits[i+1], bits[i], bits[i+3]
			}
			draw.Draw(out, layer.Rect.Add(image.Pt(int(at.X)-pad, int(at.Y)-pad)), layer, image.Point{}, draw.Over)
		}
		g, err := os.Create(file + ".out.png")
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(g, out); err != nil {
			t.Fatal(err)
		}
		g.Close()
	}
}

// Reads pictures of quest windows, named by a folder of jpg files in GROWROUTE_QUESTS.
func TestQuestShots(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(os.Getenv("GROWROUTE_QUESTS"), "*.jpg"))
	if os.Getenv("GROWROUTE_QUESTS") == "" {
		t.Skip("no folder given")
	}
	runtime.LockOSThread()
	r, err := newReader()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		out := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(out, out.Rect, img, img.Bounds().Min, draw.Src)
		pix := make([]byte, len(out.Pix))
		for i := 0; i < len(pix); i += 4 {
			pix[i], pix[i+1], pix[i+2], pix[i+3] = out.Pix[i+2], out.Pix[i+1], out.Pix[i], 255
		}
		text, _, err := r.read(pix, w, h)
		if err != nil {
			t.Fatal(err)
		}
		tool := &surgeryTool{}
		app, err := core.New(core.Config{DataFS: os.DirFS("data"), UIFS: os.DirFS("ui"), Offline: true, Surgery: questCatcher{tool}})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "http://127.0.0.1/api/today", strings.NewReader(`{"do":"read","on":true}`))
		req.Header.Set("X-Token", app.Token())
		app.Handler().ServeHTTP(httptest.NewRecorder(), req)
		tool.quests(text)
		view := tool.quests(text)
		req = httptest.NewRequest("GET", "http://127.0.0.1/api/today", nil)
		req.Header.Set("X-Token", app.Token())
		rec := httptest.NewRecorder()
		app.Handler().ServeHTTP(rec, req)
		t.Logf("%s\n text %s\n box %+v\n list %s", filepath.Base(file), text, view, rec.Body)
	}
}

// questCatcher keeps the reading function without watching the screen.
type questCatcher struct{ *surgeryTool }

func (q questCatcher) SetQuests(see func(string) core.SurgeryView) error { q.quests = see; return nil }

// The watching must start and end with what needs it.
func TestModes(t *testing.T) {
	s := &surgeryTool{corner: "top-left"}
	running := func() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.stop != nil }
	if err := s.SetQuests(func(string) core.SurgeryView { return core.SurgeryView{} }); err != nil {
		t.Skip("no text recognition here:", err)
	}
	if err := s.Set(true, ""); err != nil || !running() {
		t.Fatal("not running", err)
	}
	_ = s.SetQuests(nil)
	if !running() {
		t.Error("stopped although surgery help is on")
	}
	_ = s.SetHelp("villains", &core.FightReader{}, "top-right")
	_ = s.Set(false, "")
	if on, _ := s.Help("villains"); !on || !running() {
		t.Error("stopped although villain help is on")
	}
	_ = s.SetHelp("villains", nil, "")
	s.mu.Lock()
	s.world, s.until = "TEST", time.Now().Add(-time.Second) // over
	s.mu.Unlock()
	_ = s.Set(false, "")
	for range 50 {
		if !running() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Error("still running with nothing to do")
}

// Reads real pictures of villain fights, marks the card and saves the result. Name a folder of jpg files in
// GROWROUTE_FIGHTS. The pictures are not part of the project.
func TestFightShots(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(os.Getenv("GROWROUTE_FIGHTS"), "*.jpg"))
	if os.Getenv("GROWROUTE_FIGHTS") == "" {
		t.Skip("no folder given")
	}
	runtime.LockOSThread()
	r, err := newReader()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		out := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(out, out.Rect, img, img.Bounds().Min, draw.Src)
		pix := make([]byte, len(out.Pix))
		for i := 0; i < len(pix); i += 4 {
			pix[i], pix[i+1], pix[i+2], pix[i+3] = out.Pix[i+2], out.Pix[i+1], out.Pix[i], 255
		}
		text, words, err := r.read(pix, w, h)
		if err != nil {
			t.Fatal(err)
		}
		var fights core.FightReader
		start := time.Now()
		fights.Read(text, words, picture(pix, w, h), start)
		v, at, ok, _ := fights.Read(text, words, picture(pix, w, h), start)
		if !v.Found {
			continue
		}
		t.Logf("%s in %v: %s: %s | %s | %s | %v", filepath.Base(file), time.Since(start), v.Label, v.Advice.Tool, v.Advice.Why, v.Facts, ok)
		if v.Advice.Tool == "Unknown villain" {
			t.Log(text)
		}
		if !ok {
			continue
		}
		pad := int(at.W)*6/10 + 12
		rw, rh := int(at.W)+2*pad, int(at.H)+2*pad
		bits := make([]byte, rw*rh*4)
		paintRing(bits, rw, rh, pad, v.Advice.Urgent, 0.4)
		layer := image.NewRGBA(image.Rect(0, 0, rw, rh))
		for i := 0; i < len(bits); i += 4 {
			layer.Pix[i], layer.Pix[i+1], layer.Pix[i+2], layer.Pix[i+3] = bits[i+2], bits[i+1], bits[i], bits[i+3]
		}
		draw.Draw(out, layer.Rect.Add(image.Pt(int(at.X)-pad, int(at.Y)-pad)), layer, image.Point{}, draw.Over)
		g, err := os.Create(file + ".out.png")
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(g, out); err != nil {
			t.Fatal(err)
		}
		g.Close()
	}
}

// A notice must start the watching, wait until the game is in front, and go away when it is taken back.
func TestNotice(t *testing.T) {
	s := &surgeryTool{corner: "top-left"}
	count := func() (int, bool) { s.mu.Lock(); defer s.mu.Unlock(); return len(s.notices), s.stop != nil }
	v := core.SurgeryView{Found: true, Label: "READY", Advice: core.Advice{Tool: "Dirt trees"}}
	s.Notice("t1", v)
	s.Notice("t1", v)
	s.Notice("t2", v)
	if n, on := count(); n != 2 || !on {
		t.Fatal(n, on)
	}
	s.Notice("t1", core.SurgeryView{})
	s.Notice("t2", core.SurgeryView{})
	if n, on := count(); n != 0 || on {
		t.Error("still there:", n, on)
	}
	// The watching also ends by itself after the last message.
	s.Notice("t3", v)
	s.mu.Lock()
	s.notices = nil
	s.mu.Unlock()
	for range 40 {
		if _, on := count(); !on {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Error("still watching for nothing")
}
