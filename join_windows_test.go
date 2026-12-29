package main

import (
	"testing"
	"unsafe"
)

// Nothing is sent here: this only checks what would be.
func TestJoinKeys(t *testing.T) {
	if a, b := unsafe.Sizeof(keyInput{}), unsafe.Sizeof(mouseInput{}); a != 40 || b != 40 {
		t.Fatalf("Windows expects 40 bytes, got %d and %d", a, b)
	}
	layout := call(user32, "GetKeyboardLayout", 0)
	for _, c := range "/warp BUYDIRT123" {
		down := map[uint16]bool{}
		keys := keysFor(c, layout)
		for _, k := range keys {
			if k.Flags&2 == 0 {
				down[k.VK] = true
			} else if !down[k.VK] {
				t.Errorf("%q: key %x goes up before it goes down", c, k.VK)
			} else {
				delete(down, k.VK)
			}
		}
		if len(keys) < 2 || len(down) > 0 {
			t.Errorf("%q: %d keys, still down %v", c, len(keys), down)
		}
	}
}
