package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.3.1", "1.3.0", true}, {"1.10.0", "1.9.9", true}, {"2.0.0", "1.99.99", true}, {"1.3.0", "1.3.0", false},
		{"1.2.9", "1.3.0", false}, {"evil", "1.0.0", false}, {"9.9.9", "dev", false}, {"../1.0", "1.0.0", false}} {
		if newer(c.a, c.b) != c.want {
			t.Error(c)
		}
	}
}

func TestCheckUpdate(t *testing.T) {
	body := `{"version":"1.4.0","notes":["Faster"],"url":"https://evil.example/x.exe"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
	defer srv.Close()
	a := &App{cfg: Config{UpdateURL: srv.URL, Version: "1.3.0"}, fetch: newFetcher()}
	a.checkUpdate(context.Background())
	if a.update == nil || a.update.URL != DownloadPage+"/raw/main/GrowRoute-1.4.0.exe" || a.update.Notes[0] != "Faster" {
		t.Fatalf("%+v", a.update)
	}
	for _, b := range []string{`{"version":"1.3.0"}`, `not json`, `{"version":"1.4.0/../x"}`} {
		body, a.update = b, nil
		if a.checkUpdate(context.Background()); a.update != nil {
			t.Error(b, a.update)
		}
	}
}

func TestAllowedLink(t *testing.T) {
	for link, want := range map[string]bool{DownloadPage: true, DownloadPage + "/raw/main/GrowRoute-1.4.0.exe": true,
		"https://www.tradetopia.net/items": true, "https://github.com/other/thing": false, DownloadPage + "-evil": false,
		DownloadPage + "/../other": false, "http://github.com/Zetern/growroute": false} {
		if u, _ := url.Parse(link); AllowedLink(u) != want {
			t.Error(link)
		}
	}
}
