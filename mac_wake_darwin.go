package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// CoreBluetooth objects and wake state stay on the main queue. The HTTP
// and quit workers wait off the main queue for the final diagnostic read only.
var wake wakeSession
var endWake sync.Mutex
var wakeDone = make(chan struct{}, 1)
var endingWake bool

func init() {
	stopGalleryRadio = func() {
		endWake.Lock()
		defer endWake.Unlock()
		bluetooth("endGallery")
		<-wakeDone
	}
}
func wakeStart() {
	beginWakeLog()
	wake = wakeSession{target: setupBLE.directID}
	wakeNote("Connect · remembered peripheral %t", wake.target != "")
}
func handoffNote(format string, args ...any) {
	if nativeSettings != nil {
		nativeSettings.log(fmt.Sprintf(format, args...))
		return
	}
	wakeNote(format, args...)
}
func handoffStatus(message string) {
	if nativeSettings != nil {
		nativeSettings.stage("Connecting", message)
		return
	}
	report(message)
}
func startWakeScan(m ID) {
	wake.checking = true
	handoffNote("Checking startup advertisements before direct connection")
	handoffStatus("Looking for your X-E5…")
	msg(m, "scanForPeripheralsWithServices:options:", ID(0), ID(0))
	schedule("wakeCheck", 2)
}
func wakeCommand(self ID, action string) bool {
	if action == "disableDiagnostics" {
		if step == "standbyDelay" || step == "verifyStandby" {
			step = ""
			resetRadio()
		}
		return true
	}
	if measurementCommand(self, action) {
		return true
	}
	if action == fmt.Sprintf("wakeListen:%d", wait.serial) && step == "standbyDelay" {
		step = "verifyStandby"
		schedule("wakeVerify", standbyWindow)
		manager = msg(msg(cls("CBCentralManager"), "alloc"), "initWithDelegate:queue:", self, ID(0))
		return true
	}
	if action == fmt.Sprintf("wakeVerify:%d", wait.serial) && step == "verifyStandby" {
		wakeNote("Sleep or standby unconfirmed · %s · %.3f s since release", wake.standbyResult(), time.Since(wake.releasedAt).Seconds())
		step = ""
		resetRadio()
		return true
	}
	if action == "endGallery" {
		if endingWake {
			return true
		}
		endingWake = true
		if nativeSettings != nil {
			endingWake = false
			wakeDone <- struct{}{}
			return true
		}
		rediscovery.report(time.Now(), "session ended")
		wakeNote("End session · direct attempted %t · startup requested %t · handoff confirmed %t · link lost %t · identity verified %t", wake.direct, wake.requested, wake.resumed, wake.lost, identified)
		if diagnosticsOff.Load() || quitting.Load() || wake.pending || !powerReadable() {
			finishWake("Skipping final power sample · quitting, prior read pending or link unavailable")
		} else {
			readAtDisconnect()
		}
		return true
	}
	if !strings.HasPrefix(action, "wake") {
		return false
	}
	if action == fmt.Sprintf("wakeCheck:%d", wait.serial) && step == "scan" && wake.checking {
		wake.checking = false
		if manager == 0 || msg(manager, "state") != 5 {
			return true
		}
		if wake.ignored {
			setupBLE.directID = ""
			schedule("timeout", 35)
			phase = "Waiting for a matching X-E5"
			handoffNote("Unmatched startup signal · continuing normal discovery")
			return true
		}
		msg(manager, "stopScan")
		handoffNote("No matching startup signal yet · trying normal remembered connection")
		if !tryDirect(manager) {
			if nativeSettings != nil {
				schedule("timeout", 35)
			}
			setupBLE.directID = ""
			msg(manager, "scanForPeripheralsWithServices:options:", ID(0), ID(0))
		}
	}
	if action == fmt.Sprintf("wakeEnd:%d", wait.serial) && endingWake {
		finishWake("Timeout · " + step + " · no retry")
	}
	if action == fmt.Sprintf("wakeInitial:%d", wait.serial) && step == "wakeInitial" {
		wakeNote("Initial switch read timed out")
		read(ssid)
	}
	return true
}
func powerReadable() bool {
	return identified && device != 0 && manager != 0 && link == "Bluetooth connected" && msg(manager, "state") == 5 && msg(device, "state") == 2 && readable(powerKey)
}
func readAtDisconnect() {
	step = "wakeEndRead"
	wakeNote("Disconnect · checking switch again before releasing BLE")
	schedule("wakeEnd", 1)
	msg(device, "readValueForCharacteristic:", found[powerKey])
}
func finishWake(reason string) {
	wakeNote("%s · releasing Bluetooth without a power command", reason)
	target := wake.observedID
	check := !diagnosticsOff.Load() && wake.watchAfterRelease(quitting.Load())
	resetRadio()
	if check {
		wake.target = target
		step = "standbyDelay"
		wake.releasedAt = time.Now()
		wakeNote("Listening for sleep or standby for up to %d s · no reconnection", standbyWindow)
		schedule("wakeListen", 1)
	}
	endingWake = false
	wakeDone <- struct{}{}
}

