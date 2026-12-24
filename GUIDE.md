# Frameport setup and troubleshooting

Frameport imports photos wirelessly from a Fujifilm X-E5 to an Apple silicon Mac running macOS Tahoe 26 or later or to a 64-bit Android device running Android 10 or later. This independent app uses Bluetooth to prepare the camera and Wi-Fi to browse thumbnails and fetch originals, including RAF files.

## Android

The Android app uses the same Go camera code, gallery, progress indicators, diagnostic tools and backup format as the Mac app. Android handles Bluetooth, Wi-Fi and folder access. Android 0.50.0 uses Jetpack Compose with Material 3 Expressive. The native interface calls the camera engine locally through JNI.

Close XApp before connecting. Allow nearby device access and confirm matching pairing codes. Android 10–12 may require location access and location services for discovery. Approve the system prompt for the camera Wi-Fi. Frameport binds the camera socket to that network. **Release camera Wi-Fi** is on by default. Android controls which saved network resumes.

On Android 11 or later, **Connect to X-E5** uses Android Save by default, including after an upgrade. Frameport prepares the camera over Bluetooth, then asks Android to save the X-E5 Wi-Fi credentials. Approve **Save** and stay connected without internet if prompted. Android keeps the saved network until you forget it in Settings. Android can report a saved network without switching to it. Frameport checks for a usable camera route before opening Save and waits up to 18 seconds after the result. For a saved profile, if the phone hasn't switched after about 5 seconds, Frameport requests the camera directly when no Wi-Fi is active or opens the Wi-Fi panel once if another network is active. Choose the camera if needed and return. Android controls switching. The default flow requires a single visible Wi-Fi connection when accepting the camera route.

After the gallery identifies an X-E5, Frameport remembers the Android network handle, boot count and elapsed time in private preferences. This can recognize an uninterrupted connection for up to one hour across app restarts. The hint expires on reboot and stores no network name or password. If Android hides the network name and the connection cannot be recognized, select the camera in Wi-Fi settings and tap **Open gallery**.

**Settings → Prioritize transfer speed** uses Android Save to switch exclusively to camera Wi-Fi by default. Turn it off to request a separate camera connection. This is the available method on Android 10. Android may keep another network active, which can slow transfers. In this mode **Fast connect** opens Wi-Fi settings during Bluetooth setup if another network is active. Disconnect the other network, leave Wi-Fi on and return. **Release camera Wi-Fi** applies to the original method.

Frameport requests low-latency Wi-Fi for the first 45 seconds after an automatic join and during imports. This can briefly increase power use. Android decides whether this helps. The transfer log includes the count of other visible Wi-Fi connections, their frequencies when available and the lock status. It omits network names, addresses and passwords. Compare the download average and pauses between reads to evaluate speed. Reported link speeds may be stale.

Long-press a photo to start selecting. Tap or drag to add photos. Use **Select between** for gaps and **Select page** for the current page. Choose **Clear** or use Back to clear the selection. Tap the connection row for RAW and signal details. **Disconnect** sits beside that row. **More options** (⋮) contains Settings and gallery diagnostics when logging is enabled.

Tap the bottom-left folder icon and choose **Change** to switch between Downloads/Frameport and an Android document folder. Tap **Import** to open the transfer sheet. Keep Frameport in the foreground until it finishes. **Stop now** cancels an unfinished download. Back closes the completed sheet without clearing any unsaved selections.

Backups stay in private app storage. Use **Export** to keep a copy before uninstalling, and **Import file** for trusted Frameport backups.

For a Linux build use Go 1.24.4+, JDK 17+, Gradle 8.14.3, Android SDK 36 with build tools 35.0.0 and the Android NDK r27c. Set ANDROID_HOME and NDK, then export FP_KEY with the absolute path to your signing keystore and FP_PASSWORD with its password. Keep signing materials outside the checkout. Updates require the same signing key.

```sh
go test -race -tags mobiletest ./...
bash android/build.sh
```

The release build shrinks code and resources for a single ARM64 and x86-64 APK. Keep `android/build/outputs/mapping/release/mapping.txt` with each build to retrace obfuscated crash reports. The JNI entry point in `android/proguard-rules.pro` must match `bridge_android.c`.

### Settings on Android

Use **Appearance** for light or dark mode. **Wallpaper colors** uses Android’s system accent on Android 12 and later. Under **Storage**, change the import folder or clear cached previews without deleting original photos. The back arrow and Android Back return to the previous screen.

