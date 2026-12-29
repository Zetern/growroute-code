package main

import (
	"testing"
	"unsafe"
)

// deep uses up stack before the call, so that the stack has to grow, and thus move, at different places.
//
//go:noinline
func deep(n int, do func()) byte {
	var pad [64]byte
	if n == 0 {
		do()
		return pad[0]
	}
	return deep(n-1, do) + pad[n%64]
}

// Windows writes its answers through the pointers it gets. They must still be right if the stack moves.
func TestAnswersArrive(t *testing.T) {
	lost := 0
	for i := range 4000 {
		done := make(chan bool)
		go func() {
			ok := false
			deep(i%200, func() {
				var h uintptr
				text := [...]uint16{'a', 'b', 'c', 0}
				call(combase, "WindowsCreateString", uintptr(unsafe.Pointer(&text[0])), 3, uintptr(unsafe.Pointer(&h)))
				var n uint32
				call(combase, "WindowsGetStringRawBuffer", h, uintptr(unsafe.Pointer(&n)))
				ok = h != 0 && n == 3
				if h != 0 {
					call(combase, "WindowsDeleteString", h)
				}
			})
			done <- ok
		}()
		if !<-done {
			lost++
		}
	}
	if lost > 0 {
		t.Errorf("%d of 4000 answers were lost", lost)
	}
}
