package main

import (
	"fmt"
	"strings"
	"sync"
	"unsafe"
)

// CoreBluetooth objects and wake state stay on the main queue. The HTTP
// and quit workers wait off the main queue for the final read/write.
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
func startWakeScan(m ID) {
	wake.checking = true
	wakeNote("Checking startup advertisements before direct connection")
	report("Looking for your X-E5…")
	msg(m, "scanForPeripheralsWithServices:options:", ID(0), ID(0))
	schedule("wakeCheck", 2)
}
func wakeCommand(self ID, action string) bool {
	if action == fmt.Sprintf("wakeListen:%d", wait.serial) && step == "standbyDelay" {
		step = "verifyStandby"
		schedule("wakeVerify", 10)
		manager = msg(msg(cls("CBCentralManager"), "alloc"), "initWithDelegate:queue:", self, ID(0))
		return true
	}
	if action == fmt.Sprintf("wakeVerify:%d", wait.serial) && step == "verifyStandby" {
		wakeNote("Standby unconfirmed · no matching startup advertisement in 10 s")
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
		wakeNote("End session · direct attempted %t · startup requested %t · reconnected %t · initial remote OFF %t · link lost %t · identity verified %t", wake.direct, wake.requested, wake.resumed, wake.confirmed, wake.lost, identified)
		if !powerReadable() {
			finishWake("No shutdown · disconnected, unidentified or F90F unavailable")
		} else if wake.pending {
			step = "wakeDrain"
			wakeNote("Disconnect · waiting for earlier F90F reply before fresh read")
			schedule("wakeEnd", 4)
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
		if nativeSettings != nil || manager == 0 || msg(manager, "state") != 5 {
			return true
		}
		if wake.ignored {
			setupBLE.directID = ""
			schedule("timeout", 35)
			phase = "Waiting for a matching X-E5"
			wakeNote("Unmatched startup signal · continuing normal discovery")
			return true
		}
		msg(manager, "stopScan")
		wakeNote("No matching startup signal yet · trying normal remembered connection")
		if !tryDirect(manager) {
			setupBLE.directID = ""
			msg(manager, "scanForPeripheralsWithServices:options:", ID(0), ID(0))
		}
	}
	if action == fmt.Sprintf("wakeEnd:%d", wait.serial) && endingWake {
		finishWake("Timeout · " + step + " · no retry")
	}
	if action == fmt.Sprintf("wakeInitial:%d", wait.serial) && step == "wakeInitial" {
		wakeNote("Initial switch read timed out · automatic shutdown disabled")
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
	schedule("wakeEnd", 4)
	msg(device, "readValueForCharacteristic:", found[powerKey])
}
func canRequestOff() bool {
	return device != 0 && manager != 0 && link == "Bluetooth connected" && msg(manager, "state") == 5 && msg(device, "state") == 2 && wake.canEnd(peripheralID(device), identified)
}
func finishWake(reason string) {
	wakeNote("%s · releasing Bluetooth", reason)
	target := wake.observedID
	check := wake.watchAfterRelease(quitting.Load())
	resetRadio()
	if check {
		wake.target = target
		step = "standbyDelay"
		wakeNote("Listening for standby for up to 10 s after release · no reconnection")
		schedule("wakeListen", 1)
	}
	endingWake = false
	wakeDone <- struct{}{}
}

// No connects or writes during this scan. A new session cancels it via
// resetRadio, invalidating both its manager and its timer tokens.
func observeStandby(p, adv ID) {
	if peripheralID(p) != wake.target {
		return
	}
	service := startupUUID(adv)
	if service == "" {
		wakeNote("Same peripheral seen without startup service · still checking")
		return
	}
	d := wakeData(msg(adv, "objectForKey:", str("kCBAdvDataManufacturerData")))
	ok, why := startupMatch(service, d, wake.target, peripheralID(p))
	if !ok {
		wakeNote("Post-disconnect startup %.4s · %s", service, why)
		return
	}
	wakeNote("Standby observed · matched startup %.4s · physical switch OFF", service)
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
		if !setupBLE.quickPhoto {
			return false
		}
		id := peripheralID(p)
		if (wake.checking || wake.requested) && id != wake.target {
			if wake.requested && xe5Name(text(msg(p, "name"))) {
				wakeNote("Ignoring X-E5 · peripheral changed after startup")
			}
			return true
		}
		if wake.requested && id == wake.target {
			wakeNote("Paired camera rediscovered · normal advertisement")
			return false
		}
		return false
	}
	if wake.requested {
		wakeNote("Startup advertisement still present · waiting for normal services")
		return true
	}
	if !setupBLE.quickPhoto {
		return true
	}
	d := wakeData(msg(adv, "objectForKey:", str("kCBAdvDataManufacturerData")))
	ok, reason := startupMatch(service, d, wake.target, peripheralID(p))
	wakeNote("Startup %.4s · %d B · RSSI %d dBm · %s", service, len(d), int(msg(rssi, "integerValue")), reason)
	if !ok {
		wake.ignored = true
		report("Startup signal seen. Check the power switch or connect once with the X-E5 switched on to confirm its identity.")
		return true
	}
	wake.checking = false
	wake.requested = true
	msg(m, "stopScan")
	device = msg(p, "retain")
	step = "wakeLink"
	phase = "Waking the X-E5"
	report("Waking your X-E5…")
	wakeNote("Connecting to paired startup service · waiting up to 60 s for handoff")
	schedule("timeout", 60)
	msg(m, "connectPeripheral:options:", p, ID(0))
	return true
}
func wakeReconnect(self ID, e ID) {
	wakeNote("Startup link ended · code %d · scanning for same camera", msg(e, "code"))
	s := wake
	s.resumed = step == "wakeHandoff"
	if !s.resumed {
		wakeNote("Startup connection not confirmed · shutdown disabled")
	}
	fallbackScan(self, "Waiting for gallery Bluetooth")
	wake = s
	phase = "Waiting for the awakened X-E5"
	report("Waiting for your X-E5 to reconnect…")
	schedule("timeout", 35)
}
func wakeRead(c, e ID) {
	if c != found[powerKey] {
		return
	}
	if wake.pending {
		wake.pending = false
		if step != "wakeInitial" {
			off := false
			label := fmt.Sprintf("unverified · error %d", msg(e, "code"))
			if e == 0 && msg(c, "isNotifying") == 0 {
				off, label = remoteSwitch(wakeData(msg(c, "value")))
			}
			wake.observePower(off)
			wakeNote("Background power reading · %s · phase %s · remote OFF still confirmed %t", label, step, wake.confirmed)
			if endingWake && step == "wakeDrain" {
				if powerReadable() {
					readAtDisconnect()
				} else {
					finishWake("No shutdown · link unavailable")
				}
			}
			return
		}
	}
	initial := step == "wakeInitial"
	if msg(c, "isNotifying") != 0 || e != 0 {
		wakeNote("Switch read unverified · error %d", msg(e, "code"))
		if initial {
			read(ssid)
		} else {
			finishWake("No shutdown · switch unreadable")
		}
		return
	}
	off, label := remoteSwitch(wakeData(msg(c, "value")))
	wakeNote("%s · %s", step, label)
	if initial {
		wake.confirmed = off
		wakeNote("Automatic standby eligible %t · same peripheral %t · direct attempted %t", canRequestOff(), peripheralID(device) == wake.target, wake.direct)
		read(ssid)
		return
	}
	if !off || !canRequestOff() || !endingWake || found[powerControl] == 0 || msg(found[powerControl], "properties")&8 == 0 {
		finishWake("No shutdown · remote OFF not confirmed twice, session changed or control unavailable")
		return
	}
	step = "wakeEndWrite"
	wakeNote("Remote session still OFF · sending PowerOff 01 00 with response")
	b := [2]byte{1, 0}
	data := msg(cls("NSData"), "dataWithBytes:length:", unsafe.Pointer(&b[0]), 2)
	schedule("wakeEnd", 4)
	msg(device, "writeValue:forCharacteristic:type:", data, found[powerControl], 0)
}
