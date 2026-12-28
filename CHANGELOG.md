# Frameport releases

Versions 0.1 through 0.18 were assembled from surviving release snapshots in release order.

## 0.53.9 · Android prerelease

- After a minimized import succeeds, a floating confirmation above the page controls offers Open folder without shifting the grid. It respects Android’s accessibility timeout. Interrupted imports still show the full report.
- Short filenames use one line, with a second line available for longer names. Bluetooth and Wi-Fi readings are slightly larger.
- Camera stats and Backup & Restore now have icons. Connection tips has less surrounding space and retains its full touch target.
- The downloaded-photo badges and recent import summary remain unchanged.

Signed universal APK for arm64-v8a and x86_64. Physical phone and X-E5 testing is pending.

## 0.53.8 · Android prerelease

- Simplified Wi-Fi instructions and moved connection diagnostics to the overflow menu. The password closes after joining, and errors still show recovery details.
- Combined the gallery heading, camera status and signal readings. Disconnect stays visible and still checks for unsaved selections.
- Added page thumbnail counts and a thin loading bar. Refresh stays in place while loading.
- Distinguished downloaded originals from selected photos with a download-complete badge.
- Smoothed transfer speeds and delayed the first estimate until three seconds of samples are available. The estimate carries across file changes.
- Grouped the import percentage with the title, showed total bytes when known and put gallery and stop actions side by side where space allows.
- Added Disconnect camera to the successful import sheet alongside Done and Open folder.

Universal arm64-v8a and x86_64 APK. Physical device and camera checks are pending.

## 0.53.13 · Mac prerelease

- Removed the temporary Wi-Fi deletion checks and active tests from Mac Settings, along with their camera commands and saved sample state. Normal gallery imports and diagnostic logs remain available.
- Documented the X-E5 firmware 1.12 results in Investigation.md. The tested Wi-Fi gallery session rejected the standard deletion command with Operation Not Supported. The reported inventory stayed at 99 identical handles.

Requires Apple silicon and macOS 26 or later. Cross-compiled and ad hoc signed without Apple notarization. Native runtime and physical camera checks are pending.

## 0.53.12 · Mac prerelease

- Mac adds **Settings → Advanced → Manually removed photo · active diagnostic**. This experimental test sends a real DeleteObject command. Unexpected firmware behavior could delete photos. Use only a dedicated spare card containing disposable photos.
- Connect automatically with at least two separate test photos. Select one unpaired photo and choose **Prepare sample**. Verify the filename, disconnect without quitting, manually delete only that photo on the X-E5 and reconnect with the same card. Choose **Review test…** and confirm both conditions before **Run active test**.
- Frameport compares the reported handles against the saved list minus the sample. It verifies a control photo and requires three Device Busy replies for the missing handle. These checks cannot prove the handle is invalid or identify the physical card. One command is permitted without retries. The report compares fresh inventories when the connection remains available. If the outcome is unknown or the inventory changes, stop and inspect the card.
- The read-only comparisons and original fixed-handle diagnostic retain their previous behavior. No gallery delete control was added.

Requires Apple silicon and macOS 26 or later. Cross-compiled and ad hoc signed without Apple notarization. Native runtime and physical camera testing are pending.

## 0.53.11 · Mac prerelease

- Under **Settings → Advanced → Wi-Fi deletion support**, choose **Compare handles** to check a gap in the fresh gallery list and the number just above its highest handle. Each comparison first reads a known gallery photo.
- For an optional third comparison, select one disposable photo and choose **Remember selected photo**. Keep Frameport running, disconnect, remove the photo manually on the camera and reconnect with the same card. Choose **Compare handles** again. Frameport skips a remembered handle that is still listed or reused.
- These buttons only request the gallery list and photo metadata. A missing handle does not establish deletion support. The separate **Active diagnostic** retains its existing safeguards and can send a real DeleteObject command.

Requires Apple silicon and macOS 26 or later. Cross-compiled and ad hoc signed without Apple notarization. Native runtime and camera checks are pending.

## 0.53.10 · Mac prerelease

- **Settings → Advanced → Wi-Fi deletion support → Test invalid handle…** compares a real gallery photo’s metadata with the fixed test handle. The report identifies which read returned Device Busy (0x2019).
- Busy GetObjectInfo reads allow two more attempts after 0.5 and 1.5 seconds. Each attempt refreshes the gallery list and verifies the same control photo. Only an explicit InvalidObjectHandle (0x2009) for the test handle after a successful control read permits the active command.
- Use a spare card with disposable photos only. Unexpected camera behavior could cause data loss. DeleteObject is limited to the fixed test handle, once per connection, with confirmation and no retries. Check support remains read-only.

Requires Apple silicon and macOS 26 or later. Cross-compiled and ad hoc signed without Apple notarization. Native runtime and camera checks are pending.

## 0.53.9 · Mac prerelease

- Settings → Advanced → Wi-Fi deletion support now offers a separate **Test invalid handle…** diagnostic. **Check support** remains read-only.
- Use a spare card with only disposable photos. Unexpected camera behavior could cause data loss. Confirming the test authorizes one real DeleteObject request for a fixed test handle, independent of your selection.
- Frameport checks the cached and fresh gallery lists and requires GetObjectInfo to return InvalidObjectHandle before sending the command. No automatic retries. Copy the report to review the response. A rejected handle cannot establish permission to delete actual photos.

Requires Apple silicon and macOS 26 or later. Cross-compiled and ad hoc signed without Apple notarization. Native runtime and camera checks are pending.

## 0.53.8 · Mac prerelease

- Click the page number to type a destination. Return jumps, Escape cancels, and First page and Last page remain available. The footer shows the full photo range.
- Click Auto or double-click the thumbnail slider to fit complete rows to the window. Pages still contain up to 24 photos.
- The gallery highlights the selection count and enabled Import action. Clear appears only when needed.
- Settings → Advanced → Wi-Fi deletion support now checks storage access and photo protection even when GetDeviceInfo returns no data. Select a photo first or use the first item on the current page. The report includes the sampled filename.