// No connects or writes during this scan. A new session cancels it via
// resetRadio, invalidating both its manager and its timer tokens.
func observeStandby(p, adv, rssi ID) {
	if peripheralID(p) != wake.target {
		return
	}
	wake.seen++
	service := startupUUID(adv)
	d := wakeData(msg(adv, "objectForKey:", str("kCBAdvDataManufacturerData")))
	now := time.Now()
	gap := "first"
	if !wake.lastAd.IsZero() {
		gap = fmt.Sprintf("%.1f ms", float64(now.Sub(wake.lastAd))/1e6)
	}
	wake.lastAd = now
	why, ok := afterRelease(service, d, wake.target, peripheralID(p))
	if service == "" {
		service = "none"
		why = "no startup service"
	}
	wakeNote("After release · %.4s · manufacturer %d B · %s · gap %s · %s · %.3f s since release", service, len(d), rssiText(int(msg(rssi, "integerValue"))), gap, why, now.Sub(wake.releasedAt).Seconds())
	if !ok {
		return
	}
	step = ""
	resetRadio()
}
func startupUUID(adv ID) string {
	a := msg(adv, "objectForKey:", str("kCBAdvDataServiceUUIDs"))
	for i := 0; i < int(msg(a, "count")); i++ {
		s := strings.ToUpper(text(msg(msg(a, "objectAtIndex:", i), "UUIDString")))
		if s == startupRED || s == startupService {
			return s
		}
	}
	return ""
}
func wakeData(d ID) []byte {
	n := int(msg(d, "length"))
	if n < 1 || n > 512 {
		return nil
	}
	b := make([]byte, n)
	msg(d, "getBytes:length:", unsafe.Pointer(&b[0]), n)
	return b
}
func handleWakeAd(m, p, adv, rssi ID) bool {
	service := startupUUID(adv)
	if service == "" {
		if !setupBLE.quickPhoto && (nativeSettings == nil || wake.target == "") {
			return false
		}
		id := peripheralID(p)
		if (wake.checking || wake.requested) && id != wake.target {
			if wake.requested && xe5Name(text(msg(p, "name"))) {
				handoffNote("Ignoring X-E5 · peripheral changed after startup")
			}
			return true
		}
		if wake.requested && id == wake.target {
			handoffNote("Paired camera rediscovered · normal advertisement · %s", rssiText(int(msg(rssi, "integerValue"))))
			return false
		}
		return false
	}
	if wake.requested {
		if peripheralID(p) == wake.target {
			handoffNote("Paired startup advertisement still present · waiting for normal services")
		}
		return true
	}
	if !setupBLE.quickPhoto && (nativeSettings == nil || wake.target == "") {
		return true
	}
	d := wakeData(msg(adv, "objectForKey:", str("kCBAdvDataManufacturerData")))
	ok, sleeping, reason := galleryStartup(service, d, wake.target, peripheralID(p))
	handoffNote("Startup %.4s · %d B · RSSI %d dBm · %s", service, len(d), int(msg(rssi, "integerValue")), reason)
	if !ok {
		wake.ignored = true
		handoffStatus("Startup signal seen. Check the power switch or connect once with the X-E5 switched on to confirm its identity.")
		return true
	}
	wake.checking = false
	wake.sleeping = sleeping
	handoffNote("%s", wake.wakingMessage())
	if nativeSettings != nil && !nativeSettings.matchCamera(wake.target) {
		return true
	}
	wake.requested = true
	wake.requestedAt = time.Now()
	setBLESignal(int(msg(rssi, "integerValue")))
	msg(m, "stopScan")
	device = msg(p, "retain")
	step = "wakeLink"
	phase = "Waking the X-E5"
	handoffStatus(wake.wakingMessage())
	handoffNote("Connecting to paired startup service · waiting up to 60 s for handoff")
	schedule("timeout", 60)
	msg(m, "connectPeripheral:options:", p, ID(0))
	return true
}
func bluetoothEndReason(e ID) string {
	if e == 0 {
		return "no error"
	}
	return wakeError(text(msg(e, "domain")), int(msg(e, "code")))
}
func wakeReconnect(self ID, e ID) {
	if nativeSettings != nil {
		handoffNote("Startup link ended · %s · waiting for the same X-E5", bluetoothEndReason(e))
		fallbackScan(self, "Waiting for camera Bluetooth")
		handoffStatus("Waiting for your X-E5 to finish waking…")
		return
	}
	handoffNote("Startup link ended · %s · awaiting same camera on gallery Bluetooth", bluetoothEndReason(e))
	fallbackScan(self, "Waiting for gallery Bluetooth")
	phase = "Waiting for the awakened X-E5"
	handoffStatus(wake.wakingMessage())
	schedule("timeout", 35)
}
func wakeRead(c, e ID) {
	if c != found[powerKey] {
		return
	}
	wake.pending = false
	label := "unverified · " + bluetoothEndReason(e)
	if e == 0 && msg(c, "isNotifying") == 0 {
		data := wakeData(msg(c, "value"))
		_, label = remoteSwitch(data)
		if len(data) == 2 && identified && step != "wakeEndRead" {
			before := wake.origin
			origin := wake.classify(step, u16(data))
			if origin != before {
				showOrigin(origin)
				wakeNote("Gallery startup · %s · same remembered camera %t · direct fallback %t", origin, wake.target == wake.observedID, wake.recovered)
			}
		}
	}
	wakeNote("%s · %s", step, label)
	switch step {
	case "wakeInitial":
		read(ssid)
	case "wakeEndRead":
		finishWake("Final power check complete")
	}
}
