#!/usr/bin/env bash
# Run from the checkout with Go 1.24.4+, JDK 17+, Gradle 8.14.3, Android SDK 36
# and NDK r27c. Set ANDROID_HOME, NDK, FP_KEY and FP_PASSWORD externally.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${ANDROID_BUILD_TOOLS:=$ANDROID_HOME/build-tools/35.0.0}"
: "${TOOL:=$NDK/toolchains/llvm/prebuilt/linux-x86_64}"
: "${FP_KEY:?Set FP_KEY to the absolute signing keystore path}"
: "${FP_PASSWORD:?Set FP_PASSWORD to the keystore password}"
export PATH="$ANDROID_BUILD_TOOLS:$PATH"
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT
version=$(awk '/versionName/{print $2}' android/build.gradle | tr -d "'")
[[ -n "$version" ]]
out="${OUT:-$PWD/build}/Frameport-${version}-Android.apk"
mkdir -p "$(dirname "$out")"
mkdir -p android/build
printf '%s\n' "$version" > android/build/.release-start
for arch in arm64 amd64; do
    if [[ "$arch" = arm64 ]]; then abi=arm64-v8a; triple=aarch64; else abi=x86_64; triple=x86_64; fi
    mkdir -p "android/build/native/$abi"
    GOOS=android GOARCH="$arch" CGO_ENABLED=1 CC="$TOOL/bin/${triple}-linux-android29-clang" \
        go build -buildvcs=false -mod=vendor -trimpath -ldflags="-s -w -X main.appVersion=$version -extldflags=-Wl,-z,max-page-size=16384" \
        -buildmode=c-shared -o "android/build/native/$abi/libframeport.so" .
done
mkdir -p android/build/notices
cp Notices.txt android/build/notices/
"${GRADLE:-gradle}" -p android testReleaseUnitTest assembleRelease
# Preserve each release's retrace mapping before Gradle overwrites it.
mapping="android/build/outputs/mapping/release/mapping.txt"
test -s "$mapping"
cp "$mapping" "$(dirname "$out")/Frameport-${version}-mapping.txt"
zipalign -P 16 -f 4 android/build/outputs/apk/release/*-unsigned.apk "$build/aligned.apk"
apksigner sign --ks "$FP_KEY" --ks-pass env:FP_PASSWORD --v4-signing-enabled false --out "$out" "$build/aligned.apk"
apksigner verify --verbose "$out"
zipalign -c -P 16 4 "$out"