### Location sharing on Android

1. Pair the X-E5 once in Frameport, disconnect the gallery and close XApp. Turn on the camera and enable **Smartphone Location Sync** in its Bluetooth/smartphone settings.
2. On your phone, turn on location. Tap the settings icon beside **Location sharing** on the home screen. Choose **Adaptive** or **Fixed interval**.
3. Turn on **Location sharing** on the home screen or use its switch in Settings. Allow nearby devices and precise location while using the app. Allow notifications for the **Stop** shortcut.
4. Turn on the X-E5 if needed. Wait for the first location update, take a photo and check its GPS metadata.

Sharing starts only when you enable it. Frameport listens for your paired X-E5 over low-power Bluetooth even with the phone locked or after you swipe the app away. GPS starts when the camera connects and confirms location sync. It pauses on disconnect while Frameport listens for the next power-on. There is no time limit on listening. Bluetooth scanning uses some battery and Android can delay detection.

Adaptive uses estimated speed. It requests updates every 2 minutes when stationary, 30 seconds when walking, 15 seconds when running or cycling and 5 seconds when driving. Speed changes take effect at the next fix. Fixed options are 5, 10, 15, 30, 60, 120 and 300 seconds. These are target intervals. Android power management and GPS reception can delay updates. Frameport skips fixes older than 15 seconds or less accurate than 100 metres.

Switching off the home control, tapping **Stop sharing** in Settings or choosing **Stop** in the notification ends GPS requests, Bluetooth, reconnection and the foreground service.

If Android reclaims the process, it can restart sharing for the same paired camera. Recovery takes time and Android may delay or prevent it. Check for a recent location update before taking important photos. After a force stop or phone restart, turn on sharing again.

Frameport never wakes the camera or starts Wi-Fi for location sharing. Opening the gallery pauses sharing. Disconnect or cancel setup to resume automatically. Stop in the notification cancels sharing even while paused. Stop sharing before checking stats or using Backup & Restore.

The X-E5 may retain the last coordinates. Check the camera's location setting before taking private photos. Frameport sends coordinates, altitude, speed and UTC fix time to the camera. It keeps no location history and omits coordinates from diagnostics. Enable **Diagnostic logging** in **Settings → Diagnostics** before starting. Open **Location diagnostics** on that page to copy the in-memory log.

## Mac camera connection

The connection card shows the current step and available signal readings. Wi-Fi strength appears only when Frameport can verify the camera network. Once the gallery opens, look beside **Disconnect** for the readings. If automatic setup fails, recovery controls appear under the affected step. Use **Cancel** to end setup. If the gallery is already opening, Frameport finishes the pending camera request before disconnecting.

Frameport requests up to 12,582,880 bytes at a time and respects smaller limits reported by the X-E5.

For a comparison, import the same RAF twice without moving the camera or Mac. Choose **Settings → Advanced → Photo transfer → Copy Log** after each import. Each log shows the mode, actual request limit, roughly one-second payload rates, file position and the final partial interval. Compare the same region of the file in both runs. The Mac reports local TCP recovery and reordering flags, retransmission timeout (RTO), outgoing retransmitted bytes and incoming out-of-order bytes when available. These readings cannot establish the camera’s retransmission count or prove a cause for pauses.

For the camera socket only, Frameport requests a receive buffer of up to 2 MiB and more frequent TCP acknowledgments. If macOS declines the options, imports can continue. Use **Copy transfer log** after an import to check the actual receive buffer and available TCP window, RTT and out-of-order counters.

On Mac, pauses of at least 200 ms between payload reads also show the file offset, time spent inside and outside the socket read, spacing between pauses and passive samples taken approximately every 50 ms. The log includes socket backlog, TCP receive counters, receive window, smoothed RTT and system-wide AWDL traffic totals when available. The sampling interval and coverage matter. The counters cannot determine which device caused a radio pause.

## Repository layout

The root Go package contains the shared camera protocol, gallery and diagnostics. Mac-specific Go files use the `mac_` prefix and Darwin build constraints. Android uses `mobile_` files and Android platform bridges. The `mac/` directory holds SwiftUI views, app resources and packaging tools. The `android/` directory holds the manifest, native Java services, Kotlin screens in `compose/`, resources, tests and build script.

## Mac build and test

See [Local builds and tests](BUILD.md) for Linux cross-compilation and release verification.

