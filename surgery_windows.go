package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"growroute/core"
)

// Surgery help on Windows. It takes a picture of the game window, lets Windows' own text recognition
// read it, and shows the next step in a click-through overlay. It never sends input to the game.

var (
	gdi32   = windows.NewLazySystemDLL("gdi32.dll")
	combase = windows.NewLazySystemDLL("combase.dll")
)

// The mark below keeps everything that Windows writes to off the stack, which Go may move during the call.
//
//go:uintptrescapes
func call(dll *windows.LazyDLL, name string, args ...uintptr) uintptr {
	r, _, _ := dll.NewProc(name).Call(args...)
	return r
}

type rect struct{ L, T, R, B int32 }

// ---- text recognition ----

type comObj struct{ vt *[32]uintptr }

//go:uintptrescapes
func (o *comObj) call(slot int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.vt[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(r) < 0 {
		return syscall.Errno(r)
	}
	return nil
}

func (o *comObj) release() {
	if o != nil {
		_ = o.call(2)
	}
}

func factory(class, iid string) (*comObj, error) {
	s, err := windows.UTF16FromString(class)
	if err != nil {
		return nil, err
	}
	id, err := windows.GUIDFromString(iid)
	if err != nil {
		return nil, err
	}
	var h uintptr
	if r := call(combase, "WindowsCreateString", uintptr(unsafe.Pointer(&s[0])), uintptr(len(s)-1), uintptr(unsafe.Pointer(&h))); int32(r) < 0 {
		return nil, syscall.Errno(r)
	}
	defer call(combase, "WindowsDeleteString", h)
	var o *comObj
	if r := call(combase, "RoGetActivationFactory", h, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&o))); int32(r) < 0 {
		return nil, syscall.Errno(r)
	}
	return o, nil
}

type reader struct{ engine, bitmaps, buffers *comObj }

func newReader() (*reader, error) {
	call(combase, "RoInitialize", 1)
	r := &reader{}
	statics, err := factory("Windows.Media.Ocr.OcrEngine", "{5bffa85a-3384-3540-9940-699120d428a8}")
	if err != nil {
		return nil, err
	}
	defer statics.release()
	if err = statics.call(10, uintptr(unsafe.Pointer(&r.engine))); err != nil {
		return nil, err
	}
	if r.engine == nil {
		return nil, errors.New("Windows has no text recognition for your language")
	}
	if r.bitmaps, err = factory("Windows.Graphics.Imaging.SoftwareBitmap", "{df0385db-672f-4a9d-806e-c2442f343e86}"); err != nil {
		return nil, err
	}
	r.buffers, err = factory("Windows.Security.Cryptography.CryptographicBuffer", "{320b7e22-3cb0-4cdf-8663-1d28910065eb}")
	return r, err
}

// read returns the text and the places of the words in a picture of w by h pixels, 4 bytes each.
func (r *reader) read(pix []byte, w, h int) (string, []core.Word, error) {
	var buf, bmp, op, info, res *comObj
	defer func() {
		for _, o := range []*comObj{res, info, op, bmp, buf} {
			o.release()
		}
	}()
	if err := r.buffers.call(9, uintptr(len(pix)), uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&buf))); err != nil {
		return "", nil, err
	}
	if err := r.bitmaps.call(9, uintptr(unsafe.Pointer(buf)), 87, uintptr(w), uintptr(h), uintptr(unsafe.Pointer(&bmp))); err != nil {
		return "", nil, err
	}
	if err := r.engine.call(6, uintptr(unsafe.Pointer(bmp)), uintptr(unsafe.Pointer(&op))); err != nil {
		return "", nil, err
	}
	id, _ := windows.GUIDFromString("{00000036-0000-0000-C000-000000000046}")
	if err := op.call(0, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&info))); err != nil {
		return "", nil, err
	}
	var status int32
	for range 500 {
		if err := info.call(7, uintptr(unsafe.Pointer(&status))); err != nil {
			return "", nil, err
		}
		if status != 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status != 1 {
		return "", nil, errors.New("reading the screen failed")
	}
	if err := op.call(8, uintptr(unsafe.Pointer(&res))); err != nil {
		return "", nil, err
	}
	var lines []string
	var words []core.Word
	err := res.each(6, func(line *comObj) error {
		text, err := line.text(7)
		if err != nil {
			return err
		}
		lines = append(lines, text)
		return line.each(6, func(word *comObj) error {
			var box [4]float32
			if err := word.call(6, uintptr(unsafe.Pointer(&box))); err != nil {
				return err
			}
			text, err := word.text(7)
			words = append(words, core.Word{Text: text, Line: len(lines), X: float64(box[0]), Y: float64(box[1]), W: float64(box[2]), H: float64(box[3])})
			return err
		})
	})
	return strings.Join(lines, " "), words, err
}

