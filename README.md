# Frameport 0.5 • Fujifilm X-E5

Experimental Apple silicon Mac app for wireless photo import. Built for macOS 14 or later, including M5 Macs. This is an independent project. The 0.5 gallery changes have been tested with simulations only. Start with a backed-up card and one JPEG.

## First launch

1. Unzip the Mac download. Move Frameport.app into Applications and open it. This is a local ad hoc build without Apple Developer ID or notarization. macOS may block it. If you trust this build, use the app-specific Open Anyway option in System Settings → Privacy & Security after trying to launch it. You can also review the source and build locally.
2. Click **Choose folder…** at the bottom of the window. Choose a folder or create one, including on an external drive. The default is ~/Pictures/Frameport. Frameport remembers the path in ~/Library/Application Support/Frameport/destination. Cancel keeps the previous choice. If a drive is missing, reconnect it or choose another folder.
3. Charge the X-E5, keep it awake, and disconnect the phone app. In shooting mode, hold the Bluetooth button, select PAIRING and press MENU/OK. On the Mac, pick **Find X-E5**, allow Bluetooth, check the camera name and click **Pair**. Approve matching codes on both devices. Stop and rescan if the camera times out. Pairing may add a device to the camera’s pairing list.
4. Wait for the X-E5 to finish pairing. If the two displayed codes differ, cancel on both devices. If the camera still says to confirm on your smartphone, leave Wi-Fi alone and record the status and subscription count in Frameport. Once the pairing screen clears, click **Start camera Wi-Fi** if shown. When the camera reports that Wi-Fi is ready and the network details appear, join that network via the Mac Wi-Fi menu. Use Show password if needed. For a hidden network use Other Networks → Other and enter the supplied SSID and WPA2 password. The camera network may temporarily interrupt internet access. Allow local network access for Frameport.
5. Click **Open gallery**. The default camera address is 192.168.0.1. If different, enter the camera's private IPv4 address from Network/USB Setting → INFORMATION. Approve access on the camera. This step can also be used directly if the camera's gallery network is already active.
6. Leave the gallery open while the card is scanned. Thumbnails appear as handles become available, up to 24 per page. Select thumbnails across pages, or use Select page once thumbnails have loaded. Check the destination at the bottom. Click **Import** and wait for the saved count. Stop after photo finishes the current file. Show in Finder opens your chosen folder. Disconnect and rejoin your usual Wi-Fi when done.

Frameport requests full-size files as exposed by the camera. For best results disable RESIZE IMAGE FOR SMARTPHONE and check SELECT FILE TYPE in the camera settings. JPEG is the tested format. RAF and HEIF availability depends on the camera. The app does not convert images. It does not request deletion, formatting or firmware changes. Duplicate names get numbered suffixes. Transfers are staged in a hidden file in the destination, size checked, then saved without replacing an existing file. A forced quit or drive removal can leave a partial file.

## When the gallery starts empty

Frameport checks the camera for newly available photos up to 48 times. If the camera is still indexing after the scan, click **Refresh**. Existing selections stay in place. If there are still no items, **Clear gallery filters** asks the camera to remove search criteria for browsing. This is optional and does not delete photos. On a camera that does not support the command, use Refresh instead.

Open **Gallery diagnostics** for numeric response codes, counts and payload sizes. These details contain no Wi-Fi password or photo contents. If the camera is busy, keep it powered on and leave the card in place.

## If wireless import fails
 
Quit previous builds before launching 0.5. Cancel the pending attempt on the X-E5 and start a new pairing session. If it stalls, record the exact status under Pair over Bluetooth before pressing Stop. Do not share the confirmation code or network password.

- Check Privacy & Security → Bluetooth and Local Network. Keep the camera nearby and close XApp on the phone. Restart pairing if necessary. The Bluetooth implementation targets the standard X-E5 advertised name and secure pairing service. Custom names, other pairing variants or changes in firmware can prevent discovery or connection.
- If a photo fails, check free space and folder permissions. Try one JPEG after reconnecting. Keep the camera's originals until you've inspected the files. For troubleshooting, record the displayed step, error and firmware number. Keep the Wi-Fi key private.
- For a wired alternative, choose Network/USB Setting → CONNECTION MODE → USB CARD READER on the X-E5. Connect a USB data cable, turn the camera on and use **Open Image Capture**. Select the camera in Apple's app and set its own Import To destination. This is a separate app. Frameport's folder setting applies only to Frameport imports.

## Source build

On an Apple silicon Mac with Go 1.24.4 or compatible and Apple's command line tools installed, open Terminal in the extracted source folder and run:

    go test -buildvcs=false ./...
    bash build.sh
    open build/Frameport.app

The dependency is vendored. No Fujifilm SDK, Android runtime or account is needed. The Linux cross-build uses rcodesign 0.29.0 and Python 3 for digest checks. The macOS build uses Apple's codesign. See Investigation.md for scope and test details.