The check reads metadata only. It never attempts deletion. Storage permissions and protection flags alone cannot establish whether the gallery accepts deletion requests.

## 0.53.7 · Mac prerelease

- Added a temporary read-only check for advertised Wi-Fi deletion support in Settings → Advanced. Connect to the gallery and click Check support to get a copyable report. No deletion is attempted.

## 0.53.7 · Android prerelease

- Browse uninterrupted after a minimized import. A five-second confirmation offers Open folder. Partial imports and errors still show the full report.
- Give the transfer a moment to establish its speed, smooth the overall estimate and keep the progress panel steady between photos.
- Replace disabled filters with compact progress while browsing during an import.
- See the current page in Go to page, type immediately and submit from the keyboard. Hold the previous or next arrow to jump to the first or last page.
- View selectable diagnostic logs with highlighted timestamps and copy the full report. Manual connection now follows the logs.
- Explain why camera Wi-Fi has no internet access during setup.
- Show the recent import summary in the import folder card.

## 0.53.6 · Mac and Android prereleases

- Browse other pages during import. Cached thumbnails stay available. On supported devices Frameport can load one missing thumbnail between originals and resumes normal loading after the batch.
- Refresh keeps the current page, selection and loaded thumbnails. Frameport checks image metadata in the background and updates changed thumbnails.
- Jump directly to a page, go to the first or last page and see the visible photo range.
- Follow one overall time estimate during multi-photo imports with a smaller progress bar for the current file.
- See which stage of disconnection is in progress.
- Mac adds Command–Left/Right for adjacent pages and Command–Shift–Left/Right for the first and last pages. Android adds Browse gallery and a compact import bar with Details and Stop.

## 0.53.5 · Mac and Android prereleases

- Gallery checkmarks now reflect copies in the selected destination. Frameport checks the saved name and byte count, including date folders and automatically renamed imports.
- Visible photos are rechecked in the background. Changing folders, returning to the gallery and refreshing update the badges.
- A half-filled circle means only one file in a RAW + JPEG pair is present. Selection stays separate.
- Import checks the selected originals again before offering to skip duplicates.
- Settings → Storage → Clear import history removes records across destinations and leaves photos untouched.
- Mac adds saved paths on hover and Show in Finder.
- Both platforms use local builds, tests and release publishing. The Mac build can cross-compile on Linux. Native smoke testing runs locally on a Mac.

## 0.53.4 · Mac and Android prereleases

- Separated Mac gallery placeholders from photo tiles to address a blank first page. Balanced automatic columns while retaining manual thumbnail sizing. Refined window resizing on disconnect.
- Tightened Android gallery controls, reserved Select between for gaps and gave Import the full row otherwise.
- Both apps improve connection steps, filename readability, preview controls, imported badges and pagination. Single-photo progress uses one bar, batches include in-flight bytes, and short imports show seconds.
- Camera communication and transfer timing are unchanged.

## 0.53.3 · Mac and Android prereleases

- Aligned connection messages, elapsed timers, gallery loading placeholders, current-file progress, completion summaries and recent import shortcuts. Background alerts depend on notification permission.
- Mac adds adaptive default thumbnail sizing, Select page, a zoom overlay, current-photo thumbnails, Dock progress and About information in Settings.
- Android adds a contextual range selection action alongside import on tall screens, tighter spacing and a simplified success sheet with Open folder.
- Camera communication and transfer timing are unchanged.

## 0.53.2 · Mac prerelease

- Camera Stats and Backup & Restore can wake the remembered X-E5 from sleep or standby and reconnect once after a temporary registration failure. Recovery never repeats a transfer already in progress.
- Camera Stats waits progressively for a busy camera and checks a missing lens reading again. Cancel while connecting, waiting or reading, up to the final acknowledgement.
- Clearer Bluetooth messages accompany technical diagnostics. Reports show readable operating times, clearer labels and “Not available” for invalid dates. The original report remains accessible.

## 0.53.1 · Mac prerelease

- The Mac viewer now shows a thin loading bar below the filename while fetching a larger preview, matching Android.

## 0.53.2 · Android prerelease

- Camera Stats and Backup & Restore can wake a paired X-E5 from sleep or standby. If Bluetooth registration fails with GATT 133, Frameport can reconnect once to the same camera before file operations begin. Active transfers are never replayed.
- Bluetooth errors show recovery guidance. Technical details remain available in recorded diagnostics.
- Camera Stats uses clearer labels, hours and minutes for operating time, and “Not available” for invalid dates. Reveal full report retains original values.
- The gallery toolbar offers Select page and Clear. Month headings stay visible while scrolling through shooting dates. A thin progress bar shows when a larger preview is loading.

## 0.53.1 · Android

- Camera stats waits longer when the X-E5 is busy and checks a missing lens reading again. Stop a read, retry a failure or open its recorded diagnostics directly.
- Camera tools allow a recently closed location connection to clear. Active location sharing reserves room for status changes and shows timed diagnostic events.
- Shooting dates are grouped by month with page numbers. The gallery adds space below the filters and subtly pulses loading thumbnails.

## 0.53.0 · Android prerelease

- Connect from the top of the home screen. Connection steps appear when needed, with clearer wake and Wi-Fi messages.
- Find Diagnostics under Advanced and open licenses separately under About. Storage now shows thumbnail cache usage.
- Select between stays beside Shooting date during selection. Long-press to begin, tap or drag to add photos and use Select page for the current page.
- Use the footer to change the import folder or choose two, three or four columns. Frameport remembers your choice.
- Visible thumbnails load first with placeholders and a short fade. Refresh retains your place and selection. Tap signal readings for details. Weak readings appear in amber.
- Double-tap to switch between fit and 100% of the decoded preview. Tap once for controls and use the top-right circle to select.