// each runs do for the objects of the list that slot returns.
func (o *comObj) each(slot int, do func(*comObj) error) error {
	var list *comObj
	if err := o.call(slot, uintptr(unsafe.Pointer(&list))); err != nil {
		return err
	}
	defer list.release()
	var n uint32
	if err := list.call(7, uintptr(unsafe.Pointer(&n))); err != nil {
		return err
	}
	for i := range n {
		var item *comObj
		if err := list.call(6, uintptr(i), uintptr(unsafe.Pointer(&item))); err != nil {
			return err
		}
		err := do(item)
		item.release()
		if err != nil {
			return err
		}
	}
	return nil
}

// text returns the string of a slot.
func (o *comObj) text(slot int) (string, error) {
	var h uintptr
	if err := o.call(slot, uintptr(unsafe.Pointer(&h))); err != nil {
		return "", err
	}
	defer call(combase, "WindowsDeleteString", h)
	var n uint32
	raw := call(combase, "WindowsGetStringRawBuffer", h, uintptr(unsafe.Pointer(&n)))
	if n == 0 {
		return "", nil
	}
	return windows.UTF16ToString(unsafe.Slice(*(**uint16)(unsafe.Pointer(&raw)), n)), nil
}

// ---- picture of the game ----

type bitmapInfo struct {
	Size         uint32
	W, H         int32
	Planes, Bits uint16
	Compression  uint32
	Image        uint32
	XPels, YPels int32
	Used, Import uint32
	_            [4]uint32
}

// grab copies a part of the screen, enlarged if the text would be small.
func grab(area rect) (pix []byte, w, h int) {
	pix, w, h, _ = grabScaled(area)
	return pix, w, h
}

func grabScaled(area rect) (pix []byte, w, h, scale int) {
	aw, ah := int(area.R-area.L), int(area.B-area.T)
	scale = 1
	if ah < 560 && aw <= 1100 { // only a small window has text too small to read; enlarging costs 3 times the time
		scale = 2
	}
	w, h = aw*scale, ah*scale
	if w <= 0 || h <= 0 {
		return nil, 0, 0, 1
	}
	shots.Lock()
	defer shots.Unlock()
	bits := shots.ready(w, h)
	if bits == nil {
		return nil, 0, 0, 1
	}
	screen := call(user32, "GetDC", 0)
	defer call(user32, "ReleaseDC", 0, screen)
	const srcCopy = 0x00CC0020
	var done uintptr
	if scale == 1 {
		done = call(gdi32, "BitBlt", shots.dc, 0, 0, uintptr(w), uintptr(h), screen, uintptr(area.L), uintptr(area.T), srcCopy)
	} else {
		call(gdi32, "SetStretchBltMode", shots.dc, 4)
		done = call(gdi32, "StretchBlt", shots.dc, 0, 0, uintptr(w), uintptr(h), screen, uintptr(area.L), uintptr(area.T), uintptr(aw), uintptr(ah), srcCopy)
	}
	if done == 0 {
		return nil, 0, 0, 1
	}
	call(gdi32, "GdiFlush")
	pix = make([]byte, w*h*4)
	copy(pix, unsafe.Slice((*byte)(bits), len(pix)))
	for i := 3; i < len(pix); i += 4 {
		pix[i] = 255
	}
	return pix, w, h, scale
}