Install Go 1.24.4 or later and Xcode 26 with the macOS 26 SDK on the Mac. The Go dependency is vendored. From the repository root, run

```sh
go test ./...
bash mac/build.sh
open build/native/Frameport.app
```

The script creates a locally ad hoc signed app. It does not notarize it. The Mac app links the Go camera engine as a C archive. SwiftUI calls it directly through the functions in `mac/Bridge.h`. The Mac target excludes the embedded web interface and local HTTP server.

## Mac settings

Use **Frameport → Settings…** or **⌘,**. Changes take effect immediately. Close Settings with **⌘W**. Frameport remembers the last section.

- **General** offers Light, Dark and System appearance. System follows macOS. Choose whether to open the gallery automatically and restore your previous Wi-Fi on disconnect.
- **Storage** shows the import folder and thumbnail cache usage. Changing the destination also updates the main window.
- **Advanced** contains diagnostic logging and the 60-second Bluetooth interval test.

Open **Frameport → About Frameport** for the version. The Frameport menu also offers links to the repository and licenses.

## Diagnostics

Diagnostic logging is off by default. On Mac, use **Settings → Advanced → Record diagnostics**. On Android, open **Settings → Diagnostics**. Turn it on before connecting or starting a camera task to collect detailed logs. Transfer monitoring follows the setting at the start of each photo. Logs stay in memory and existing entries can remain until you quit. When disabled, Frameport skips the extra power read and Bluetooth scan at disconnect. Camera wake, live meters, normal error messages and the manual interval test still work.

After disconnecting, the passive Bluetooth scan ends on the first valid startup broadcast from the same camera. **Sleep observed** means the switch is ON. **Standby observed** means it is OFF. An unconfirmed result means the scan lacked sufficient evidence. Frameport sends no power command. The separate interval test still requires switch OFF.

On Mac, open **Settings → Advanced**, choose Bluetooth wake, Wi-Fi connection, Gallery, Photo transfer, Camera stats or Backup & Restore and select **View Log** or **Copy Log**. The viewer shows a snapshot. Reopen it for updates. You can still retrieve the most recent gallery and photo reports after disconnecting.

## Transfer diagnostics

For a speed comparison, import the same single photo on each device, one at a time, at the same distance from the camera. Wait for the save to finish and choose **Photo transfer → Copy Log** in Mac Advanced settings or **Copy transfer log** on Android before disconnecting. The report covers the last attempted photo and is also included in Gallery diagnostics. It stays in memory and excludes filenames, paths, addresses, network names and credentials.

The download average measures original file bytes per second across camera requests, retries and temporary writes. The overall time also includes metadata, verification, publishing the file and camera cleanup. The log measures the time to the first payload read, subsequent reads and the final camera reply for each request. A gap measures time between application reads and cannot by itself identify packet loss.

With transfer diagnostics enabled, Frameport samples the camera connection every five seconds. Android link speeds are system estimates in megabits per second. Actual file throughput uses decimal megabytes per second. Android TCP retransmissions count local sends only. Firmware and OS restrictions may limit which link measurements are available. The app does not run network probes or request extra permissions for diagnostics.

## Import photos

1. Turn on the X-E5 and disconnect any phone using the camera. Select **Connect to X-E5**. If needed, enable pairing on the camera and confirm matching codes on both devices.
2. Allow Bluetooth and local network access. macOS may require Location Services permission to identify Wi-Fi networks. Frameport does not request coordinates. The camera network may interrupt internet access.
3. Click the folder in the bottom bar and choose **Choose folder**, select photos from the gallery and choose **Import**. Time estimates use observed transfers and can change with Wi-Fi speeds or file sizes. **Stop** discards the unfinished download and stops the batch. If a camera reply is still in progress after 750 ms, the camera session closes and you must reconnect. A verified photo already being published finishes saving. Earlier saves remain intact.
4. Select **Disconnect**. If Frameport switched the Mac away from another network, it can ask macOS to rejoin that network using saved credentials. This is best effort and skips a different network you joined yourself.

Both apps preload the next page during idle time. Use **Shooting date** to jump to the first page containing that day. **Select page** adds the selectable photos on the current page. Selections carry across jumps. The local preview cache is limited to 128 MiB. **Clear thumbnails** in Storage settings removes stored previews and leaves imported files alone. Cached previews are checked against fresh camera metadata. Orientation corrections apply only to previews.

