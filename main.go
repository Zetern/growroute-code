// GrowRoute finds the cheapest way to get a Growtopia item.
//
// The program runs a small web server on 127.0.0.1 and shows it in its own window.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"growroute/core"
)

const appName = "GrowRoute"

var version = "dev"

func main() {
	var (
		serve     = flag.String("serve", "", "serve on this address (for example :8080) without opening a window")
		cacheDir  = flag.String("cache", "", "folder for cached prices and settings")
		priceBase = flag.String("pricebase", "", "override the price site, for tests")
		wikiBase  = flag.String("wikibase", "", "override the wiki, for tests")
		token     = flag.String("token", "", "fixed API token, for tests")
		offline   = flag.Bool("offline", false, "never use the network")
	)
	updateURL := flag.String("updateurl", "", "where to look for a newer version")
	flag.Parse()

	windowed := *serve == ""
	if windowed && !claimSingleInstance() {
		return
	}
	if err := run(*serve, core.Config{
		CacheDir:  *cacheDir,
		PriceBase: *priceBase,
		WikiBase:  *wikiBase,
		Token:     *token,
		UpdateURL: *updateURL,
		Surgery:   newSurgeryTool(),
		Offline:   *offline,
		Version:   version,
	}); err != nil {
		log.Print(err)
		if windowed {
			showError("GrowRoute could not start.\n\n" + err.Error())
		}
		os.Exit(1)
	}
}

func run(serve string, cfg core.Config) error {
	if cfg.CacheDir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			base = os.TempDir()
		}
		cfg.CacheDir = filepath.Join(base, appName)
	}
	if err := os.MkdirAll(cfg.CacheDir, 0o755); err != nil {
		return err
	}
	if serve == "" {
		// A windowed program has no console, so keep the log of the last run in a file.
		if f, err := os.Create(filepath.Join(cfg.CacheDir, "growroute.log")); err == nil {
			defer f.Close()
			log.SetOutput(f)
		}
	}

	var err error
	if cfg.DataFS, err = fs.Sub(files, "data"); err != nil {
		return err
	}
	if cfg.UIFS, err = fs.Sub(files, "ui"); err != nil {
		return err
	}
	cfg.OpenURL = openExternal
	app, err := core.New(cfg)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", listenAddr(serve))
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	srv := &http.Server{Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	app.Start(ctx)

	base := "http://" + ln.Addr().String()
	if serve != "" {
		fmt.Printf("%s %s listening on %s\n", appName, version, base)
		select {
		case <-ctx.Done():
		case err = <-served:
		}
	} else {
		err = openWindow(base, filepath.Join(cfg.CacheDir, "webview"))
	}
	cancel()
	stop, done := context.WithTimeout(context.Background(), time.Second)
	defer done()
	_ = srv.Shutdown(stop)
	return err
}

// listenAddr keeps the server on this computer unless a host is given explicitly.
func listenAddr(serve string) string {
	switch {
	case serve == "":
		return "127.0.0.1:0"
	case strings.HasPrefix(serve, ":"):
		return "127.0.0.1" + serve
	case !strings.Contains(serve, ":"):
		return "127.0.0.1:" + serve
	}
	return serve
}

// isAppURL reports whether raw is a page of our own server at base.
func isAppURL(base, raw string) bool {
	if raw == "about:blank" {
		return true
	}
	b, err1 := url.Parse(base)
	u, err2 := url.Parse(raw)
	return err1 == nil && err2 == nil && u.Scheme == b.Scheme && u.Host == b.Host && u.User == nil
}

// openExternal opens a link to one of the two data sources in the default browser.
func openExternal(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if !core.AllowedLink(u) {
		return errors.New("this link is not allowed")
	}
	return openBrowser(u.String())
}
