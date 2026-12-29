package core

import (
	"os"
	"testing"
)

func TestHelpers(t *testing.T) {
	a, err := New(Config{DataFS: os.DirFS("../data"), UIFS: os.DirFS("../ui"), Offline: true, Surgery: &fakeTool{}, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"villains", "trade", "shop", "synth", "star", "cook"} {
		if code, out := callAPI(t, a, "POST", "/api/help/"+id, `{"on":true,"corner":"top-left"}`); code != 200 || out["on"] != true {
			t.Error(id, code, out)
		}
		if code, out := callAPI(t, a, "POST", "/api/help/"+id, `{"on":false}`); code != 200 || out["on"] != false {
			t.Error(id, code, out)
		}
	}
	if code, out := callAPI(t, a, "GET", "/api/cooking", ""); code != 200 || len(out["recipes"].([]any)) < 30 {
		t.Error("recipes", code, len(out))
	}
	if code, _ := callAPI(t, a, "GET", "/api/help/nothing", ""); code != 404 {
		t.Error("unknown help", code)
	}
}

func TestAuto(t *testing.T) {
	tool := &fakeTool{}
	a, err := New(Config{DataFS: os.DirFS("../data"), UIFS: os.DirFS("../ui"), Offline: true, Surgery: tool, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	a.applyAuto()
	if len(tool.auto) != len(AutoKinds) {
		t.Fatal("noticing is not on by default", len(tool.auto))
	}
	for _, h := range tool.auto {
		if h.H == nil || !h.Always {
			t.Error(h.ID, "has no reader or asks first by default")
		}
	}
	if !tool.sound || tool.big {
		t.Error("beeps should be on and the box normal by default")
	}
	if code, _ := callAPI(t, a, "POST", "/api/settings", `{"ask":["cook","trade"],"big_box":true}`); code != 200 || !tool.big {
		t.Fatal("settings not used", code)
	}
	for _, h := range tool.auto {
		if h.Always == (h.ID == "cook" || h.ID == "trade") {
			t.Error(h.ID, "asks wrongly")
		}
	}
	a.autoAnswer("cook", "always")
	a.autoAnswer("cook", "always")
	if s := a.currentSettings(); len(s.Ask) != 1 || s.Ask[0] != "trade" {
		t.Error(s.Ask)
	}
	if code, _ := callAPI(t, a, "POST", "/api/settings", `{"no_auto":true}`); code != 200 || len(tool.auto) != 0 {
		t.Error("noticing did not stop", code, len(tool.auto))
	}
	if code, out := callAPI(t, a, "GET", "/api/auto", ""); code != 200 || out["on"] != false {
		t.Error(out)
	}
}