## 0.53.0 · Mac prerelease

- Browse with a single adaptive gallery toolbar. The footer combines the destination menu, paging and a thumbnail size slider.
- Hover for the preview button, double-click a photo or press Space with a selection. Selected thumbnails have an accent outline and checkmark.
- Click the preview to hide controls. Double-click to switch between fit and actual preview pixels. Click the zoom percentage to fit.
- The connection window starts smaller and adapts to its content. Settings sizes follow the selected tab.
- Click a signal reading for connection details. Weak signals appear in amber. RAW acknowledgement is available in Gallery diagnostics when recording is enabled.

## 0.52.5 · Android prerelease

The Android photo viewer now uses borderless controls on black. A checkmark in an accent-colored circle marks selected photos. Tap the photo to hide or restore the controls. You can still swipe between photos while the controls are hidden. When zoomed in, use **Fit to screen** beside the navigation arrows.

## 0.52.4 · Android prerelease

Use the circular close button to return to the gallery. A checkmark and a highlighted **Selected** button show which photos are queued for import. Browse with the arrows beside the photo count. **Fit to screen** appears when zoomed in. Loading and thumbnail warnings now appear beneath the filename.

## 0.52.3 · Mac and Android prereleases

Removed the gallery-wide Import new action. Manual imports still check for duplicates and let you choose whether to save another copy.

Android · Long-press a thumbnail to start selecting. Tap more photos to select or deselect them. Start dragging sideways across the grid to select a range, then move across rows. Drag back to shrink the range. A vertical swipe still scrolls. Clear the selection to open previews with a tap again.

## 0.52.2 · Mac and Android prereleases

Mac · Scroll or pinch over a preview to zoom toward the pointer. Hold the left mouse button and drag to pan while zoomed in. Choose Fit to recenter the photo.

Android · The format filter sits beside Shooting date. Import new is beside the page controls at the bottom of the gallery. To change the destination, choose **More options → Save location**.

## 0.52.1 · Mac and Android prereleases

Mac · Previews fit the current window and leave its size and full-screen state unchanged.

Android · Tap a thumbnail to preview it. Long-press to select or deselect it for import. To select a range, long-press both endpoints and choose **Select photos in between** above the thumbnails.

## 0.52.0 · Mac and Android prereleases

- Mark previously imported photos and offer to skip them or import another copy.
- Use **Import new** to review new files across all pages of the current format filter.
- Filter by RAW or JPEG, prefer RAW, or group matching RAW and JPEG files into one selectable tile.
- Enable **Organize by shooting date** in Storage to save into folders such as `2026/2026-12-15`.
- Try the experimental full-screen viewer. Use the expand icon on a thumbnail to zoom, browse and select photos.

Import history starts with this version, stays on this device and covers all destinations. The first gallery check may take a while. Large previews need testing on the X-E5 and can fall back to thumbnails.

## 0.51.7 · Android prerelease

Reuse verified metadata within the current gallery, send raw thumbnails across JNI and update individual tiles. Hidden galleries pause preview loading. Reduce cache maintenance and calculate remaining batch bytes incrementally.

## 0.50.10 · Mac prerelease

Reuse verified thumbnail metadata within a gallery session, send image bytes directly to Swift, update individual tiles and reduce cache maintenance. Hidden windows pause thumbnail and signal work while imports continue with fewer progress updates. Batch estimates use running totals.

## 0.50.9 · Mac prerelease

Reduced the height of the Bluetooth glyph in both signal meters and increased the toolbar’s leading inset.

## 0.51.6 · Android and 0.50.8 · Mac prereleases

Removed the optional camera capability check and its Bluetooth log entries on both platforms.

## 0.51.5 · Android and 0.50.7 · Mac prereleases

Batch estimates use recent elapsed times and available gallery sizes. Automatic setup reports Wi-Fi function versions in the Bluetooth log with diagnostics enabled. Android pauses active location sharing during gallery access and resumes on disconnect or cancellation unless explicitly stopped.

## 0.51.4 · Android prerelease

The overall time remaining stays under the batch progress bar between photos. The current photo has its own estimate.

## 0.51.3 · Android and 0.50.6 · Mac prereleases

Manual connection controls are now in Diagnostics without requiring logging. Automatic setup stays on the start screen, with retry and Wi-Fi settings available when joining fails.

## 0.51.2 · Android prerelease

Connection updates appear under the active Bluetooth, Wi-Fi or gallery step. The connecting line changes to the theme accent as each step is reached. Pairing, Wi-Fi recovery and gallery retry controls appear with their steps.

## 0.51.1 · Android prerelease

The gallery connection row now has a visible Disconnect action. Tap the camera name or signal readings for connection details. The Bluetooth symbol is shorter and centered beside Wi-Fi.

## 0.51.0 · Android prerelease

Compact camera shortcuts, folder controls and camera stats confirmation. Improved connection steps and retry actions, segmented location frequency controls, backup menus, gallery selection and import progress. The import sheet uses cached previews when available. Camera communication and background sharing are unchanged.

## 0.50.2 · Android prerelease

Pause signal and progress polling while hidden, limit decoded thumbnail memory, reduce redundant gallery updates and refresh visible import progress every 250 ms. Background location sharing and camera transfers are unchanged.

## 0.50.5 · Mac prerelease

Optimized Swift compilation and linking, separate debug symbols, background image decoding, memory-aware thumbnail caching and event-driven gallery updates. Signal sampling and next-page preloading pause while minimized.

## 0.50.1 · Android prerelease

Release builds use R8 code shrinking and Android resource shrinking. One signed APK still supports ARM64 and x86-64. The native camera entry point keeps its original name.

## 0.50.0 · Android prerelease

The Android interface now uses Kotlin, Jetpack Compose and Material 3 Expressive. Native screens cover connection setup, the camera gallery, import progress, camera stats, Backup & Restore, location sharing, settings and diagnostics. The Go camera protocol, Android location service, app ID and storage paths remain in place. Install over 0.45.0 to retain private app data.