// shots keeps one picture buffer, so that every look does not make a new one: that alone took 40 ms.
var shots shotBuffer

type shotBuffer struct {
	sync.Mutex
	dc, bmp, old uintptr
	bits         unsafe.Pointer
	w, h         int
}

func (b *shotBuffer) ready(w, h int) unsafe.Pointer {
	if b.bmp != 0 && b.w == w && b.h == h {
		return b.bits
	}
	if b.dc == 0 {
		screen := call(user32, "GetDC", 0)
		b.dc = call(gdi32, "CreateCompatibleDC", screen)
		call(user32, "ReleaseDC", 0, screen)
		if b.dc == 0 {
			return nil
		}
	}
	if b.bmp != 0 {
		call(gdi32, "SelectObject", b.dc, b.old)
		call(gdi32, "DeleteObject", b.bmp)
		b.bmp = 0
	}
	bi := bitmapInfo{Size: 40, W: int32(w), H: int32(-h), Planes: 1, Bits: 32}
	var bits unsafe.Pointer
	bmp := call(gdi32, "CreateDIBSection", b.dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return nil
	}
	b.bmp, b.bits, b.w, b.h = bmp, bits, w, h
	b.old = call(gdi32, "SelectObject", b.dc, bmp)
	return bits
}

// findGame returns the game's window, 0 if it is not open.
func findGame() (hwnd uintptr) {
	title, _ := windows.UTF16PtrFromString("Growtopia")
	for { // a folder can have the same title
		hwnd = call(user32, "FindWindowExW", 0, hwnd, 0, uintptr(unsafe.Pointer(title)))
		if hwnd == 0 || isGame(hwnd) {
			return hwnd
		}
	}
}

// gameWindow returns the game's window if it is the one in front.
func gameWindow() (area rect, open, front bool) {
	hwnd := findGame()
	if hwnd == 0 {
		return area, false, false
	}
	if call(user32, "GetForegroundWindow") != hwnd {
		return area, true, false
	}
	var at struct{ X, Y int32 }
	call(user32, "GetClientRect", hwnd, uintptr(unsafe.Pointer(&area)))
	call(user32, "ClientToScreen", hwnd, uintptr(unsafe.Pointer(&at)))
	area = rect{at.X, at.Y, at.X + area.R, at.Y + area.B}
	return area, true, area.R-area.L > 200 && area.B-area.T > 200
}

func isGame(hwnd uintptr) bool {
	var pid uint32
	call(user32, "GetWindowThreadProcessId", hwnd, uintptr(unsafe.Pointer(&pid)))
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(p)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(p, 0, &buf[0], &n) != nil {
		return false
	}
	return strings.EqualFold(filepath.Base(windows.UTF16ToString(buf[:n])), "growtopia.exe")
}

// ---- the tool ----

type surgeryTool struct {
	mu      sync.Mutex
	on      bool // surgery help
	helpers []*helping
	quests  func(string) core.SurgeryView
	world   string // a world name to show, until then
	until   time.Time
	notices []notice // to be shown, the first one first
	game    bool
	corner  string
	surgery core.SurgeryView // what the app shows
	view    core.SurgeryView // what the box shows
	area    rect
	spot    rect // the button to press, empty if it was not found
	stop    chan struct{}
	wake    chan struct{} // tells the box that there is something new to show; nil in some tests
	readErr error         // why the screen cannot be read
	joining sync.Mutex    // one journey at a time
	auto    []*watching   // helpers that notice by themselves
	asking  *watching     // the one the box asks about
	answer  func(id, choice string)
	sound   bool // beep at each new step
	big     bool // a larger box
}

func newSurgeryTool() core.SurgeryTool {
	return &surgeryTool{corner: "top-left", wake: make(chan struct{}, 1)}
}

func (s *surgeryTool) State() (bool, bool, string, core.SurgeryView) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.on, s.game, s.corner, s.surgery
}