Click a photo and Shift-click another to select a range across rows or pages. Shift-click again to adjust the endpoint. Regular clicks toggle individual photos. Frameport checks skipped items during import. **Clear** resets the selection.

Frameport remembers the window size and position between launches.

Choose **Connect to X-E5** for automatic setup. If joining fails, retry or open Wi-Fi settings directly from the connection screen.

For manual setup, disconnect first. On Android, open **Settings → Diagnostics → Manual connection**. On Mac, open **Settings → Advanced → Diagnostics → Manual connection**. Logging can stay off. Set the camera IP and whether to join Wi-Fi automatically, then scan for the X-E5. If you already joined the camera network, choose **Open existing Wi-Fi gallery** instead. Manual overrides apply only to that connection.

Settings includes appearance, automatic gallery opening and Wi-Fi restoration. In automatic setup Frameport repeats the normal camera Wi-Fi request up to three times when the X-E5 continues to report Wi-Fi off. If needed, use the manual controls after the timeout.

### Gallery tools

Choose photos and press **Import**. If any have already been imported, you can skip duplicates or save additional copies. RAW and JPEG files are checked separately.

A checkmark means Frameport found a recorded copy in the current destination with the expected filename and byte count. A half-filled circle means one file of a RAW + JPEG pair is present. On Mac, hover over the badge for its path or right-click the photo and choose **Show in Finder**.

Frameport rechecks the visible page in the background and checks selected originals again before offering to skip duplicates. It checks the folder and the corresponding Year/YYYY-MM-DD subfolder. Files moved elsewhere, renamed by hand or unavailable to the app may appear unmarked. This check does not compare file contents. For history from earlier releases, only the original filename and camera-reported size are available for matching.

Each device maintains its own history. **Settings → Storage → Import history** lets you clear all destinations on that device after confirmation. Photos stay in place. Cleared entries no longer generate badges or duplicate prompts until you import again.

**RAW** and **JPEG** show one format. **Prefer RAW** hides a corresponding JPEG. **Pairs** groups matching files by camera folder, base name and capture time. Selecting the tile selects both originals.

On Android, the format filter sits beside Shooting date. Tap the bottom-right grid button to choose two, three or four columns. The bottom-left folder button opens the import destination controls.

On Mac, click the page number, enter a page and press Return. Escape cancels. Command–Left/Right moves one page and adding Shift jumps to the first or last page. Drag the bottom-right slider to adjust thumbnail size. Click **Auto** or double-click the slider to restore automatic sizing.

For the temporary Mac diagnostic, connect to the gallery and choose **Settings → Advanced → Wi-Fi deletion support → Check support**. To check a specific file, select only that photo. With no selection, Frameport checks the first item on the page. For paired files it checks the primary file. The report includes the filename, protection flag and available storage access information. No deletion is attempted.

- Under **Settings → Advanced → Wi-Fi deletion support**, choose **Compare handles** to check a gap in the fresh gallery list and the number just above its highest handle. Each comparison first reads a known gallery photo.
- For an optional third comparison, select one disposable photo and choose **Remember selected photo**. Keep Frameport running, disconnect, remove the photo manually on the camera and reconnect with the same card. Choose **Compare handles** again. Frameport skips a remembered handle that is still listed or reused.
- These buttons only request the gallery list and photo metadata. A missing handle does not establish deletion support. The separate **Active diagnostic** retains its existing safeguards and can send a real DeleteObject command.

- Mac adds **Settings → Advanced → Manually removed photo · active diagnostic**. This experimental test sends a real DeleteObject command. Unexpected firmware behavior could delete photos. Use only a dedicated spare card containing disposable photos.
- Connect automatically with at least two separate test photos. Select one unpaired photo and choose **Prepare sample**. Verify the filename, disconnect without quitting, manually delete only that photo on the X-E5 and reconnect with the same card. Choose **Review test…** and confirm both conditions before **Run active test**.
- Frameport compares the reported handles against the saved list minus the sample. It verifies a control photo and requires three Device Busy replies for the missing handle. These checks cannot prove the handle is invalid or identify the physical card. One command is permitted without retries. The report compares fresh inventories when the connection remains available. If the outcome is unknown or the inventory changes, stop and inspect the card.
- The read-only comparisons and original fixed-handle diagnostic retain their previous behavior. No gallery delete control was added.