## 0.45.0 · Android

Android gallery redesign with Material You colors, larger uncropped thumbnails, adaptive columns and a compact Bluetooth and Wi-Fi status row. Tap the status row for RAW and connection details. More options includes Settings, Disconnect and gallery diagnostics when logging is on.

Select photos to reveal a selection toolbar and a fixed Import button. Hold the last photo to extend a range. Back or X clears selection. Select all applies to the current page. Tap the folder in the bottom bar to change or open it.

The transfer sheet shows overall and current photo progress, time remaining, download speed and Stop now. No changes to camera communication or file transfer behavior.

## 0.50.4 · Mac prerelease

Distinct Bluetooth and Wi-Fi icons beside signal readings in setup and the gallery.

## 0.50.3 · Mac prerelease

Fixed automatic Wi-Fi joining and Retry automatic join on Mac. Both use the configured camera IP address, falling back to 192.168.0.1 when blank. Invalid addresses now produce an immediate error instead of waiting for network verification to time out.

With diagnostics enabled, Bluetooth rediscovery reports how long macOS took to start scanning, how many callbacks arrived and when the paired X-E5 was seen. Photo transfers and Bluetooth timing are unchanged.

For Apple silicon and macOS Tahoe 26 or later. This prerelease is ad hoc signed and has no Apple notarization.

## 0.44.1 · Android

Automatic setup shows live Bluetooth, Wi-Fi and gallery progress under the active step. Completed steps show a checkmark. The spinner stops when you need to take action. Manual setup and camera communication are unchanged.

## 0.50.2 · Mac prerelease

The connection window starts at 620 × 660 points and expands for the gallery. Drag the edges to set your preferred size for each view. Frameport remembers both sizes and respects full screen and Reduce Motion.

The gallery uses larger previews with the original aspect ratio, a compact toolbar and selection controls beside the date menu. Each page still holds 24 items.

For Apple silicon and macOS Tahoe 26 or later. This prerelease is ad hoc signed and has no Apple notarization.

## 0.50.1 · Mac prerelease

Mac interface refinement for Apple silicon and macOS Tahoe 26 or later.

- Bluetooth and Wi-Fi readings sit beside their connection steps. In the gallery, both readings appear next to Disconnect. Frameport only shows a Wi-Fi reading when it can verify the camera network.
- A three-step progress panel shows completed steps, the active task and the next action. RAW status and Cancel stay in the footer.
- Automatic setup hides password, retry and gallery controls until needed. With diagnostics enabled, a failed setup also offers Copy Bluetooth log. Manual setup remains available.
- The start page puts Connect to X-E5 above manual setup, Camera stats and Backup & Restore.

This prerelease is ad hoc signed and has no Apple notarization. Android and the camera protocol are unchanged.

## 0.50.0 · Mac prerelease

Frameport for Apple silicon Macs now requires **macOS Tahoe 26 or later**.

- The new SwiftUI interface uses native Liquid Glass controls, a floating gallery action bar and a macOS Settings window.
- The Mac app calls the Go camera engine directly. It no longer loads a WebView or starts a local HTTP server.
- Existing backup files, saved preferences, pairing information and import destinations use the same storage locations.

This is a prerelease for hardware testing. The build has an ad hoc signature and no Apple notarization. Keep an independent camera backup. Test connection, browsing, importing and disconnecting before relying on it in the field. Android is unchanged.

## 0.44.0 · Mac

- Moved Camera stats and Backup & Restore below the connection panel and kept Settings in the header. Grouped connection tips beneath the main and manual actions.
- Added live byte counts for stats and backup reads, restore progress by percentage and a Cancel button during connection setup.
- Added native backup import and export. Restore stays visible beside a menu for renaming, exporting and deleting copies.
- Centralized six diagnostic reports in Settings → Advanced and retained the latest gallery and photo logs in memory after disconnecting.

## 0.43.7 · Mac and Android

- Bluetooth diagnostics distinguish sleep (switch ON) from standby (switch OFF) after disconnecting. Listening ends on the first valid startup broadcast from the same camera.
- Group Mac resources and packaging under `mac/` and prefix Mac-specific Go files with `mac_`. The original root build command still works.

## 0.43.6 · Mac and Android

- Automatic gallery setup recognizes a paired X-E5 in sleep with the switch on. Wake messages distinguish sleep from power-off standby.
- Retry interrupted registration with the same camera up to twice after waking. Stop cancels recovery.
- With diagnostics enabled, copy the Bluetooth log beside Stop. Android keeps the log visible in Diagnostics during setup. Interval measurements remain unavailable during a connection.

## 0.43.5 · Android

- Added touch feedback for camera connections, selection, gallery navigation, expandable rows, location sharing, completed backups and restores, and import results. Turn it off under Settings → Appearance. Android’s system touch settings still apply.
- Removed extra space below collapsed Wi-Fi connection tips while keeping the full tap target.

## 0.43.4 · Android

- Expandable sections now use a centered 24 px Material Symbols Rounded chevron. It points up in the accent color when open and respects reduced motion.
- Tap anywhere on the heading to expand a section. A divider separates the nested license from the app description in About.

## 0.43.3 · Android

- Location sharing, Camera stats and Backup & Restore share a 60 px minimum height, 16 px corners and 12 px spacing. Camera shortcuts use 20 px icons.
- The header and connection steps take up less space. Connect has a rounded shape and Wi-Fi tips expand on demand.
- Buttons give visual feedback when pressed. Motion follows the device’s reduced motion preference.

## 0.43.2 · Android

- Open Settings from the gear in the header. Camera stats and Backup & Restore sit together below Location sharing on the start page.
- Camera stats and Backup & Restore have a clearer outline and a dimmer backdrop in both themes. Dark mode also uses lighter dialog and card surfaces.