// run starts the watching if something needs it, and ends it if nothing does. The caller holds s.mu.
func (s *surgeryTool) run() {
	switch need := s.on || len(s.helpers) > 0 || len(s.auto) > 0 || s.quests != nil || s.world != "" || len(s.notices) > 0; {
	case need && s.stop == nil:
		ready := make(chan error, 1)
		s.stop = make(chan struct{})
		go s.watch(s.stop, ready)
		s.readErr = <-ready
		go s.overlay(s.stop)
	case !need && s.stop != nil:
		close(s.stop)
		s.stop, s.game, s.view, s.spot = nil, false, core.SurgeryView{}, rect{}
	}
}

func (s *surgeryTool) Set(on bool, corner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if corner != "" {
		s.corner = corner
	}
	s.on, s.surgery = on, core.SurgeryView{}
	s.run()
	if on && s.readErr != nil {
		s.on = false
		s.run()
		return s.readErr
	}
	return nil
}

// helping is a helper that is switched on.
type helping struct {
	id   string
	h    core.Helper
	view core.SurgeryView
}

func (s *surgeryTool) SetHelp(id string, h core.Helper, corner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if corner != "" {
		s.corner = corner
	}
	drop := func() {
		s.helpers = slices.DeleteFunc(slices.Clone(s.helpers), func(x *helping) bool { return x.id == id })
	}
	drop()
	if h != nil {
		s.helpers = append(s.helpers, &helping{id: id, h: h})
	}
	s.run()
	if h != nil && s.readErr != nil {
		drop()
		s.run()
		return s.readErr
	}
	return nil
}

func (s *surgeryTool) Help(id string) (bool, core.SurgeryView) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.helpers {
		if x.id == id {
			return true, x.view
		}
	}
	return false, core.SurgeryView{}
}

func (s *surgeryTool) SetQuests(see func(string) core.SurgeryView) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quests = see
	s.run()
	if see != nil && s.readErr != nil {
		s.quests = nil
		s.run()
		return s.readErr
	}
	return nil
}

const worldTime = 2 * time.Minute

func (s *surgeryTool) ShowWorld(name string) error {
	hwnd := findGame()
	if name != "" && hwnd == 0 {
		return errors.New("Growtopia is not open")
	}
	s.mu.Lock()
	s.world, s.until = name, time.Now().Add(worldTime)
	s.run()
	s.mu.Unlock()
	if name != "" {
		if call(user32, "IsIconic", hwnd) != 0 {
			call(user32, "ShowWindow", hwnd, 9) // restore
		}
		call(user32, "SetForegroundWindow", hwnd)
	}
	return nil
}

type notice struct {
	id   string
	view core.SurgeryView
	left time.Duration // how long it stays on the screen
}

const noticeTime = 12 * time.Second

func (s *surgeryTool) Notice(id string, view core.SurgeryView) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notices = slices.DeleteFunc(s.notices, func(n notice) bool { return n.id == id })
	if view.Found && len(s.notices) < 20 {
		s.notices = append(s.notices, notice{id, view, noticeTime})
		call(user32, "MessageBeep", 0x40)
	}
	s.run()
}

func worldView(name string) core.SurgeryView {
	return core.SurgeryView{Found: true, Label: "GO TO THIS WORLD", Advice: core.Advice{Tool: name,
		Why: "Press Enter and type /warp " + name}, Facts: "No Super Supporter? Type it in the world menu"}
}

// spotKeeper keeps the ring still: it only follows clear moves and survives a missed reading.
type spotKeeper struct {
	at   rect
	tool string
	seen time.Time
}

func (k *spotKeeper) follow(tool string, at rect, ok bool, now time.Time) {
	switch {
	case ok:
		if tool != k.tool || abs32(at.L-k.at.L) > 5 || abs32(at.T-k.at.T) > 5 || abs32(at.R-k.at.R) > 5 {
			k.at = at
		}
		k.tool, k.seen = tool, now
	case tool != k.tool || now.Sub(k.seen) > time.Second:
		k.at, k.tool = rect{}, tool
	}
}

