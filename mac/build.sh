#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $(uname -s) = Darwin && $(uname -m) = arm64 ]] || { echo 'Requires Apple silicon and Xcode 26'; exit 1; }
export MACOSX_DEPLOYMENT_TARGET=26.0 CGO_ENABLED=1
mkdir -p build
app=build/native/Frameport.app
mkdir -p "$app/Contents/"{MacOS,Resources}
cp mac/Info.plist "$app/Contents/"
cp mac/XE5.svg mac/Frameport.icns Notices.txt "$app/Contents/Resources/"
go build -mod=vendor -buildmode=c-archive -trimpath -ldflags='-X main.appVersion=0.50.10' -o build/Camera.a .
binary="$app/Contents/MacOS/Frameport"
# Keep debug information until the native linker has emitted its debug map.
xcrun swiftc -O -whole-module-optimization -g -emit-object -swift-version 5 -parse-as-library -target arm64-apple-macosx26.0 -import-objc-header mac/Bridge.h mac/Swift/*.swift -o build/Frameport.o
xcrun swiftc -target arm64-apple-macosx26.0 -Xlinker -dead_strip build/Frameport.o build/Camera.a -framework CoreBluetooth -framework Security -framework SystemConfiguration -framework CoreFoundation -o "$binary"
symbols="build/Frameport-0.50.10.dSYM"
xcrun dsymutil "$binary" -o "$symbols"
xcrun strip -S -x "$binary"
uuid() { xcrun dwarfdump --uuid "$1" | awk 'NR==1 {print $2}'; }
[[ -n "$(uuid "$binary")" && "$(uuid "$binary")" = "$(uuid "$symbols")" ]]
ditto -c -k --keepParent "$symbols" "$symbols.zip"
stat -f 'Stripped executable: %z bytes' "$binary"
codesign --force --sign - "$app"
codesign --verify --strict "$app"
ditto -c -k --keepParent "$app" build/Frameport-0.50.10-Mac.zip