**Test invalid handle…** is a separate active Mac diagnostic. Use a spare card with only disposable photos. Unexpected firmware behavior could cause data loss. No selection is needed. After confirmation, Frameport checks the fixed handle `0x6A4B5C3D` against the session and a fresh camera index. Each attempt checks the same real photo’s metadata before querying the test handle. If either GetObjectInfo read returns Device Busy (`0x2019`), Frameport retries the comparison up to twice, waiting 0.5 then 1.5 seconds and refreshing the index each time. Only a verified control photo followed by a matching GetObjectInfo rejection of `0x2009` for the test handle permits one DeleteObject command for that handle per connection. The command is never retried automatically. Use **Copy** to share the result. A reply of `0x2005` indicates an unsupported operation in this session. A reply of `0x2009` alone cannot establish permission to delete real files. If the camera reports success or the response is lost, stop and inspect the card.

On Mac, click a thumbnail to toggle selection or Shift-click to extend a range. Double-click a thumbnail, hover and click its expand button, or press Space with a selection to preview inside the window. Use the arrow keys to browse and Escape or Space to close. Click the image to hide or show controls. Double-click to switch between fit and 100% of the decoded preview. Scroll or pinch over a preview to zoom toward the pointer. Hold the left mouse button and drag to pan while zoomed in. Click the zoom percentage to fit and recenter the photo.

On Android, long-press a thumbnail to start selecting. Tap more photos to select or deselect them. Start dragging sideways across the grid to select a range, then move across rows. Drag back to shrink the range. A vertical swipe still scrolls. Clear the selection to open previews with a tap again. Drag selection stays on the current page and skips unloaded thumbnails. To span pages, select the two endpoints and choose **Select between** above the grid.

In the Android viewer, tap the photo to hide or restore the controls. Tap the circle at the top right to toggle selection. Double-tap the image to switch between fit and 100% of the decoded preview. Use the arrows beside the photo count to browse. When zoomed in, tap **Fit to screen** to reset the view.

Pinch to zoom, drag to pan and use the navigation buttons to browse. You can select photos in the viewer. Frameport tries to read the embedded JPEG for RAF files (up to 16 MiB) or the original JPEG (up to 32 MiB) into memory. If unavailable, it keeps the thumbnail. Opening a preview does not import the photo.

In Storage settings, enable **Organize by shooting date** to save into subfolders such as `2026/2026-12-15`. This is off by default. Undated photos stay in the selected folder.

## Faster Bluetooth setup

Camera stats and automatic photo setup share a single CoreBluetooth identifier. After a successful stats transfer or camera Wi-Fi startup, Frameport stores it in `~/Library/Application Support/Frameport/last-camera`. Removing that file while Frameport is closed resets the shortcut. It contains no camera report, photos or Wi-Fi credentials.

The first connection scans for an X-E5. For automatic gallery connections on Mac, Frameport checks for startup advertisements from the remembered X-E5 for up to two seconds before trying a direct connection. If the saved peripheral is unavailable, fails to connect or takes longer than six seconds, Frameport scans again. Each connection still checks the camera services and performs the normal pairing handshake.

### Remote wake

On Mac and Android, automatic gallery setup can wake a paired X-E5 from sleep with the switch **ON** or from standby with the switch **OFF**. You can browse previews and import originals, including RAF files. The camera must still be broadcasting over Bluetooth. There is no verified maximum time since switch-off for this feature.

Enable **Network/USB Setting → Bluetooth/SMARTPHONE SETTING → CONNECT WHILE POWER OFF**. Connect once with the X-E5 switched on, then disconnect. Switch it off and choose **Connect to X-E5**. Leave competing camera apps disconnected. Frameport must recognize the same peripheral during startup and after the Bluetooth handoff. Camera Stats and Backup & Restore also check for a matching startup signal on both platforms. These tools stay on Bluetooth. Manual pairing skips remote wake.

On Android, use automatic setup with the bonded X-E5. Frameport first opens a dedicated Bluetooth link to wake the camera. It waits up to 6.5 seconds for that link to end, then scans for up to 8 seconds for the same camera’s normal broadcast. The first gallery connection waits until at least 7 seconds have elapsed since the wake request, including time spent connecting and scanning. If the scan misses it, Frameport still tries to connect directly. Gallery registration gets up to three attempts. The first attempt waits 300 ms after a fresh normal broadcast and successful MTU negotiation above 23. Other attempts wait 800 ms, or 2 seconds if the MTU is still at the default size or unknown. Stop cancels the sequence. Keep Frameport in the foreground during interval measurements. Android may throttle repeated scans. If detection fails, turn the switch on and reconnect.

