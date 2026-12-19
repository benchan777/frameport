#!/usr/bin/env bash
# Run from Linux with a prepared SDK and host toolchain (see BUILD.md).
set -euo pipefail
cd "$(dirname "$0")/.."
: "${FP_MAC_TOOLS:?Set FP_MAC_TOOLS to the prepared toolchain directory}"
: "${NDK:?Set NDK to Android NDK r27c for LLVM 18}"
export SDKROOT="$FP_MAC_TOOLS/MacOSX.sdk" MACOSX_DEPLOYMENT_TARGET=26.0
llvm="$NDK/toolchains/llvm/prebuilt/linux-x86_64/bin"
swift="$FP_MAC_TOOLS/swift/usr"
export PATH="$swift/bin:$llvm:$PATH"
version=$(python3 -c 'import plistlib;print(plistlib.load(open("mac/Info.plist","rb"))["CFBundleShortVersionString"])')
target=arm64-apple-macosx26.0
mkdir -p build
temp=$(mktemp -d "$PWD/build/cross.XXXXXX")
trap 'rm -rf "$temp"' EXIT
app="$temp/build/Frameport.app"
mkdir -p "$app/Contents/"{MacOS,Resources}
cp mac/Info.plist "$app/Contents/"
cp mac/XE5.svg mac/Frameport.icns Notices.txt "$app/Contents/Resources/"
export GOOS=darwin GOARCH=arm64 CGO_ENABLED=1
export CC="clang -target $target -isysroot $SDKROOT -fuse-ld=lld -Wno-unused-command-line-argument"
go build -buildvcs=false -mod=vendor -buildmode=c-archive -trimpath -ldflags="-X main.appVersion=$version" -o "$temp/Camera.a" .
llvm-ranlib "$temp/Camera.a"
clang -target "$target" -isysroot "$SDKROOT" -c "$FP_MAC_TOOLS/version.c" -o "$temp/version.o"
swiftc -Xcc "-I$swift/lib/swift/shims" -Xcc "-I$swift/lib/swift/clang/include" -plugin-path "$swift/lib/swift/host/plugins" \
  -sdk "$SDKROOT" -module-cache-path "$FP_MAC_TOOLS/modules" -O -whole-module-optimization -g -emit-object -swift-version 5 \
  -parse-as-library -target "$target" -import-objc-header mac/Bridge.h mac/Swift/*.swift -o "$temp/Frameport.o" \
  -resource-dir "$FP_MAC_TOOLS/resources" -explicit-module-build -j 4 -module-name Frameport
bin="$app/Contents/MacOS/Frameport"
"$llvm/ld64.lld" -arch arm64 -platform_version macos 26.0 27.0 -syslibroot "$FP_MAC_TOOLS/link-sdk" \
  "$temp/version.o" "$temp/Frameport.o" -L"$FP_MAC_TOOLS/link-sdk/usr/lib/swift" -lswiftCore -lobjc \
  -framework SwiftUI -framework AppKit -framework Foundation -framework UserNotifications -framework ImageIO -rpath /usr/lib/swift \
  "$temp/Camera.a" -lSystem -framework CoreBluetooth -framework Security -framework SystemConfiguration -framework CoreFoundation -o "$bin"
dsymutil-19 "$bin" -o "$temp/Frameport.dSYM"
llvm-strip -S -x "$bin"
rcodesign sign "$app"
uuid(){ llvm-dwarfdump-19 --uuid "$1" | awk 'NR==1{print $2}'; }
test -n "$(uuid "$bin")" && test "$(uuid "$bin")" = "$(uuid "$temp/Frameport.dSYM")" || exit 1
root=$PWD
(cd "$temp" && python3 "$root/scripts/verify-mac.py")
(cd "$temp/build" && python3 -m zipfile -c "$temp/mac.zip" Frameport.app)
(cd "$temp" && python3 -m zipfile -c symbols.zip Frameport.dSYM)
unzip -tq "$temp/mac.zip"
mv "$temp/symbols.zip" "build/Frameport-$version.dSYM.zip"
mv "$temp/mac.zip" "build/Frameport-$version-Mac.zip"
sha256sum "build/Frameport-$version-Mac.zip"