func picture(pix []byte, w, h int) core.Picture {
	return core.Picture{W: w, H: h, Luma: func(x, y int) int {
		p := pix[(y*w+x)*4:]
		return (int(p[2])*3 + int(p[1])*6 + int(p[0])) / 10
	}}
}

func colors(pix []byte, w int) func(x, y int) (r, g, b uint8) {
	return func(x, y int) (r, g, b uint8) {
		p := pix[(y*w+x)*4:]
		return p[2], p[1], p[0]
	}
}

func (s *surgeryTool) watch(stop chan struct{}, ready chan error) {
	runtime.LockOSThread() // the thread ends with this goroutine
	r, err := newReader()
	if err != nil {
		r = nil // a world name can still be shown
	}
	ready <- err
	var (
		reader core.SurgeryReader
		spot   spotKeeper
		quick  bool   // the last look was a quick second look
		step   string // the step that was shown, to beep when it changes
		away   int
	)
	for {
		s.mu.Lock()
		if s.world != "" && time.Now().After(s.until) {
			s.world = ""
		}
		s.run() // ends the watching if the last message is over
		on, helpers, quests, world, auto := s.on, s.helpers, s.quests, s.world, len(s.auto) > 0
		s.mu.Unlock()
		wait := 1500 * time.Millisecond // no surgery: look less often
		area, open, front := gameWindow()
		surgery, view, fresh := core.SurgeryView{}, core.SurgeryView{}, true
		views := make([]core.SurgeryView, len(helpers))
		if !on {
			reader = core.SurgeryReader{}
		}
		if front && r != nil && (on || len(helpers) > 0 || auto || quests != nil) {
			away = 0
			pix, w, h, scale := grabScaled(area)
			var (
				text  string
				words []core.Word
				err   error
			)
			if len(pix) > 0 {
				text, words, err = r.read(pix, w, h)
			}
			if len(pix) == 0 || err != nil {
				fresh, wait = false, 300*time.Millisecond
			}
			now, again := time.Now(), false
			place := func(p core.Spot) rect {
				n := func(v float64) int32 { return int32(v/float64(scale) + 0.5) }
				return rect{area.L + n(p.X), area.T + n(p.Y), area.L + n(p.X+p.W), area.T + n(p.Y+p.H)}
			}
			if fresh && on {
				tray := core.Tray(words)
				surgery, again = reader.Read(text, tray, now)
				if surgery.Found {
					wait = helpWait
				}
				if surgery.Found {
					tool := surgery.Advice.Tool
					p, ok := tray[tool]
					spot.follow(tool, place(p), ok, now)
				}
			}
			view = surgery
			if fresh && len(helpers) > 0 {
				look := core.Screen{Text: text, Words: words, Pic: picture(pix, w, h), RGB: colors(pix, w), Now: now}
				for i, x := range helpers {
					if view.Found { // only one thing can be on the screen
						break
					}
					v, mark, ok, more := x.h.Look(look)
					again = again || more
					if v.Found {
						views[i], view, wait = v, v, helpWait
						spot.follow(x.id+v.Advice.Tool, place(mark), ok, now)
					}
				}
			}
			if fresh && !view.Found && auto {
				look := core.Screen{Text: text, Words: words, Pic: picture(pix, w, h), RGB: colors(pix, w), Now: now}
				v, mark, ok, more := s.lookAuto(look, helpers)
				again = again || more
				if v.Found {
					view, wait = v, helpWait
					if v.Ask {
						spot = spotKeeper{}
					} else {
						spot.follow("auto"+v.Label+v.Advice.Tool, place(mark), ok, now)
					}
				}
			}
			// One quick second look confirms a change; more in a row would read the screen nonstop while
			// something on it keeps moving, such as the bubbles in a chemsynth.
			if quick = again && !quick; quick {
				wait = 30 * time.Millisecond
			}
			if fresh && view.Found && !view.Ask {
				s.mu.Lock()
				sound := s.sound
				s.mu.Unlock()
				if next := stepKey(view, spot.at); next != step {
					if sound {
						go beep(view.Advice.Urgent)
					}
					step = next
				}
			} else if fresh {
				step = ""
			}
			if fresh && !view.Found {
				spot = spotKeeper{}
			}
			if fresh && !view.Found && quests != nil {
				if view = quests(text); view.Found {
					wait = min(wait, 700*time.Millisecond)
				}
			}
		} else if front {
			away, wait = 0, 500*time.Millisecond
		} else {
			// The game can lose the focus for a blink, for example to a notification.
			away++
			fresh, wait = away > 2 || !open, 250*time.Millisecond
			if fresh {
				spot, wait = spotKeeper{}, 700*time.Millisecond
			}
		}
		if front && fresh && !view.Found {
			s.mu.Lock()
			if len(s.notices) > 0 {
				n := &s.notices[0]
				view, wait = n.view, min(wait, 500*time.Millisecond)
				if n.left -= wait; n.left <= 0 {
					s.notices = s.notices[1:]
				}
			}
			s.mu.Unlock()
		}
		if front && !view.Found && world != "" {
			view, wait = worldView(world), min(wait, 500*time.Millisecond)
		}
		s.mu.Lock()
		select {
		case <-stop:
			s.mu.Unlock()
			return
		default:
		}
		s.game = open
		if fresh {
			if view != s.view || spot.at != s.spot {
				select {
				case s.wake <- struct{}{}:
				default:
				}
			}
			s.surgery, s.view, s.area, s.spot = surgery, view, area, spot.at
			for i, x := range helpers {
				x.view = views[i]
			}
		}
		s.mu.Unlock()
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
	}
}