Frameport shows **Waking your X-E5 from sleep…** or **Waking your powered-off X-E5…**. Mac and Android allow up to three gallery connection attempts after wake. With diagnostics enabled, **Copy Bluetooth log** appears beside Cancel after a Mac setup failure and beside Stop during Android setup. A Bluetooth error during startup can still be followed by a successful connection. Frameport confirms the handoff when the same paired camera connects for gallery access.

Choose **Disconnect**. Frameport releases Bluetooth and lets the X-E5 manage its own power. To check the result, enable **Settings → Advanced → Record diagnostics** before connecting and leave Frameport open for 22 seconds on Mac or 65 seconds on Android. It listens for the same camera’s sleep or standby broadcast in the background. You can reconnect immediately, which cancels the check. A timeout or interruption leaves the result unknown.

On Mac, click the Bluetooth reading to see available wake details or click Wi-Fi for network details. Amber indicates a weak reading (below −80 dBm for Bluetooth or −72 dBm for Wi-Fi). These thresholds are approximate. With **Record diagnostics** enabled, look under **Settings → Advanced → Gallery** for RAW transfer status. Bluetooth signal strength comes from nearby advertisements during discovery and from the active Bluetooth link while browsing. A less negative dBm reading indicates a stronger signal. Stale readings disappear.

**Bluetooth interval test** (under **Settings → Diagnostics** on Android and **Settings → Advanced** on Mac) includes **Measure interval**. Wait for any active post-disconnect scan to finish, leave the saved X-E5 switched off and start the test. Frameport listens for 60 seconds without connecting. **Copy interval log** includes reception times, signal strength, the first detection delay and the minimum, median and maximum gaps between valid reports. Incomplete packets and callbacks less than 10 ms apart do not count toward the interval. The operating system may miss or batch broadcasts, so these are estimates. Repeat after a longer standby to compare. Cancel the test or start a connection at any time.

Automatic photo setup initially subscribes only to Wi-Fi and transfer status. It adds the other notifications if the camera still reports Wi-Fi off at the first retry. **Manual connection** always scans with the full setup. Backup and restore also keep the full setup.

## Camera stats

Turn on the X-E5, disconnect the gallery and close other camera apps. In **Camera stats**, choose **Read from camera**. Frameport requests a report over Bluetooth without joining camera Wi-Fi. It displays the counters the camera supplies, including total shots, mechanical shutter (rear curtain), electronic shutter, lens attachments and operating time. Front and rear curtain counts can overlap. Frameport also reads the mounted lens name when available. Results stay in memory for this session. On Mac, choose **Camera stats** under **Settings → Advanced** to review the recorded log.

The initial stats request reads the status fields and registers for report and file notifications. If the first power status is unknown (F90F = 0), Frameport adds the remaining Bluetooth subscriptions and checks the power status once more. On Mac, Camera Stats and Backup & Restore can reconnect once to the same remembered X-E5 if registration times out or the Bluetooth connection drops during registration. Permission and pairing errors require attention. Frameport never replays an active backup or restore.

On Android, stop location sharing before using camera tools. If registration fails with GATT 133, Camera Stats and Backup & Restore can reconnect once to the same bonded X-E5. This happens before any file operations. Camera Stats shares that one reconnect with report readiness recovery. Frameport allows up to 1.5 seconds for a recently closed location connection to clear.

On both platforms, if the camera reports state 0, Frameport checks for a missing lens reading once and waits for a ready notification. It retries after one second, waits two seconds before the last request on that link, then listens for three more seconds. A lens is optional. Choose **Cancel** on Mac or **Stop** on Android while connecting, waiting or reading. Once the report arrives, let Frameport acknowledge it. On Android, if a read fails, choose **View diagnostics** when recording is enabled or **Try again** to start a new read.

If stats remain unavailable or the first acknowledged request goes unanswered for four seconds, Frameport tries a full Bluetooth setup with the same X-E5, provided registration has not already used the single reconnect. On Mac, use **Cancel** while connecting to stop the reconnection. A transfer already underway is never restarted. Verified shot counts appear while optional details load. **Camera stats diagnostics** shows each request and connection. Frameport keeps diagnostics in memory until replaced or the app quits. Clipboard copies and files you save separately can remain.

