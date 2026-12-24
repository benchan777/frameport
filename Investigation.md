# How XApp retrieves photos • Frameport 0.5

## Evidence from the supplied package

The seven parts aa through ag were concatenated in order. ZIP CRC checks passed for the outer archive, its XAPK and all five APKs. The manifest identifies com.fujifilm.xapp 2.7.6(1), version code 65. XAPK SHA-256 is 02e6db78bb2aa4f54cfb63034a47ccb4b4f789981b042d0e4e1aa59013aa376e. CRC checks do not establish publisher authenticity.

I examined the Android code statically using JADX 1.5.1 and inspected ARM64 native library symbol names. JADX reported 44 errors across the package. Some Kotlin coroutine methods reconstructed incompletely. I did not execute the Android app, capture a camera session or establish all firmware-specific branches. The following names refer to the supplied build under com.fujifilm.xapp.

1. **Pairing.** common/BTConstansKt defines characteristics for device identification, connected device name, camera SSID, Wi-Fi passphrase, function launch and access point state. model/bleconnect/BTCamera.readCompleteBondingResultSetting combines the camera's four-byte value with 0x20000000 when creating an identifier. The pairing flow writes an identification number and client name. The Mac experimental path asks CoreBluetooth to access the protected characteristic so the OS can handle pairing. Confirm matching codes. A previously saved Android pairing is not imported.
2. **Requesting the gallery.** common/FunctionLaunchRequestType defines separate ImportImage (1), InCameraViewIng (3) and RemoteShooting (4) requests. In ui/camera_connect/CameraConnectActivity, the short-busy retry for WlanConnectImageImport explicitly selects InCameraViewIng. BTCamera.writeFunctionLaunchRequest writes an unsigned short to 600655E6-3637-42F1-8FB2-44EFC5C63B13 and refers to the AP state characteristic. Frameport uses 3 for an interactive gallery. This is an inference from that retry branch. The first-launch path on a real X-E5 remains unverified.
3. **Wi-Fi handoff.** model/camera_connect/WiFiHandOverService builds an Android WifiNetworkSpecifier with the SSID and optional BSSID and WPA2 passphrase. It requests Wi-Fi without an internet requirement. Frameport uses an explicit Mac Wi-Fi menu step instead. It displays connection details from the camera after the camera reports Wi-Fi ready. The network may take a few seconds to appear. Frameport keeps the Wi-Fi key in memory during the session. macOS may remember networks you join.
4. **Image retrieval.** common/CameraConnectWrapper branches by transport. For KWlan, it invokes common/ffir/ControlFFIR for function mode, filtered handles and image reads. ControlFFIR declares SDK_MODE_IMAGE_VIEW_V2 = 20 and base socket port 55740. The Android arm64 split contains libFFIR.so, libFTLPTPIP.so, FTLPTP.so and libXAPI.so. libFTLPTPIP exports FTL_PTP_GetObjectInfo, FTL_PTP_GetThumb and FTL_PTP_GetPartialObject. XSDK also exposes separate specified-object methods. The wrapper explicitly marks getSpecifiedPartialObject unsupported for KWlan and uses ReadImage there. Frameport implements the wire protocol independently and ships no vendor binaries.

## Mac implementation and limits

