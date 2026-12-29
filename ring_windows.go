package main

import (
	"math"
	"time"
	"unsafe"
)

// The animated frame around the button to press: a pulsing ring, a wave that runs outwards and an arrow
// that bobs above it. It glides from one button to the next. Clicks go through it.

type ring struct {
	hwnd     uintptr
	from, to rect
	moved    time.Time
	shown    bool
	dc, bmp  uintptr
	bits     []byte
	w, h     int
}

func newRing(inst uintptr, class *uint16) *ring {
	const style = 0x80000 | 0x20 | 0x8 | 0x80 | 0x8000000 // layered, transparent, topmost, tool window, no activate
	r := &ring{hwnd: call(user32, "CreateWindowExW", style, uintptr(unsafe.Pointer(class)), 0, 0x80000000, 0, 0, 10, 10, 0, 0, inst, 0)}
	call(user32, "SetWindowDisplayAffinity", r.hwnd, 0x11) // keeps the ring out of the pictures
	return r
}

func (r *ring) free() {
	if r.dc != 0 {
		call(gdi32, "DeleteDC", r.dc)
		call(gdi32, "DeleteObject", r.bmp)
	}
	r.dc, r.bmp, r.bits, r.w, r.h = 0, 0, nil, 0, 0
}

func (r *ring) close() {
	call(user32, "DestroyWindow", r.hwnd)
	r.free()
}

func (r *ring) at(now time.Time) rect {
	t := min(now.Sub(r.moved).Seconds()/0.22, 1)
	t = 1 - math.Pow(1-t, 3)
	mix := func(a, b int32) int32 { return a + int32(math.Round(float64(b-a)*t)) }
	return rect{mix(r.from.L, r.to.L), mix(r.from.T, r.to.T), mix(r.from.R, r.to.R), mix(r.from.B, r.to.B)}
}

// draw shows one frame around the spot and reports whether more are needed.
func (r *ring) draw(spot rect, urgent bool, now time.Time) bool {
	if r.hwnd == 0 {
		return false
	}
	if spot == (rect{}) {
		if r.shown {
			call(user32, "ShowWindow", r.hwnd, 0)
			r.shown = false
		}
		return false
	}
	if !r.shown {
		r.from, r.to, r.moved = spot, spot, now
	} else if spot != r.to {
		r.from, r.to, r.moved = r.at(now), spot, now
	}
	at := r.at(now)
	size := int(at.R - at.L)
	pad := size*6/10 + 12
	w, h := size+2*pad, int(at.B-at.T)+2*pad
	if w != r.w || h != r.h {
		r.free()
		screen := call(user32, "GetDC", 0)
		r.dc = call(gdi32, "CreateCompatibleDC", screen)
		call(user32, "ReleaseDC", 0, screen)
		bi := bitmapInfo{Size: 40, W: int32(w), H: int32(-h), Planes: 1, Bits: 32}
		var bits unsafe.Pointer
		r.bmp = call(gdi32, "CreateDIBSection", r.dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
		if r.bmp == 0 {
			r.free()
			return false
		}
		call(gdi32, "SelectObject", r.dc, r.bmp)
		r.bits, r.w, r.h = unsafe.Slice((*byte)(bits), w*h*4), w, h
	}
	paintRing(r.bits, w, h, pad, urgent, float64(now.UnixMilli()%60000)/1000)
	pos := struct{ X, Y int32 }{at.L - int32(pad), at.T - int32(pad)}
	dim := struct{ X, Y int32 }{int32(w), int32(h)}
	var src struct{ X, Y int32 }
	blend := uint32(255<<16 | 1<<24) // use the alpha of each pixel
	call(user32, "UpdateLayeredWindow", r.hwnd, 0, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&dim)), r.dc, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	if !r.shown {
		call(user32, "SetWindowPos", r.hwnd, ^uintptr(0), 0, 0, 0, 0, 0x1|0x2|0x10|0x40) // keep size and place, no activate, show
		r.shown = true
	}
	return true
}

// paintRing draws one frame, with pad pixels around the button. Pixels are BGRA, multiplied by their alpha.
func paintRing(bits []byte, w, h, pad int, urgent bool, sec float64) {
	red, green, blue, speed := 243.0, 198.0, 90.0, 1.1
	if urgent {
		red, green, blue, speed = 255, 104, 84, 0.65
	}
	phase := math.Mod(sec, speed) / speed
	pulse := 0.5 - 0.5*math.Cos(2*math.Pi*phase)
	hw, hh := float64(w)/2-float64(pad), float64(h)/2-float64(pad)
	unit := max(hw/32, 0.8)
	round := 7 * unit
	box := func(x, y, grow float64) float64 { // distance to the edge of a rounded square
		dx, dy := math.Abs(x)-(hw+grow-round), math.Abs(y)-(hh+grow-round)
		return math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - round
	}
	cover := func(d float64) float64 { return min(max(0.5-d, 0), 1) }
	tip := -hh - (9+4*pulse)*unit // the arrow's point
	for y := range h {
		for x := range w {
			px, py := float64(x)+0.5-float64(w)/2, float64(y)+0.5-float64(h)/2
			i := (y*w + x) * 4
			d := box(px, py, 4*unit)
			if d < -5*unit || (d > 20*unit && math.Abs(px) > 12*unit) { // nothing is drawn here
				bits[i], bits[i+1], bits[i+2], bits[i+3] = 0, 0, 0, 0
				continue
			}
			line := cover(math.Abs(d) - 2*unit)
			dark := cover(math.Abs(d) - 3.4*unit)
			glow := 0.0
			if d > 0 {
				glow = (0.3 + 0.4*pulse) * math.Exp(-d/(5*unit))
			}
			wave := cover(math.Abs(box(px, py, (4+16*phase)*unit))-unit) * (1 - phase) * 0.8
			up := tip - py // height above the point
			arrow := max(math.Abs(px)-up*0.8, up-9*unit) * 0.78
			head, edge := cover(arrow), cover(arrow-1.6*unit)
			solid := max(line, head)
			a := max(solid, max(dark, edge)*0.8, glow, wave)
			tint := 1.0
			if rim := max(dark, edge) * 0.8; rim > max(solid, glow, wave) {
				tint = max(solid, glow, wave) / rim // dark outline, so that it shows on any background
			}
			bits[i], bits[i+1], bits[i+2], bits[i+3] = byte(blue*a*tint), byte(green*a*tint), byte(red*a*tint), byte(255*a)
		}
	}
}