## 0.43.1 · Android

- Backup & Restore and Camera stats now share a Material 3–style layout with a Bluetooth connection indicator and a bottom-right Cancel action during connection.
- Track bytes received during backup and the percentage sent during restore. Frameport still saves a safety backup and asks before replacing settings.
- Find both tools’ latest logs under Settings → Advanced → Diagnostics when recording is enabled.

## 0.43.0 · Mac

- Open a separate native Settings window with **⌘,**. Its toolbar remembers the last section. **⌘W** closes the focused window.
- Choose **General → Auto** to follow macOS appearance changes. Light and Dark remain available.
- Change the import folder, reveal it in Finder and manage the thumbnail cache in Storage. The main window keeps its folder controls.
- Find diagnostics and the Bluetooth interval test in Advanced. Open **About Frameport** from the app menu for version information, GitHub and licenses.

## 0.42.5 · Android

- One location sharing switch now covers background operation and automatic camera detection. Sharing stays off until you start it.
- Frameport pauses GPS between connections and keeps listening without a 15-minute cutoff. Stop in the app or notification ends the session and cancels recovery.

## 0.42.4 · Android

- Auto-detection keeps running after a swipe from Recents. Android can restart it for the same paired camera after reclaiming the process.
- Stop from Frameport or the notification to end sharing and cancel recovery. Standard sharing still ends on swipe.

## 0.42.3 · Android

- Enable **Auto-detect X-E5** in location settings to listen for the paired camera between uses, including with the screen locked. Stop from the app or notification to end listening and sharing.
- Only the home switch toggles sharing. The sliders open settings.

## 0.42.2 · Android

- Organize full-screen Settings into grouped cards with separate Location sharing and Diagnostics pages. Choose an optional wallpaper accent on Android 12 and later.
- Change the import folder, check cache usage and view the app version in Settings.
- Remove the Quick Settings tile. Use the home switch or notification Stop action.

## 0.42.1 · Android

- Start or stop location sharing from the home screen or the Frameport GPS Quick Settings tile. Long-press the tile to configure sharing.
- View camera status, last send time and accuracy. Starting a gallery connection stops sharing and displays a notice.
- Keep optional diagnostics and saved preferences. Remove temporary test coordinates after successful X-E5 geotagging and background tests.

## 0.42.0 · Android prerelease

- Share the phone’s location with a paired X-E5 over Bluetooth. Choose adaptive timing or a fixed interval from 5 seconds to 5 minutes.
- Start explicitly in Settings. Optionally continue with the screen locked. Stop from the home screen, Settings or the Android notification. No service runs between sessions.
- Test location changes with alternating Paris and London coordinates or advance manually. Test mode lasts one session and leaves Android location unchanged.
- View the current interval, last accuracy and last send time. GPS pauses while reconnecting. Camera geotagging and screen-off operation still need device verification.

## 0.41.12 · Android

- Bluetooth wake is now a supported gallery feature on Android and Mac. Pair once with the camera on and enable **Connect while power off**.
- Android keeps the 0.41.11 wake timings, automatic recovery and optional standby diagnostics. In three Pixel 11 Pro tests with the X-E5 switch off, gallery registration succeeded on the first attempt and standby was observed after every disconnect.
- The Mac app remains at 0.41.6.

## 0.41.11 · Android prerelease

- Allow up to 6.5 seconds for the X-E5 wake link and 8 seconds for its normal broadcast. Start the gallery connection no earlier than 7 seconds after requesting wake. Diagnostics show elapsed time and any remaining wait.
- Keep the conditional 300 ms registration delay, three registration attempts and optional 60-second standby observation.

## 0.41.10 · Android prerelease

- Shorten the dedicated wake link timeout from 6.5 to 3.5 seconds. The following scan still has its own 3.5-second window.
- Wait 300 ms before the first registration when the paired X-E5 sends a fresh normal broadcast and the link negotiates an MTU above 23. Log the delay with Diagnostics enabled.
- Keep the existing retry delays, three registration attempts and optional 60-second standby observation.

## 0.41.9 · Android prerelease

- After a confirmed standby broadcast, wake the paired X-E5 on a separate Bluetooth link. Wait for the camera to disconnect, then scan for its normal broadcast before registration.
- Fall back to a direct connection if the scan misses the camera. Keep the three registration attempts, automatic return to standby and optional 60-second standby check.

## 0.41.8 · Android prerelease

- After a confirmed standby start, reconnect directly to the same bonded X-E5 if the link drops or registration stalls. Try up to three links in one session. Stop cancels recovery.
- Allow extra time before registration, especially at the default MTU. Negotiate the MTU on each new link and preserve the wake origin and diagnostic history.
- Record registration steps and MTU callbacks with Diagnostics enabled. Listen for standby for up to 60 seconds after release. No power commands are sent.

## 0.41.7 · Android prerelease

- Check the paired X-E5’s Android scan record and raw advertising fields for Fujifilm startup services. Keep incomplete and conflicting records separate from verified standby reports.
- Allow copying the interval log with zero matches. Include scan counts, paired-record classifications and timestamps without device addresses, identifiers or raw advertisements.
- Prefer readable F90F on the expected startup service when duplicate characteristics exist. With Diagnostics enabled, record service, callback, GATT status, duration and the two power bytes. Zero remains unknown.
- Keep the existing connection and release sequence. No new permissions or power commands.

## 0.41.6 · Mac and Android prerelease

- Remove the Mac 4 MB request option and use the same camera-limited original downloads on both platforms.
- Android automatic setup can wake a bonded X-E5 with Connect While Power Off enabled. Follow the same device through reconnection and let the camera manage standby after disconnect.
- Android shows Bluetooth strength and session origin, hides Camera stats and Backup & Restore in the gallery, and offers the 60-second standby interval test.
- Android diagnostics are opt-in. Enable them before connecting for detailed logs, transfer monitoring and a passive standby check.
- Add observed X-E5 performance to the README. Android wake and standby behavior still need physical camera testing.

