# Frameport

Browse your Fujifilm X-E5 wirelessly and import original photos, including RAF files, straight into a folder on your Mac or Android device. Frameport is an independent app. It uses Bluetooth for setup and camera Wi-Fi for photos.

[Download Frameport](https://github.com/benchan777/frameport/releases) · [Setup and troubleshooting](GUIDE.md) · [Release notes](CHANGELOG.md)

## Frameport or FUJIFILM XApp?

Frameport lets you jump to a shooting date, select a range of photos and track each download alongside the whole batch. Choose XApp for live view or firmware updates. On Android, turn on [Location sharing](GUIDE.md#location-sharing-on-android) from the home screen to geotag photos. Tap the sliders to change sharing preferences. Choose adaptive or fixed updates, even with the screen locked. Frameport reconnects when the camera turns on and keeps listening after you swipe the app away. Tap **Stop** in the notification to end it.

| X-E5 feature | Frameport for Mac | Frameport for Android | [FUJIFILM XApp](https://www.fujifilm-x.com/en-us/products/software/xapp/) |
| --- | --- | --- | --- |
| Platform | Apple silicon, macOS Tahoe 26+ | 64-bit Android 10+ | Android and iOS |
| Wireless photo and RAF import | Yes | Yes | Yes |
| Bluetooth wake with the switch off | Yes | Yes | Yes |
| Camera stats | Camera report | Camera report | Activity history |
| Settings backup and restore | Yes¹ | Yes¹ | Yes |
| Remote shooting and live view | No | No | Yes |
| Location sharing | No | Yes | Yes |
| Firmware updates | No | No | Yes |

¹ Frameport uses its own backup format. Restore on a physical X-E5 remains unverified. Keep an independent XApp backup and only restore trusted files with matching firmware. Backups are unencrypted.

In one X-E5 setup, Frameport connected over Bluetooth about **2–3× faster than XApp**. On a Pixel 11 Pro, Frameport transferred RAF files at **15–20 MB/s** with **Prioritize transfer speed** enabled. Keeping two Wi-Fi networks connected was much slower in those tests. Speeds vary by device and radio conditions.

## First import

1. **Mac** — Unzip the Mac download and move Frameport to Applications. The app is ad hoc signed and lacks Apple notarization. **Android** — Install the APK from Releases.
2. Close XApp, turn on the X-E5 and choose **Connect to X-E5**. Start pairing on the camera if prompted. Confirm matching codes, grant the requested permissions and stay on camera Wi-Fi even without internet.
3. Choose a folder, select photos and press **Import**. On Mac, Shift-click the last photo to select a range. On Android, tap to preview and long-press to select or deselect. To select a range, long-press both endpoints and choose **Select photos in between** above the thumbnails. **Select all** covers the current page.
4. Choose **Disconnect** when finished. You can clear local previews in Settings without deleting imports.

Use **Import new** to check all pages for photos this device has yet to import. History starts with 0.52.0. [Gallery filters, previews and date folders](GUIDE.md#gallery-tools)

After pairing, enable **Connect while power off** on the X-E5. On Mac or Android, choose **Connect to X-E5** to [wake the camera and browse photos with the switch off](GUIDE.md#remote-wake).
