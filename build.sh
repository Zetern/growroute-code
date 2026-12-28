#!/bin/sh
# Tests and builds GrowRoute. Needs only Go; everything else is in vendor_src.
set -eu
cd "$(dirname "$0")"
VERSION=$(cat VERSION)
export GOFLAGS=-mod=mod GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local CGO_ENABLED=0

# The icon, manifest and version info. The .syso file is checked in, so Python is optional.
if command -v python3 >/dev/null; then python3 assets/make_syso.py "$VERSION"; fi

go vet . ./core/...
GOOS=windows GOARCH=amd64 go vet .
go test . ./core/...

mkdir -p build
go build -trimpath -ldflags "-X main.version=$VERSION" -o build/growroute-linux .
GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -H windowsgui -X main.version=$VERSION" -o build/GrowRoute.exe .
ls -l build
