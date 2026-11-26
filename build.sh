#!/bin/sh
# Builds ASUSTOR App Central packages (.apk) for ARM64 and x86-64 into dist/.
# Usage: ./build.sh            (all architectures)
#        ./build.sh arm64      (only ARM64, e.g. AS11xx / AS33xx / AS40xx)
set -e
cd "$(dirname "$0")"

VERSION=$(sed -n 's/^var version = "\(.*\)"/\1/p' main.go)
[ -n "$VERSION" ] || { echo "sürüm bulunamadı"; exit 1; }
ARCHES=${1:-"arm64 amd64"}

for goarch in $ARCHES; do
	case $goarch in
		arm64) apkarch=arm64 ;;
		amd64) apkarch=x86-64 ;;
		*) echo "bilinmeyen mimari: $goarch"; exit 1 ;;
	esac
	stage="build/stage-$apkarch"
	rm -rf "$stage"
	mkdir -p "$stage/bin"
	cp -R package/CONTROL "$stage/CONTROL"
	sed -e "s/__VERSION__/$VERSION/" -e "s/__ARCH__/$apkarch/" package/CONTROL/config.json > "$stage/CONTROL/config.json"
	echo "==> $apkarch derleniyor (v$VERSION)"
	CGO_ENABLED=0 GOOS=linux GOARCH=$goarch go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$stage/bin/remoterunner" .
	go run ./tools/mkapk "$stage" dist
done
ls -la dist/
