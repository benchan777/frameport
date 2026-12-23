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

## Publishing and cleanup

Run local checks with Bash, Python 3.9+ and the platform tools above. Use the default build/ output directory. Android saves a versioned R8 mapping beside the APK. Keep it and the Mac dSYM privately. Commit the source and push the appropriate tags (vVERSION for Mac and android-vVERSION for Android). Use the authenticated GitHub CLI from this checkout.

When CLI uploads work, each command publishes a prerelease, verifies the download and performs cleanup automatically. Supply the correct platform notes.

    python3 scripts/release.py publish mac "$version" --notes mac/RELEASE.md
    python3 scripts/release.py publish android "$version" --notes "$android_notes"

### Browser uploads

When using the shared desktop, create or edit the correct release in GitHub. Use the file printed by the stage command as the binary attachment. After saving each release, always run finish before sharing its direct GitHub download link. Use finish for existing releases too. Do not recreate a release when retrying verification.

    python3 scripts/release.py stage mac "$version"
    # Attach the ZIP and save the Mac release in GitHub.
    python3 scripts/release.py finish mac "$version"
    python3 scripts/release.py stage android "$version"
    # Attach the APK and save the Android release in GitHub.
    python3 scripts/release.py finish android "$version"

### Retention

Use preview instead of finish to see proposed removals. Verification downloads live in a temporary directory. A failed current verification stops pruning. Each successful finish keeps the current build and any newer versions. It checks older packages of that platform against their own GitHub release before removing matching local binaries. Only exact Frameport package names in build/ and matching upload copies in /workspace/shared/frameport-releases are eligible. Missing or different assets stay local. Leave signing files, debugging information, toolchains, user files and Go and Gradle caches in place.

Both publish and finish also remove disposable files after verification. Complete the build and lint checks before finishing a release. Run one build at a time in each checkout.

- Android removes generated intermediates, native build products, temporary files, unsigned release APK outputs and the duplicate release mapping. The build marker must match the version and predate the signed APK. The R8 mapping must match the archived copy byte for byte. Reports, test results and the archived mapping stay available.
- Native Mac builds place object files in `build/release-work/mac/VERSION/objects`. Cross-builds already remove their temporary workspace on exit. Keep the Swift module cache and the versioned dSYM archive.
- For disposable verification copies and test packages needed until publication, use `build/release-work/PLATFORM/VERSION/` with the subdirectories `verification`, `testpack` and `unpacked`. Use `diag` there for disposable Mac compiler diagnostics. Substitute `mac` or `android` and the numeric version. Only these designated folders for the verified release are cleaned. The script skips trees with symbolic links, signing files or debugging symbols. Keep all permanent files outside these directories.

For one-off test exports, extracted investigation data and installer downloads, run the producing command with bash scripts/scratch.sh and direct only disposable outputs to the FP_SCRATCH directory it provides. This directory is removed on exit, including failure. Keep originals, installation destinations, logs needed for debugging and release packages outside it. For example, test a ZIP without leaving an extracted app behind.

    bash scripts/scratch.sh bash -c 'unzip -q "$1" -d "$FP_SCRATCH"' _ "build/Frameport-$version-Mac.zip"

No hosted runners are needed.
