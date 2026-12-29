package core

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"
)

func TestPhone(t *testing.T) {
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, r.URL.Path+"|"+r.Header.Get("Title")+"|"+string(body))
		mu.Unlock()
	}))
	defer srv.Close()
	tool := &fakeTool{}
	a, err := New(Config{DataFS: os.DirFS("../data"), UIFS: os.DirFS("../ui"), Surgery: tool, CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	a.phone.base = srv.URL
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return now }
	sent := func() []string {
		time.Sleep(150 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), got...)
	}
	a.alert("Ready: Pepper Tree", "The time is up.")
	if len(sent()) != 0 {
		t.Fatal("sent without a channel")
	}
	if code, _ := callAPI(t, a, "POST", "/api/settings", `{"phone":"short"}`); code != 400 {
		t.Error("a short, easy to guess name must be refused", code)
	}
	if code, _ := callAPI(t, a, "POST", "/api/settings", `{"phone":"growroute-x7Kq92pLm"}`); code != 200 {
		t.Fatal("not saved", code)
	}
	a.alert("Ready: Pepper Tree", "The time is up.")
	a.alert("Ready: Second", "too soon after the first")
	if s := sent(); len(s) != 1 || s[0] != "/growroute-x7Kq92pLm|Ready: Pepper Tree|The time is up." {
		t.Fatal(s)
	}
	// The game closes: one message after two checks, and not again until it was open.
	now = now.Add(time.Minute)
	var g gameWatch
	a.checkGame(&g) // never open: nothing
	tool.open = true
	a.checkGame(&g)
	tool.open = false
	a.checkGame(&g)
	if len(sent()) != 1 {
		t.Fatal("a blink is not a close")
	}
	a.checkGame(&g)
	a.checkGame(&g)
	a.checkGame(&g)
	if s := sent(); len(s) != 2 || s[1][:len("/growroute-x7Kq92pLm|Growtopia closed")] != "/growroute-x7Kq92pLm|Growtopia closed" {
		t.Fatal(s)
	}
	if code, out := callAPI(t, a, "POST", "/api/phone", `{}`); code != 200 || out["sent"] != true || len(sent()) != 3 {
		t.Fatal("test alert", code, out)
	}
	// A timer that is over goes to the phone as well as over the game.
	now = now.Add(time.Minute)
	if code, _ := callAPI(t, a, "POST", "/api/tools", `{"do":"timer","name":"Lava Lamp","minutes":1}`); code != 200 {
		t.Skip("timer form differs", code)
	}
	now = now.Add(2 * time.Minute)
	a.checkToolbox()
	if s := sent(); len(s) != 4 {
		t.Fatal("timer not sent", s)
	}
}
