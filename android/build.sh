#!/usr/bin/env bash
# Run from the checkout with Go 1.24.4+, JDK 17+, zip, Android SDK 35
# and NDK r27c. Set ANDROID_HOME, NDK, FP_KEY and FP_PASSWORD externally.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${ANDROID_JAR:=$ANDROID_HOME/platforms/android-35/android.jar}"
: "${ANDROID_BUILD_TOOLS:=$ANDROID_HOME/build-tools/35.0.0}"
: "${TOOL:=$NDK/toolchains/llvm/prebuilt/linux-x86_64}"
: "${FP_KEY:?Set FP_KEY to the absolute signing keystore path}"
: "${FP_PASSWORD:?Set FP_PASSWORD to the keystore password}"
export PATH="$ANDROID_BUILD_TOOLS:$PATH"
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT
version=$(sed -n 's/.*android:versionName="\([^"]*\)".*/\1/p' android/AndroidManifest.xml)
[[ -n "$version" ]]
out="${OUT:-$PWD/build}/Frameport-${version}-Android.apk"
mkdir -p "$(dirname "$out")" "$build/classes"
for arch in arm64 amd64; do
    if [[ "$arch" = arm64 ]]; then abi=arm64-v8a; triple=aarch64; else abi=x86_64; triple=x86_64; fi
    mkdir -p "$build/lib/$abi"
    GOOS=android GOARCH="$arch" CGO_ENABLED=1 CC="$TOOL/bin/${triple}-linux-android29-clang" \
        go build -buildvcs=false -mod=vendor -trimpath -ldflags="-s -w -X main.appVersion=$version -extldflags=-Wl,-z,max-page-size=16384" \
        -buildmode=c-shared -o "$build/lib/$abi/libframeport.so" .
done
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -source 8 -target 8 -bootclasspath "$ANDROID_BUILD_TOOLS/core-lambda-stubs.jar:$ANDROID_JAR" -d "$build/classes" android/src/*.java
d8 --lib "$ANDROID_JAR" --min-api 29 --output "$build" "$build"/classes/app/frameport/*.class
mkdir -p "$build/assets"
cp Notices.txt "$build/assets/"
aapt2 compile --dir android/res -o "$build/res.zip"
aapt2 link -A "$build/assets" -I "$ANDROID_JAR" --manifest android/AndroidManifest.xml -o "$build/unsigned.apk" "$build/res.zip"
(cd "$build";zip -q -0 unsigned.apk classes.dex lib/*/*.so)
zipalign -P 16 -f 4 "$build/unsigned.apk" "$build/aligned.apk"
apksigner sign --ks "$FP_KEY" --ks-pass env:FP_PASSWORD --v4-signing-enabled false --out "$out" "$build/aligned.apk"
apksigner verify --verbose "$out"
zipalign -c -P 16 4 "$out"
