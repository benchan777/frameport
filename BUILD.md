# Local testing and releases

Run from the checkout with Go 1.24.4 or later. Run `bash scripts/check.sh` for the shared tests. On Linux this also exercises the Mac and mobile adapters. On an Apple silicon Mac with Xcode 26 it builds, verifies and runs the native smoke test. The Linux checks cannot execute AppKit, SwiftUI or a camera session.

## Android on Linux

Use JDK 17, Gradle 8.14.3, Android SDK 36, build tools 35.0.0 and NDK r27c. Export ANDROID_HOME and NDK. Provide FP_KEY (absolute path to the existing keystore) and FP_PASSWORD via a private environment. Keep credentials outside the checkout.

    bash android/build.sh
    gradle -p android lintRelease

The script runs release unit tests, builds both 64-bit ABIs in one APK, aligns it and verifies its signature. Compare the signer with the previous release using apksigner verify --print-certs.

## Apple silicon from Linux x86_64

Use a dedicated writable FP_MAC_TOOLS directory without spaces. Extract Swift 6.4.1 for Ubuntu 24.04 into its swift subdirectory (swift/usr/bin/swiftc). Supply an authorized, extracted macOS 27 SDK outside that directory. Place LLVM compiler-rt 21.1.8 lib/builtins/os_version_check.c at FP_MAC_TOOLS/version.c. Put rcodesign 0.29, dsymutil-19 and llvm-dwarfdump-19 on PATH. Export NDK as above for LLVM 18.

    python3 mac/prepare-sdk.py /path/to/MacOSX.sdk
    bash mac/cross-build.sh

Run preparation once. It stages a separate SDK copy, keeps the SwiftUI State wrapper available without the Apple macro plugin, and filters unsupported targets in linker stubs. Keep SDKs and tools outside Git. The build targets macOS 26, checks symbol UUIDs, ad hoc signature hashes and the ZIP. Retain the dSYM archive privately. The app is ad hoc signed and has no Apple notarization.

## Publishing

Update the versions and release notes, run local checks and build each package in build/. Commit the source, tag the same commit with vVERSION for Mac and android-vVERSION for Android and push the tags. From a workstation with release access run the following for each platform with its tag, package and notes.

    gh release create "$tag" "$package" --verify-tag --prerelease --title "$title" --notes-file "$notes"
    verified=$(mktemp -d)
    gh release download "$tag" --pattern "$(basename "$package")" --dir "$verified"
    cmp "$package" "$verified/$(basename "$package")"

If GitHub asset uploads are unavailable, publish only the signed packages on a separate downloads branch, link their immutable commit URLs in the release notes and compare both retrieved files before publication. Keep the release tags on the source. No hosted runners are needed for builds, tests or publishing.