func abs32(n int32) int32 { return max(n, -n) }

// helpWait is the time between looks while a helper helps: short, so that a new step shows within about a
// quarter of a second. One look takes about 75 ms, so this keeps it under half of one processor core.
const helpWait = 100 * time.Millisecond

func (s *surgeryTool) GameOpen() bool { return findGame() != 0 }

func (s *surgeryTool) SetStyle(sound, big bool) {
	s.mu.Lock()
	s.sound, s.big = sound, big
	s.mu.Unlock()
}

// stepKey names the step that is shown. Numbers are left out, so that a countdown such as "Milk in 17s" is one
// step; the place of the ring is in, so that the same tool on another tank is a new step.
func stepKey(v core.SurgeryView, at rect) string {
	keep := func(r rune) rune {
		if r >= '0' && r <= '9' {
			return -1
		}
		return r
	}
	return v.Label + "|" + strings.Map(keep, v.Advice.Tool) + "|" + fmt.Sprint(at.L/24, at.T/24)
}

// beep is short and soft; an urgent step beeps twice, higher.
func beep(urgent bool) {
	if urgent {
		call(kernel, "Beep", 1320, 70)
		time.Sleep(50 * time.Millisecond)
		call(kernel, "Beep", 1320, 70)
		return
	}
	call(kernel, "Beep", 880, 60)
}

// ---- the overlay ----

const overlayW, overlayH = 340, 104

type overlayPaint struct {
	view core.SurgeryView
	dpi  int
}

// overlayClicks hears which button of a question was clicked.
var overlayClicks = make(chan int, 4)

var painting overlayPaint // only used on the overlay's thread

func overlayProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x0F: // WM_PAINT
		paintOverlay(hwnd)
		return 0
	case 0x14: // WM_ERASEBKGND
		return 1
	case 0x84: // WM_NCHITTEST: clicks go to the game, unless the box asks something
		if painting.view.Ask {
			return 1
		}
		return ^uintptr(0)
	case 0x21: // WM_MOUSEACTIVATE: a click does not take the keyboard from the game
		return 3
	case 0x202: // WM_LBUTTONUP
		if painting.view.Ask {
			var r rect
			call(user32, "GetClientRect", hwnd, uintptr(unsafe.Pointer(&r)))
			if x := int32(int16(lp & 0xFFFF)); r.R > 0 {
				select {
				case overlayClicks <- int(min(2, max(0, x*3/r.R))):
				default:
				}
			}
		}
		return 0
	}
	return call(user32, "DefWindowProcW", hwnd, msg, wp, lp)
}