## 0.41.5 · Mac prerelease

- Add **Settings → Diagnostics**, off by default. Enable it before reproducing a problem to see detailed logs.
- Skip transfer monitoring, the final Bluetooth power read and background standby verification when diagnostics are off. Keep live signal meters, progress, error messages and wake detection.
- Keep the 60-second Bluetooth interval test and its copyable log available independently on the start page.

## 0.41.4 · Mac prerelease

- Keep Camera stats and Backup & Restore on the start page and hide them while browsing photos.
- Show how the X-E5 session started and display Bluetooth signal strength alongside Wi-Fi.
- Recognize likely remote wake after a direct attempt and reconnection to the same camera. Distinguish inferred and explicit wakes in diagnostics.
- Listen for repeated standby broadcasts for up to 20 seconds after release. Record timing, service type, manufacturer record size and signal strength.
- Add an optional 60-second standby interval test for the paired X-E5.

## 0.41.3 · Mac prerelease

- Leave power management to the X-E5. Listen for its standby signal in the background after releasing Bluetooth.
- Show “Waking your X-E5…” until the paired camera reconnects for the gallery. Recognize that handoff even after a Bluetooth encryption timeout.
- Record the Bluetooth error domain, wake and standby timings, and why an observation ended without a result.

## 0.41.2 · Mac prerelease

- Read the X-E5 power state when camera Wi-Fi becomes ready and again at disconnect, even if the initial reading was unknown. A late or ambiguous reply cannot authorize shutdown.
- Listen for the same camera’s standby signal after gallery disconnect, including sessions where Frameport sent no power command.
- Shorten the README and move setup and troubleshooting details to the [guide](GUIDE.md).

## 0.41.1 · Mac prerelease

- Keep the remembered X-E5 identity across direct connection failure and fallback scanning. Check the camera's remote power state after registration and again on disconnect.
- After a standby request, listen briefly for a matching startup signal without reconnecting. Report the result separately from the write acknowledgment.

## 0.41 · Mac prerelease

- Automatic Connect recognizes Fujifilm startup advertisements from a remembered X-E5 and follows the Bluetooth reconnect into the gallery.
- On disconnect, request standby only for a confirmed wake session with a fresh remote OFF switch reading. Keep wake diagnostics available after disconnect.
- Enable CONNECT WHILE POWER OFF on the X-E5 and connect once with the switch on before testing. Hardware validation pending.

## 0.40.2 · Android

- Keep the page behind Settings and other dialogs stationary during swipes. Closing the dialog restores normal scrolling.

## 0.40.1 · Mac and Android

- Settings shows the current thumbnail cache size and updates after clearing.
- Read Fujifilm orientation tags from gallery metadata and refresh affected previews cached by 0.40. Keep imported files unchanged.

## 0.40 · Mac and Android

- Preload next-page thumbnails during idle time and keep up to 128 MiB of verified previews between sessions. Clear the preview cache in Settings.
- Jump by shooting date while retaining selections. Apply available EXIF orientation to previews, including JPEG thumbnails supplied for RAF files.
- Rename Select page to Select all while retaining current-page behavior. Keep numeric Wi-Fi status codes in diagnostics.
- Android now labels its existing exclusive Wi-Fi option Prioritize transfer speed. Existing connection preferences are preserved.

## 0.39.11 · Mac and Android (prerelease)

- Wait until the X-E5 reports Wi-Fi ready before checking for its network. Remove the background scan during hotspot startup.
- Keep the secured network cache check and direct all fresh scans to the camera’s network name.
- Mac keeps automatic retry for transient join failures and diagnostic history across attempts. Bluetooth retry timing is unchanged.
- Android shows the live X-E5 Wi-Fi signal in the gallery using the network selected for the camera. No new permissions.
- Android keeps connection diagnostics across join retries and logs Bluetooth, Wi-Fi, gallery and first thumbnail timings. The saved-network and concurrent connection flows are unchanged.

## 0.39.10 · Mac Wi-Fi recovery and live signal (prerelease)

- Retry the first Bluetooth hotspot request after eight seconds if Wi-Fi still reports off. Begin discovery when startup is reported or five seconds into a retry. A ready camera can join immediately.
- Check the scan cache, try a broadcast scan for visible networks, then fall back to a directed scan. Require the exact secured camera network before joining.
- Retry a transient join failure once after one second within the existing 65-second setup window. Keep previous attempts, scan methods, timings and errors in diagnostics through manual retries.
- Show live Wi-Fi bars and dBm below the gallery status when available. Hover for channel and noise details. Sample the Mac interface every two seconds without scanning or sending camera commands.
- Android stays on 0.39.

## 0.39.9 · Mac Wi-Fi startup timing (prerelease)

- Remove the saved-network command when joining the X-E5. Disconnect can still restore the previous Wi-Fi network.
- Start discovery on the first status check at least eight seconds after the launch request. If the X-E5 reports ready sooner, join right away.
- Allow 16 seconds before retrying the first automatic Bluetooth launch while Wi-Fi remains off. Record elapsed time since the first and most recent requests.
- Use secure cached results and targeted scans. Allow extra checks after rapid scan misses while the camera begins broadcasting.
- Add signal strength, channel, band, primary frequency, width and noise to diagnostics when available. Android stays on 0.39.

## 0.39.8 · Mac gallery connection and disconnect (prerelease)

- Open the gallery directly in playback mode. Remove camera battery monitoring, the remote-mode check, the gallery indicator and its setting. Mac Camera stats skips the optional Bluetooth charge read.
- Subscribe to all supported gallery notifications before requesting camera Wi-Fi. Keep automatic retries if the X-E5 still reports Wi-Fi off.
- Start a targeted network lookup during hotspot startup when authorized. Wait for the X-E5 ready signal before joining and verify the secured network and local address before opening the gallery.
- Check for a delayed saved-network switch and newly visible secure matches before repeating the scan. Keep the standard scan and manual fallback.
- Expand Gallery diagnostics with Bluetooth timing, early discovery, saved connection checks and address verification. Android stays on 0.39.

