package main

import "testing"

func TestIsAppURL(t *testing.T) {
	const base = "http://127.0.0.1:5000"
	for raw, want := range map[string]bool{
		"http://127.0.0.1:5000/":            true,
		"http://127.0.0.1:5000/#/item/Dirt": true,
		"about:blank":                       true,
		"http://127.0.0.1:5001/":            false,
		"http://127.0.0.1:5000@evil.test/":  false,
		"http://127.0.0.1:5000.evil.test/":  false,
		"https://growtopiawiki.com/w/Dirt":  false,
		"file:///C:/Windows/win.ini":        false,
		"javascript:alert(1)":               false,
		"":                                  false,
	} {
		if got := isAppURL(base, raw); got != want {
			t.Errorf("isAppURL(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestOpenExternalRefuses(t *testing.T) {
	for _, raw := range []string{
		"http://growtopiawiki.com/w/Dirt", "https://evil.test/", "https://growtopiawiki.com@evil.test/",
		"https://growtopiawiki.com.evil.test/", "file:///C:/Windows/System32/calc.exe", "calc.exe", "",
	} {
		if openExternal(raw) == nil {
			t.Errorf("openExternal(%q) was allowed", raw)
		}
	}
}

func TestListenAddr(t *testing.T) {
	for in, want := range map[string]string{
		"": "127.0.0.1:0", ":8080": "127.0.0.1:8080", "8080": "127.0.0.1:8080", "0.0.0.0:80": "0.0.0.0:80",
	} {
		if got := listenAddr(in); got != want {
			t.Errorf("listenAddr(%q) = %q, want %q", in, got, want)
		}
	}
}