The public [libfuji implementation](https://github.com/petabyt/libfuji/blob/master/lib/fuji.c) and [libpict packet routines](https://github.com/petabyt/libpict/blob/master/src/packet.c) informed the wire-level details. Frameport opens a camera TCP session, sends a Fujifilm initialization packet, polls D212 for camera approval, selects DF01 mode 20, negotiates DF28 and queries filtered handles through D621. It requests metadata before thumbnails. For imports it requests uncompressed transfer mode D226 value 2, reads the camera's reported size and streams GetPartialObject in chunks up to 1 MiB. The selected camera format and settings can affect the actual bytes provided. Only still-image extensions up to 1 GiB per photo are accepted.

The program uses a Cocoa window with an embedded WebKit view and an in-process loopback HTTP service on a random port with a per-launch random path. The interface has no cloud service or external assets. The app contacts the chosen private camera address only when opening the gallery. Apple Image Capture handles the optional USB route. No background sync, remote shooting or firmware management is included.

## Checks performed

- Cross-built a 64-bit arm64 Mach-O executable with Go 1.24.4 and purego 0.9.1. Checked Go code for the Darwin arm64 target and validated ad hoc signature page hashes, Info.plist, requirements and resources. rcodesign's CMS verifier reports an empty signature because there is no certificate-backed signature. Apple Gatekeeper acceptance and the native window have not been tested.
- Used [vcam](https://github.com/petabyt/vcam) with its X-T5 and GFX100 II profiles and simulated Bluetooth handover. Both returned a gallery, an 8,944-byte preview and an exact 3,902,424-byte JPEG in four reads. This tests TCP after handover. Neither profile emulates an X-E5's radio.
- Ran the embedded UI in headless Chromium against the simulator using a loopback-only test build and simulated folder selection. Selected and imported a JPEG into the chosen folder and compared its bytes. Unit tests cover malformed frames, interrupted and short writes, duplicate names, unsafe paths, preference persistence, a missing drive and exclusive file creation.
- To repeat the protocol test, serve a DCIM tree containing DSCF0001.JPG from vcam on loopback with the X-T5 or GFX100 II profile and --ble-handover. Run TEST_CAMERA=127.0.0.1:55740 TEST_PHOTO=/path/to/DSCF0001.JPG go test -buildvcs=false -run TestGallery -count=1 -v. The simulator and test photo are not bundled.

## X-E5 references

- [Pairing and file type settings](https://fujifilm-dsc.com/en/manual/x-e5/connections/usage_smartphone_app/)
- [USB Card Reader and network information](https://fujifilm-dsc.com/en/manual/x-e5/connections/network_usb_menu/)
- [Public Bluetooth interoperability reference](https://github.com/petabyt/libfuji/blob/master/lib/bluetooth.c)

## Pairing update in 0.2

Further inspection of BTCamera using JADX fallback output showed that requestDeviceNameStringSync can write the terminal name before requestPairingDeviceIdentificationNumberSync. The string serializer appends a zero byte. The identifier loop allows twenty reads with one-second waits when the identifier is unavailable. Frameport now sends the terminated name first, handles a missing identifier with bounded retries, acknowledges it, confirms the name, and sends the connection information when supported. The exact sequence for this firmware still needs a hardware test. The pairing status shows the current operation and reports a timeout instead of waiting indefinitely.

A mock CoreBluetooth callback test exercised an empty first read, a successful retry, the acknowledgement and Wi-Fi handoff. A mock cannot exercise radio encryption, the system confirmation dialog, or camera firmware. Both TCP simulator profiles passed again.


## Wi-Fi handoff update in 0.3

The X-E5 screenshots show Bluetooth connectivity and Wi-Fi credentials while the camera continues to ask for smartphone confirmation. Those credentials alone did not demonstrate that the camera had opened its gallery network. Earlier versions prematurely displayed the join instructions on completion of the request write.

BTCameraService and BTRequester list two groups of notification subscriptions. Frameport now requests the supported characteristics in that order, including access point and transfer status. It only subscribes to time and location requests and does not send the Mac's clock or location. The app checks transfer and access point state, then lets the user request Wi-Fi separately. BTCameraModel, APStateVal and CameraConnectActivity distinguish off (8000), starting (8002), reserved transfer (8003) and launched (8001). Only the last state reveals the network details. The header reports Bluetooth separately from the gallery. After a launch request, Frameport waits for notifications and checks readable status for up to 25 seconds.

Mock tests covered subscription order, timeout, retry, and withholding network details until a launched notification. X-T5 and GFX100 II gallery simulations and the browser interface copy test passed again. No physical X-E5 was available to confirm whether the additional subscriptions clear the pending confirmation screen.

## Gallery update in 0.4

On the reported X-E5, Frameport 0.3 reached gallery initialization and converted the 0x2009 response to operation 0x9054 into the message “no preview object”. That response identifies an invalid object handle. It does not establish the number of photos on the card. In the uploaded Android package, ImportImageConstantsKt.CurrentImageHandle is 0x10000001. ImportImageModel.startInitialize uses a separate initial current-image step before general initialization.

Frameport 0.4 can proceed past a missing current-image reference or thumbnail and request the actual gallery index. It retries busy metadata operations, skips unsupported optional filter data, and can request the standard PTP object list if the Fujifilm index is rejected or reports zero entries despite a positive count. This alternate path is an interoperability choice. It has not been verified on the physical X-E5. No handles are inferred from the count. The radio code is unchanged from 0.3.

Tests used a simulated PTP stream returning 0x2009 for the current image and a valid independent file handle. The app retrieved the metadata and file contents. Other tests covered missing thumbnails, unsupported filters, busy responses, an empty gallery, alternate listing, malformed data, disconnection and permission denial. Both existing vcam gallery profiles passed the JPEG comparison again.

## Progressive gallery in 0.5

The reported X-E5 session reached the gallery, but Frameport 0.4 stopped reading the index after a single empty result. In the Android package, ImportImageModel.getImageHandlesByDate separates grouped counts, the filtered count and the object handle list. Its request code uses CommRetry. Inspection of libFFIR and libFTLPTPIP confirms the D621 handle request and search criteria operations. The reason the physical camera returned zero items remains undetermined.

Version 0.5 polls events and gallery data, including D620 and D621. It retries date and filter metadata and tries read-only standard listing if the index remains empty. Automatic checks stop after 48 rounds or five unchanged nonempty checks with no higher expected count. Refresh starts another scan. Newly observed handles append to the session, so reordering does not change the meaning of a selection. Reconnect after changing card contents. The optional Clear gallery filters control sends an empty criteria list through 9051. It never runs automatically.

Diagnostics show DF00 camera state, D222 event count if present, 9054/9055 current preview, 9050 filter metadata, D22B current handle, 9053 date groups, D620 filtered count, D621 handle count, 9052 search criteria count, 9051 search reset if performed and 1007 alternate listing if attempted. Values labeled reply are PTP response codes. A count and payload size do not identify individual files.

A headless UI test against a simulated TCP responder returned four empty handle lists, then one, two and three images in a changing order. The first selection remained stable. The selected JPEG was copied and checked byte for byte. Testing on the physical X-E5 remains necessary. The silver X-E5 photo comes from Fujifilm's camera catalog and is bundled for offline use.

## X-E5 Wi-Fi gallery deletion findings

Frameport treats standard PTP photo deletion as unsupported in the X-E5 Wi-Fi gallery session tested on firmware 1.12. Mac 0.53.12 received **Operation Not Supported** (`0x2005`) for the single `DeleteObject` (`0x100B`) request. The target was a handle for a photo the tester had already removed on the camera. Frameport never targeted a known existing photo for deletion.

### Evidence from Mac 0.53.7–0.53.12

- `GetDeviceInfo` (`0x1001`) returned zero bytes, so there was no usable operations list. `GetStorageIDs` (`0x1004`) and `GetStorageInfo` (`0x1005`) both returned `0x2005`.
- `GetObjectInfo` (`0x1008`) returned valid metadata for existing photos, including protection status. An unprotected file does not establish remote deletion permission.
- An arbitrary unlisted handle, a gap in the gallery list, and a previously verified handle missing after manual deletion returned Device Busy (`0x2019`). The corresponding control reads succeeded. The highest-plus-one comparison was skipped. Device Busy alone does not establish that a handle is invalid.
- In the final test the refreshed inventory matched the expected 99 remaining handles in all three rounds. Each time the control photo (`0x0000002F`) was readable and the removed handle (`0x000000F4`) returned `0x2019`. The single deletion request returned `0x2005`. The same 99 handles appeared before and after the request.

These observations do not establish the firmware’s validation order or what would happen with a valid target, a different connection mode, a vendor-specific command or different firmware. Frameport 0.53.13 removed the temporary Mac diagnostics. Use the camera to delete photos.