## 0.39.7 · Mac Wi-Fi auto-join and battery controls (prerelease)

- Prepare CoreWLAN and check existing location authorization during Bluetooth setup. Wi-Fi discovery and joining wait for the X-E5 ready signal.
- Try a secure cached match, then a matching saved macOS profile when available. Fall back to the existing scan automatically. Verify the secured connection and local network address before opening the gallery.
- Wi-Fi diagnostics show the path, elapsed milestones, individual operation durations and total time. Gallery diagnostics retain connection and first-thumbnail timing.
- **Settings → Show camera battery** defaults to on. Frameport uses the confirmed battery sequence without the unsuccessful early read. Turning it off skips the check on the next gallery connection. Android remains on 0.39.

## 0.39.6 · Mac early battery read (prerelease)

- On a fresh X-E5 gallery connection using remote protocol version 3, check once for a battery event before confirming the remote version. A valid reading skips confirmation. If no reading is available, continue with the usual sequence.
- **Gallery diagnostics** shows the result of the early read, the battery check duration and the time from the gallery request to the first grid thumbnail. This comparison excludes the earlier Bluetooth pairing and Wi-Fi approval steps.
- The timing benefit depends on when the X-E5 sends its first battery event. Android remains on 0.39.

## 0.39.5 · Mac camera battery and connection timing (prerelease)

- Frameport checks the battery automatically on a fresh X-E5 gallery connection after RAW access is confirmed. Hover over the five-segment battery icon in the header to see the last reading time. Browsing can update it through existing camera status replies. Disconnecting clears the reading.
- Gallery startup continues if the camera is busy or sends no reading. If the battery exchange interrupts the session, Frameport tries once more without it. The experimental battery controls have been removed.
- Gallery diagnostics now include the elapsed time of the battery check and each request, gallery setup, and milestones from Bluetooth scan through the first grid thumbnail. Android remains on 0.39.

## 0.39.4 · Mac gallery battery investigation (prerelease)

- Separate battery events at Wi-Fi connection, gallery startup, browsing and idle time. The gallery shows the timestamp and source of a possible reading. The live-view test recognizes battery events even when the property list omits them.
- **Gallery diagnostics → Check battery** summarizes existing status replies locally. Removed the extra gallery property requests, including the one that timed out on the X-E5.
- **Battery tests → Check battery before opening the gallery** optionally negotiates remote mode once on the next fresh RAW-enabled connection. It requests no capture or stream. Reconnect normally if the X-E5 cannot switch back to playback.
- Gallery readings and the optional mode transition still need verification on the camera. Android stays on 0.39.

## 0.39.3 · Mac remote Wi-Fi startup (prerelease)

- The live-view battery test now makes up to four remote Wi-Fi requests when the X-E5 continues to report Wi-Fi off. It waits during startup and stops retrying when the network is ready.
- Check the camera’s Bluetooth error details when available. Retry a short busy response promptly and show guidance for reported conflicts.
- **Copy test log** now includes Bluetooth startup results, even if camera Wi-Fi never starts or the test is stopped. Android stays on 0.39.

## 0.39.2 · Mac live-view battery test (prerelease)

- From the connection screen, open **Live-view battery test** and choose **Run battery test**. Frameport uses a fresh X-E5 remote session, reads the property list before video startup and disconnects. **Copy test log** retains only the test results in memory.
- Gallery diagnostics also requests the same property list during a manual battery check. This lets us compare gallery and remote mode without changing modes during a gallery session.
- Interprets recognized live-view codes using XApp’s battery icons. Readings still need confirmation on hardware. Android stays on 0.39.

## 0.39.1 · Mac battery test (prerelease)

- Camera stats checks for standard Bluetooth battery readings and records battery fields from the X-E5 stats report.
- In Gallery diagnostics, choose **Check battery** to try four read-only Wi-Fi properties while the gallery is idle. **Copy battery log** includes the last Bluetooth snapshot from this app session and Wi-Fi responses. Values from unconfirmed properties stay in raw form.
- A camera timeout can end the gallery session. Copy the log before reconnecting. Android stays on 0.39.

## 0.39 · Mac and Android

- **Stop now** is the only stop control for both single-photo and batch imports. It discards the unfinished download and skips the remaining queue. Completed photos stay saved. A photo already being written to its destination finishes saving.
- Remove XApp diagnostics, including the text log and PCAP readers. Frameport’s own diagnostics remain available.

## 0.38 · Android

- Check for a camera network that connected during Bluetooth setup or stayed connected across an app restart. Reuse a recent Android network handle only after the gallery has identified an X-E5.
- Handle an already-saved profile separately. If Android does not switch, request the X-E5 directly with no other Wi-Fi active or open the Wi-Fi panel once for selection. The original concurrent connection method remains optional.
- Add a Wi-Fi settings shortcut and report Save results, route selection and fallback activity in Wi-Fi diagnostics. No new permissions.

## 0.37

- Android Save is now the default on Android 11 and later. **Use original automatic connection** in Settings restores the previous app-requested Wi-Fi method. Android 10 retains that method.
- Mac imports request up to 4 MB at a time by default. Turn off **Use 4 MB photo requests** in Settings to compare with the previous limit.
- Mac transfer logs identify the request mode and report approximately one-second throughput, file position and TCP recovery indicators, including during pauses.

## 0.36

- **Stop now** interrupts a single photo or batch on either platform. Frameport discards partial files, keeps completed photos and indicates when a reconnect is needed.
- Mac transfer logs include individual pauses, socket read timing, TCP and receive queue samples, and aggregate AWDL traffic where available.
- Android 11 and later offer **Use Android’s Save dialog** for Fast connect. This opt-in mode pre-fills the camera network, requests system approval and checks for a new local route with no other visible Wi-Fi connection. Android keeps saved networks and controls switching.