Choose **Expand all** for controls, power, viewfinder, sensor maintenance, temperature warnings, connection settings and activity logging flags. Optional details such as lens firmware and current charge depend on readable Bluetooth characteristics. The battery wear scale runs from 0 to 100, with higher values indicating more wear. The camera's shutter reference count does not predict remaining shutter life.

**Reveal full report** shows the verified camera JSON, including fields with unknown meanings or unavailable values, and the additional Bluetooth readings. Serial numbers and error logs may appear here. The app keeps this report in memory, hides the private view when the panel closes and excludes private fields from **Copy diagnostics**. Camera stats leaves the camera's preferences unchanged. It does not request Wi-Fi credentials, photos or the separate activity log.

## Backup & Restore

On Mac, **Camera stats** and **Backup & Restore** are below the connection panel on the start page. Disconnect from the gallery to return there. To start a settings transfer, finish any import and select **Disconnect** in the gallery or **Cancel** during Mac setup. Open **Backup & Restore** again. Turn on your X-E5 and disconnect other camera apps. Give the backup a name and select **Back up now**. Frameport uses Bluetooth for this operation and leaves Wi-Fi alone.

Choose **Cancel** while connecting to stop a request. Once a transfer starts, keep the camera on and Frameport open. A backup shows bytes received because the camera does not provide the compressed size in advance. A restore shows the percentage sent. Wait for the camera to acknowledge completion.

On Mac, enable **Record diagnostics** before starting and choose **Backup & Restore** in Advanced settings to review a stalled transfer. On Android, enable **Settings → Diagnostics → Diagnostic logging** before starting. After the operation, return there to copy the latest **Backup & Restore diagnostics** or **Camera stats diagnostics**. The F14E write acknowledgement confirms delivery of the request. Frameport waits for state 1 on 1143 before starting the transfer. It checks the link and subscription after ten seconds of silence and requests the state directly if the camera supports reading it. The setup reads camera status over Bluetooth without starting Wi-Fi.

Transfer diagnostics shows block sizes, cumulative bytes, checksum status and the C922 file header summary. On X-E5 firmware 01.12, the camera reports the expanded size of the zlib settings. Frameport verifies the compressed stream, its Adler-32 checksum and the expanded byte count. It saves the original compressed bytes for restore. When you open Backup & Restore, Frameport rechecks unverified 0.23 copies locally using the saved header and the original SHA-256 digest. A matching copy shows **Verified from compressed backup**. This check leaves the file unchanged. If the checksum passes but file details remain uncertain, Frameport keeps an **Unverified** copy with the original header when available. Restore stays disabled for that copy. If this happens during a safety backup, Frameport stops before sending settings. Share only the diagnostics when reporting errors.

Select **Restore** on a verified copy and choose **Prepare restore**. Frameport requires a matching camera firmware version, saves and checks a new safety backup, then asks before it sends the selected settings. Canceling leaves the safety backup on the Mac. Keep the camera charged and awake during transfer. Check the camera after a restore, especially if it disconnects. There is no automatic retry of a restore.

On Mac, choose **Import…** to add a trusted Frameport backup. Beside **Restore**, open the menu to rename, export or delete a copy. Export to a new filename. **Show in Finder** opens `~/Library/Application Support/Frameport/Camera Backups`. Keep these files private. The local .fpbackup format wraps the unmodified settings data and metadata with a SHA-256 integrity check. It is not encrypted. Only restore your own trusted Frameport backups. The app does not import XApp archives.

The implementation follows the Bluetooth file service in Android XApp 2.7.6(1), version code 65. Its 120-byte packets, final checksum and camera state notifications were studied from the supplied package. Automated tests exercise simulated responses. A physical X-E5 restore remains unverified. Keep an independent XApp backup before testing this feature.

## History and verification

[CHANGELOG.md](CHANGELOG.md) lists the release history. Commits for 0.1 through 0.18 represent saved or reconstructed source snapshots. Their Git timestamps reflect the import. The original development commits and intermediate edits were unavailable. Versions 0.15 and 0.16 were reconstructed using their saved UI files and adjacent source revisions. The early investigation notes describe the prototype and are historical.

Automatic Wi-Fi retries were tested with simulated responses. An X-E5 user confirmed automatic connection works in 0.18. Keep personal diagnostics and captured network traffic out of the repository.

Frameport is independent of Fujifilm. See [Notices.txt](Notices.txt) for third-party notices.
