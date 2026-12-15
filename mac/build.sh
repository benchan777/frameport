#!/bin/bash
set -eu
cd "$(dirname "$0")/.."
app=build/Frameport.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp mac/Info.plist "$app/Contents/"
cp mac/Frameport.icns Notices.txt "$app/Contents/Resources/"
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -mod=vendor -trimpath -buildvcs=false -ldflags='-s -w' -o "$app/Contents/MacOS/Frameport" .
if [ "$(uname -s)" = Darwin ]; then
 codesign --force --sign - "$app"
 codesign --verify --strict --verbose=2 "$app"
else
 rcodesign sign "$app"
 python3 mac/signature.py
fi