## 0.35

Fast connect now starts Bluetooth before opening Android Wi-Fi settings. The paired camera can finish preparing RAW transfer and starting its network while Settings is open. Frameport resumes joining on return. Automatic joins request low-latency Wi-Fi earlier and log the time the lock has been held.

Mac requests a larger receive buffer and more frequent TCP acknowledgments on the camera socket. Transfer diagnostics include additional TCP metrics where available. Performance depends on the device and wireless conditions.

## 0.34

Android keeps automatic setup and offers Fast connect when another Wi-Fi connection is active. The optional Prefer fast connect setting opens Wi-Fi settings before pairing in that case. Imports request low-latency Wi-Fi and report other active Wi-Fi connections and frequencies when available.

Both apps now allow 30 seconds of inactivity per photo read. Transfers that keep making progress can take longer than 30 seconds per request.

## 0.33

Add a live download average and a copyable transfer log to both apps. Compare camera response times, gaps during data delivery, retries, Wi-Fi conditions, verification and saving. Camera commands and transfer sizes are unchanged.

## 0.32

Android joins macOS in this repository. Both apps use the same X-E5 gallery, import, backup and stats protocols. Android adds touch range selection, system folder selection and backup import and export. Both light and dark appearances now use a charcoal palette.

## 0.31

Camera stats now retries a declined request once on the recovery connection. When the initial power status is unknown, Frameport enables the remaining Bluetooth notifications and checks the status again before requesting the report. The normal connection path and transfer block size are unchanged.

## 0.30

Camera stats and automatic photo setup can connect directly to the last successful X-E5 and fall back to scanning. Both start with fewer Bluetooth subscriptions and can restore the full setup on retry. Connection diagnostics include timing without the saved identifier. The report transfer still uses 120-byte blocks.

## 0.29

Retry an unavailable stats request once over the existing Bluetooth connection before reconnecting to the same X-E5. Show verified shutter counts while optional device details load. Diagnostics separate camera discovery, connection and each stats request.

## 0.28

When the X-E5 reports that camera stats are unavailable, wait briefly for a ready indication and then reconnect once to the same camera if necessary. Keep both attempts together in diagnostics. Backup, restore and in-progress file transfers are never retried by this change.

## 0.27

Expand Camera stats with button and dial usage, battery wear, sensor maintenance, temperature warnings, camera settings and optional lens firmware. Add a private view of the entire camera report, including fields specific to the installed firmware. Keep serial numbers and error logs out of copied diagnostics.

## 0.26

Remove Lens history and the save-folder scan. Camera stats still shows the mounted lens, attachment count and other readings supplied by the X-E5 over Bluetooth.

## 0.25

Add Camera stats for X-E5 Bluetooth counters and the mounted lens. Scan the save folder on request to count X-E5 RAF and JPEG files by lens. Support Shift-click ranges across gallery pages, skip videos and keep earlier individual selections. Show “X-E5 · Gallery connected” in the header and keep the launch code in diagnostics.

## 0.24

Verify the X-E5’s compressed settings against the expanded byte count reported by the camera. Keep the original compressed bytes for restore. Recheck unverified 0.23 backups locally when the library opens and before restore, leaving the files unchanged. Report compressed and expanded sizes in Transfer diagnostics.

## 0.23

Handle case and padding variations in the X-E5 backup filename and a file size that includes a separate two-byte checksum. Preserve checksum-valid transfers with unresolved file details as unverified local copies. Block their use for restore and stop if a safety backup is unverified. Show block totals, checksum status, file header details and local verification in Transfer diagnostics.

## 0.22

Register the X-E5's general Bluetooth notifications and read available camera status before requesting a settings backup. If the readiness notification is missing after ten seconds, check the Bluetooth link and read the backup state once when supported. Never repeat a restore write. Include connection stages and notification status in Transfer diagnostics.

## 0.21

Keep **Backup & Restore** visible during setup, gallery browsing and imports. Browse saved backups or show them in Finder without interrupting a photo session. Camera settings transfers still require a separate Bluetooth connection.

## 0.20

Add Bluetooth backup and restore for X-E5 settings. Save named backups on the Mac, verify each transfer and automatically back up current settings before asking for restore confirmation. Check firmware compatibility and keep settings transfers separate from photo imports. Tested with simulated camera responses.

## 0.19

Remember the main window’s size and position between launches using macOS window autosave. Center the window on first launch or if the saved screen is unavailable.

## 0.18

Retry X-E5 Wi-Fi activation three times before falling back to manual controls.

## 0.17

Estimate batch and photo time remaining and simplify connection settings.

## 0.16

Allow switching in both directions between automatic and manual setup.

## 0.15

Automate Bluetooth setup and gallery opening and restore the previous network.

## 0.14

Join the camera network automatically with a manual fallback.

## 0.13

Add import progress, light and dark appearance and advanced IP settings.

## 0.12

Reuse cached previews on page changes and keep idle gallery sessions alive.

## 0.11

Request RAW transfers over Bluetooth and validate RAF originals.

## 0.10

Add XApp text log diagnostics and refine gallery startup.

## 0.9

Compare camera requests with local XApp captures and read original file properties.

## 0.8

Handle delayed object metadata and busy camera responses.

## 0.7

Revise X-E5 playback initialization and photo list polling.

## 0.6

Record request timing and investigate empty gallery indexes and filters.

## 0.5

Load gallery items progressively and display camera diagnostics.

## 0.4

Continue gallery setup when the camera has no current preview.

## 0.3

Track camera Wi-Fi startup and expose the network handoff.

## 0.2

Confirm the camera identity and handle Bluetooth pairing retries.

## 0.1

Introduce wireless X-E5 pairing, Wi-Fi browsing and photo import with a folder chooser.