var overlayCallback = sync.OnceValue(func() uintptr { return windows.NewCallback(overlayProc) })

type wndClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	IconSm                             uintptr
}

type winMsg struct {
	Hwnd    uintptr
	Msg     uint32
	W, L    uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

func (s *surgeryTool) overlay(stop chan struct{}) {
	runtime.LockOSThread()
	inst, _, _ := modHdl.Call(0)
	name, _ := windows.UTF16PtrFromString("GrowRouteOverlay")
	wc := wndClass{Proc: overlayCallback(), Instance: inst, Name: name}
	wc.Size = uint32(unsafe.Sizeof(wc))
	call(user32, "RegisterClassExW", uintptr(unsafe.Pointer(&wc)))
	const style = 0x80000 | 0x20 | 0x8 | 0x80 | 0x8000000 // layered, transparent, topmost, tool window, no activate
	hwnd := call(user32, "CreateWindowExW", style, uintptr(unsafe.Pointer(name)), 0, 0x80000000, 0, 0, 10, 10, 0, 0, inst, 0)
	if hwnd == 0 {
		return
	}
	defer call(user32, "DestroyWindow", hwnd)
	call(user32, "SetLayeredWindowAttributes", hwnd, 0, 242, 2)
	call(user32, "SetWindowDisplayAffinity", hwnd, 0x11) // keeps the overlay out of its own pictures
	ring := newRing(inst, name)
	defer ring.close()
	var place [4]int
	var raised time.Time
	shown, tick := false, 100*time.Millisecond
	for {
		select {
		case <-stop:
			return
		case <-time.After(tick):
		case <-s.wake: // something new: show it now
		}
		var m winMsg
		for call(user32, "PeekMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1) != 0 {
			call(user32, "DispatchMessageW", uintptr(unsafe.Pointer(&m)))
		}
	clicks:
		for {
			select {
			case b := <-overlayClicks:
				if painting.view.Ask {
					go s.answered(b)
				}
			default:
				break clicks
			}
		}
		s.mu.Lock()
		view, area, corner, spot := s.view, s.area, s.corner, s.spot
		s.mu.Unlock()
		// The box takes clicks only while it asks something.
		if style := call(user32, "GetWindowLongPtrW", hwnd, ^uintptr(19)); (style&0x20 == 0) != (view.Found && view.Ask) {
			call(user32, "SetWindowLongPtrW", hwnd, ^uintptr(19), style^0x20)
		}
		tick = 100 * time.Millisecond
		if !view.Found {
			spot = rect{}
		}
		if ring.draw(spot, view.Advice.Urgent, time.Now()) {
			tick = 33 * time.Millisecond // moving
		}
		if !view.Found {
			if shown {
				call(user32, "ShowWindow", hwnd, 0)
				shown = false
			}
			continue
		}
		dpi := max(int(call(user32, "GetDpiForWindow", hwnd)), 96)
		s.mu.Lock()
		if s.big {
			dpi = dpi * 4 / 3
		}
		s.mu.Unlock()
		w, h, gap := overlayW*dpi/96, overlayH*dpi/96, 14*dpi/96
		x, y := int(area.L)+gap, int(area.T)+gap
		if strings.HasSuffix(corner, "right") {
			x = int(area.R) - w - gap
		}
		if strings.HasPrefix(corner, "bottom") {
			y = int(area.B) - h - gap
		}
		view.Text = ""
		if next := (overlayPaint{view, dpi}); next != painting || !shown {
			painting = next
			call(user32, "InvalidateRect", hwnd, 0, 0)
		}
		// Touch the window only when needed: moving it all the time can make it flash over a game.
		if now := [4]int{x, y, w, h}; now != place || !shown || time.Since(raised) > 3*time.Second {
			if now[2] != place[2] || now[3] != place[3] {
				call(user32, "SetWindowRgn", hwnd, call(gdi32, "CreateRoundRectRgn", 0, 0, uintptr(w+1), uintptr(h+1), uintptr(gap), uintptr(gap)), 0)
			}
			place, raised = now, time.Now()
			call(user32, "SetWindowPos", hwnd, ^uintptr(0), uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0x10|0x40) // no activate, show
		}
		shown = true
	}
}

func paintOverlay(hwnd uintptr) {
	var ps [80]byte
	screen := call(user32, "BeginPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
	defer call(user32, "EndPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
	drawOverlay(screen, painting)
}

// drawOverlay draws the box on any device, so that a test can look at it.
func drawOverlay(screen uintptr, p overlayPaint) {
	d := p.dpi
	px := func(n int) int32 { return int32(n * d / 96) }
	w, h := px(overlayW), px(overlayH)
	dc := call(gdi32, "CreateCompatibleDC", screen)
	defer call(gdi32, "DeleteDC", dc)
	bmp := call(gdi32, "CreateCompatibleBitmap", screen, uintptr(w), uintptr(h))
	defer call(gdi32, "DeleteObject", bmp)
	call(gdi32, "SelectObject", dc, bmp)
	fill := func(r rect, bgr uintptr) {
		b := call(gdi32, "CreateSolidBrush", bgr)
		call(user32, "FillRect", dc, uintptr(unsafe.Pointer(&r)), b)
		call(gdi32, "DeleteObject", b)
	}
	call(gdi32, "SetBkMode", dc, 1)
	text := func(s, face string, size, weight int, bgr uintptr, r rect, flags uintptr) {
		f, _ := windows.UTF16PtrFromString(face)
		font := call(gdi32, "CreateFontW", uintptr(-px(size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(f)))
		old := call(gdi32, "SelectObject", dc, font)
		call(gdi32, "SetTextColor", dc, bgr)
		u, err := windows.UTF16FromString(s)
		if err == nil {
			call(user32, "DrawTextW", dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&r)), flags|0x800) // no prefix
		}
		call(gdi32, "SelectObject", dc, old)
		call(gdi32, "DeleteObject", font)
	}
	const panel, ink, soft, gold, red = 0x33231B, 0xF8F2EF, 0xD2BEB3, 0x5AC6F3, 0x6B7BFF // BGR
	accent, label := uintptr(gold), "NEXT STEP"
	if p.view.Advice.Urgent {
		accent, label = red, "DO THIS NOW"
	}
	if p.view.Label != "" {
		label = p.view.Label
	}
	const oneLine = 0x20 | 0x8000 // single line, end with dots
	fill(rect{0, 0, w, h}, panel)
	fill(rect{0, 0, px(6), h}, accent)
	text(label, "Segoe UI", 11, 700, accent, rect{px(20), px(8), w - px(12), px(24)}, oneLine)
	text(p.view.Advice.Tool, "Bahnschrift", 26, 600, ink, rect{px(20), px(21), w - px(12), px(52)}, oneLine)
	if p.view.Ask {
		for i, name := range [...]string{"Help", "Always", "Not now"} {
			l, r := px(20)+int32(i)*(w-px(32))/3, px(20)+int32(i+1)*(w-px(32))/3-px(8)
			color, ink2 := uintptr(0x4A372C), uintptr(ink)
			if i == 0 {
				color, ink2 = gold, panel
			}
			fill(rect{l, px(58), r, px(92)}, color)
			text(name, "Segoe UI", 14, 700, ink2, rect{l, px(58), r, px(92)}, 0x1|0x4|0x20) // centred
		}
		call(gdi32, "BitBlt", screen, 0, 0, uintptr(w), uintptr(h), dc, 0, 0, 0x00CC0020)
		return
	}
	text(p.view.Advice.Why, "Segoe UI", 13, 400, soft, rect{px(20), px(51), w - px(12), px(86)}, 0x10) // wrap
	text(p.view.Facts, "Segoe UI", 11, 400, accent, rect{px(20), px(86), w - px(12), h}, oneLine)
	call(gdi32, "BitBlt", screen, 0, 0, uintptr(w), uintptr(h), dc, 0, 0, 0x00CC0020)
}
