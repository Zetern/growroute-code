module growroute

go 1.26.0

require (
	github.com/jchv/go-webview2 v0.0.0-00010101000000-000000000000
	github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1
	golang.org/x/net v0.0.0-00010101000000-000000000000
	golang.org/x/sys v0.51.0
)

replace (
	github.com/jchv/go-webview2 => ./vendor_src/go-webview2
	github.com/jchv/go-winloader => ./vendor_src/go-winloader
	golang.org/x/net => ./vendor_src/net
	golang.org/x/sys => ./vendor_src/sys
)
