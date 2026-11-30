#!/usr/bin/env sh
# Cross-compiles GoTracker for Windows, macOS and Linux into ./dist
# Usage: ./build.sh [version]
set -e
VERSION="${1:-$(tr -d '[:space:]' < version.txt)}"
export CGO_ENABLED=0   # pure-Go SQLite: no C compiler needed
mkdir -p dist
for target in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
  GOOS="${target%/*}"; GOARCH="${target#*/}"
  ext=""; extra=""
  # Windows: a GUI program, so double-clicking opens no console window
  if [ "$GOOS" = "windows" ]; then ext=".exe"; extra="-H windowsgui"; fi
  out="dist/gotracker-$GOOS-$GOARCH$ext"
  echo "building $out"
  GOOS=$GOOS GOARCH=$GOARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION $extra" -o "$out" .
done
cp THIRD_PARTY_LICENSES.txt dist/THIRD_PARTY_LICENSES.txt
cp LICENSE dist/LICENSE.txt
echo "done -> dist/"
