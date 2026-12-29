package main

import (
	"errors"
	"runtime"
	"time"
	"unsafe"

	"growroute/core"
)

// Goes to a world for players who switched this on: it brings the game to the front and types what the player
// would type. It looks at the screen first, because the menu and a world need different keys. Before every key
// it checks that the game is still in front, so that nothing is typed into another window.

type keyInput struct { // INPUT with a KEYBDINPUT
	Type     uint32
	_        uint32
	VK, Scan uint16
	Flags    uint32
	Time     uint32
	_        uint32
	Extra    uintptr
	_        [8]byte
}

type mouseInput struct { // INPUT with a MOUSEINPUT
	Type               uint32
	_                  uint32
	DX, DY             int32
	Data, Flags, Time_ uint32
	_                  uint32
	Extra              uintptr
}

const vkReturn, vkShift, vkBack, vkControl, vkMenu = 0x0D, 0x10, 0x08, 0x11, 0x12

func key(vk uint16, up bool) keyInput {
	k := keyInput{Type: 1, VK: vk, Scan: uint16(call(user32, "MapVirtualKeyW", uintptr(vk), 0))}
	if up {
		k.Flags = 2
	}
	return k
}

// keysFor gives the key presses for one letter on the keyboard the game uses.
func keysFor(c rune, layout uintptr) []keyInput {
	scan := uint16(call(user32, "VkKeyScanExW", uintptr(c), layout))
	if scan == 0xFFFF {
		return []keyInput{{Type: 1, Scan: uint16(c), Flags: 4}, {Type: 1, Scan: uint16(c), Flags: 4 | 2}} // as text
	}
	var held []uint16
	for bit, vk := range []uint16{vkShift, vkControl, vkMenu} {
		if scan>>8&(1<<bit) != 0 {
			held = append(held, vk)
		}
	}
	var out []keyInput
	for _, vk := range held {
		out = append(out, key(vk, false))
	}
	out = append(out, key(scan&0xFF, false), key(scan&0xFF, true))
	for _, vk := range held {
		out = append(out, key(vk, true))
	}
	return out
}

var errFocus = errors.New("Growtopia was not in front, so nothing more was typed")

func (s *surgeryTool) Join(name string) error {
	hwnd := findGame()
	if hwnd == 0 {
		return errors.New("Growtopia is not open")
	}
	if !s.joining.TryLock() {
		return errors.New("already on the way to a world")
	}
	defer s.joining.Unlock()
	if call(user32, "IsIconic", hwnd) != 0 {
		call(user32, "ShowWindow", hwnd, 9) // restore
	}
	call(user32, "SetForegroundWindow", hwnd)
	inFront := func() bool { return call(user32, "GetForegroundWindow") == hwnd }
	for i := 0; !inFront(); i++ {
		if i == 50 {
			return errFocus
		}
		time.Sleep(20 * time.Millisecond)
	}
	area, _, _ := gameWindow()
	type found struct {
		at          core.Place
		box, button rect
		err         error
	}
	seen := make(chan found, 1)
	go func() {
		runtime.LockOSThread()
		r, err := newReader()
		if err != nil {
			seen <- found{err: err}
			return
		}
		var f found
		for range 4 { // the window may still be coming up
			pix, w, h, scale := grabScaled(area)
			if len(pix) == 0 {
				time.Sleep(100 * time.Millisecond)
				continue
			}
			text, words, err := r.read(pix, w, h)
			if f.err = err; err == nil && text != "" {
				var box, button core.Spot
				f.at, box, button = core.WhereAmI(words, h)
				put := func(p core.Spot) rect {
					n := func(v float64) int32 { return int32(v / float64(scale)) }
					return rect{area.L + n(p.X), area.T + n(p.Y), area.L + n(p.X+p.W), area.T + n(p.Y+p.H)}
				}
				f.box, f.button = put(box), put(button)
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		seen <- f
	}()
	f := <-seen
	if f.err != nil {
		return f.err
	}
	if f.at == core.PlaceUnknown {
		return errors.New("I can't tell if you are in the menu or in a world. Close any window in the game and try again")
	}
	layout := call(user32, "GetKeyboardLayout", call(user32, "GetWindowThreadProcessId", hwnd, 0))
	press := func(keys []keyInput) error {
		if !inFront() {
			return errFocus
		}
		if call(user32, "SendInput", uintptr(len(keys)), uintptr(unsafe.Pointer(&keys[0])), unsafe.Sizeof(keys[0])) != uintptr(len(keys)) {
			return errors.New("Windows did not let the keys through")
		}
		time.Sleep(15 * time.Millisecond) // the game reads the keyboard once per picture
		return nil
	}
	tap := func(vk uint16) []keyInput { return []keyInput{key(vk, false), key(vk, true)} }
	click := func(b rect) error {
		if !inFront() {
			return errFocus
		}
		call(user32, "SetCursorPos", uintptr((b.L+b.R)/2), uintptr((b.T+b.B)/2))
		time.Sleep(30 * time.Millisecond)
		for _, flag := range []uint32{2, 4} { // left button down, up
			m := mouseInput{Flags: flag}
			call(user32, "SendInput", 1, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m))
			time.Sleep(30 * time.Millisecond)
		}
		return nil
	}
	text := name
	if f.at == core.PlaceMenu {
		if err := click(f.box); err != nil {
			return err
		}
		for range 24 { // what was in the box
			if err := press(tap(vkBack)); err != nil {
				return err
			}
		}
	} else {
		if err := press(tap(vkReturn)); err != nil { // opens the chat
			return err
		}
		time.Sleep(120 * time.Millisecond)
		text = "/warp " + name
	}
	for _, c := range text {
		if err := press(keysFor(c, layout)); err != nil {
			return err
		}
	}
	time.Sleep(60 * time.Millisecond)
	if f.at == core.PlaceMenu {
		return click(f.button)
	}
	return press(tap(vkReturn))
}
