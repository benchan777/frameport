package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unsafe"
)

// Only run on the CoreBluetooth main queue. One outstanding operation per
// peripheral. Neither the UI nor the transfer worker touches Objective-C IDs.
var nativeSettings *settingsJob
var fileOp fileEvent
var settingsLost bool

// Only accept the first 1143 value for this session's F14E request. A read
// and a notification use the same CoreBluetooth callback and can race.
var awaitingBackup bool

func settingsCommand(self ID, action string) {
	switch action {
	case "settingsConnect":
		resetRadio()
		config.Lock()
		nativeSettings = config.job
		config.Unlock()
		if nativeSettings == nil {
			return
		}
		settingsLost, awaitingBackup = false, false
		// A recovery job already has an exact target. Rediscover it without
		// issuing another wake request or falling back to a different X-E5.
		if !nativeSettings.wire.reconnected {
			startLookup(false)
			wake.target = setupBLE.directID
		}
		nativeSettings.log("Frameport " + appVersion + " · Looking for X-E5 over Bluetooth")
		step = "scan"
		manager = msg(msg(cls("CBCentralManager"), "alloc"), "initWithDelegate:queue:", self, ID(0))
		schedule("timeout", 35)
		phase = "Looking for the camera"
	case "settingsEnd":
		nativeSettings = nil
		fileOp = fileEvent{}
		resetRadio()
	case "settingsIO":
		if nativeSettings == nil {
			return
		}
		op := <-nativeSettings.ops
		if step != "settings" || settingsLost || device == 0 || fileOp.kind != "" {
			nativeSettings.fail(errors.New("Bluetooth session unavailable"))
			return
		}
		ch := found[op.key]
		if ch == 0 {
			nativeSettings.fail(fmt.Errorf("settings service %s is missing", op.key[:4]))
			return
		}
		props := msg(ch, "properties")
		fileOp = op
		switch op.kind {
		case "subscribe", "unsubscribe":
			if props&0x30 == 0 {
				nativeSettings.fail(fmt.Errorf("camera cannot notify on %s", op.key[:4]))
				return
			}
			msg(device, "setNotifyValue:forCharacteristic:", op.kind == "subscribe", ch)
		case "probe":
			// A notification may already have arrived while this command
			// was waiting on the main queue.
			fileOp = fileEvent{}
			if !awaitingBackup || op.key != backupState {
				return
			}
			nativeSettings.log(fmt.Sprintf("Waiting for 1143 · link connected %t · notifications enabled %t · readable %t",
				msg(device, "state") == 2, msg(ch, "isNotifying") != 0, props&2 != 0))
			if props&2 != 0 {
				nativeSettings.log("Reading 1143 once without repeating the backup request")
				fileOp = op
				msg(device, "readValueForCharacteristic:", ch)
			}
		case "read":
			if props&2 == 0 {
				nativeSettings.fail(errors.New("camera settings are not readable"))
				return
			}
			msg(device, "readValueForCharacteristic:", ch)
		case "write":
			if props&8 == 0 || len(op.data) == 0 || len(op.data) > int(msg(device, "maximumWriteValueLengthForType:", 0)) {
				nativeSettings.fail(fmt.Errorf("confirmed Bluetooth write unavailable on %s (%d bytes)", op.key[:4], len(op.data)))
				return
			}
			if op.key == backupRequest {
				awaitingBackup = true
			}
			data := msg(cls("NSData"), "dataWithBytes:length:", unsafe.Pointer(&op.data[0]), len(op.data))
			msg(device, "writeValue:forCharacteristic:type:", data, ch, 0)
		}
	}
}
func settingsDropped() {
	if nativeSettings != nil && !settingsLost {
		settingsLost = true
		close(nativeSettings.wire.lost)
	}
}
func settingsReady(fw string) {
	wait.advance()
	step = "settings"
	phase = "camera settings"
	nativeSettings.log("X-E5 firmware " + fw + " · checking Bluetooth services")
	// Capture capabilities here. The worker must never call CoreBluetooth.
	props := func(k string) uint {
		if found[k] == 0 {
			return 0
		}
		return uint(msg(found[k], "properties"))
	}
	keys := []string{fileState, backupState, backupRequest}
	if nativeSettings.stats {
		keys = []string{fileState, vitalState, vitalRequest, lensProduct}
		nativeSettings.canReadLens = props(lensProduct)&2 != 0
		nativeSettings.extraReads = readableStats(props, false)
		nativeSettings.wire.setupValues = make(map[string][]byte)
	}
	for _, k := range keys {
		nativeSettings.log(fmt.Sprintf("%s · properties 0x%02X", k[:4], props(k)))
	}
	w := &nativeSettings.wire
	if nativeSettings.stats && !w.reconnected {
		nativeSettings.log("Short stats setup · status reads and report notifications")
		w.setup, w.deferredSubscriptions = statsSetup(props)
	} else {
		if nativeSettings.stats {
			nativeSettings.log("Full stats setup on recovery connection")
		}
		w.setup = settingsSetup(props)
	}
	w.probeAfter = 10 * time.Second // XApp waits up to ten seconds for 1143.
	nativeSettings.ready <- fw
}
func afterAppInfo() {
	if nativeSettings == nil {
		if setupBLE.quickPhoto && readable(powerKey) && identified {
			step = "wakeInitial"
			wake.pending = true
			wakeNote("Reading initial F90F after registration")
			schedule("wakeInitial", 4)
			msg(device, "readValueForCharacteristic:", found[powerKey])
			return
		}
		read(ssid)
		return
	}
	if !readable("2A26") {
		failPair("The camera did not expose a readable firmware version")
		return
	}
	read("2A26")
}
func settingsEvent(kind string, c, e ID) {
	k := uuid(c)
	if settingsLost {
		return
	}
	if kind == "read" && k == backupState {
		if fileOp.kind == "probe" && e != 0 {
			fileOp = fileEvent{}
			nativeSettings.log(fmt.Sprintf("1143 read failed (%d) · still listening", int(msg(e, "code"))))
			return
		}
		if !awaitingBackup {
			nativeSettings.log("Ignored 1143 outside the backup request")
			return
		}
		awaitingBackup = false
		if fileOp.kind == "probe" {
			fileOp = fileEvent{}
		}
	}
	if kind == "read" && (k == fileState || k == backupState || k == restoreState || k == vitalState) {
		kind = "state"
	}
	if kind != "state" {
		if k != fileOp.key {
			return
		}
		if kind == "notify" {
			if fileOp.kind != "subscribe" && fileOp.kind != "unsubscribe" {
				return
			}
			kind = fileOp.kind
		}
		if kind != fileOp.kind {
			return
		}
		fileOp = fileEvent{}
	}
	ev := fileEvent{kind: kind, key: k}
	if e != 0 {
		nativeSettings.log(fmt.Sprintf("Bluetooth %s on %.4s · %s", kind, k, bluetoothEndReason(e)))
		ev.err = errors.New("Bluetooth communication failed. Keep the X-E5 awake and close other camera apps.")
	} else if kind == "state" || kind == "read" {
		d := msg(c, "value")
		n := int(msg(d, "length"))
		if n < 1 || n > 512 {
			ev.err = errors.New("invalid settings response length")
		} else {
			ev.data = make([]byte, n)
			msg(d, "getBytes:length:", unsafe.Pointer(&ev.data[0]), n)
		}
	} else if (kind == "subscribe" || kind == "unsubscribe") && ((msg(c, "isNotifying") != 0) != (kind == "subscribe")) {
		nativeSettings.log(fmt.Sprintf("Notification change not confirmed on %.4s", k))
		ev.err = errors.New("The X-E5 didn’t confirm Bluetooth updates. Exit camera menus and try again.")
	}
	if nativeSettings.stats && kind == "read" && ev.err != nil {
		ev.err = fmt.Errorf("%w · %v", errOptionalRead, ev.err)
	}
	select {
	case nativeSettings.wire.events <- ev:
	default:
		settingsDropped()
	}
}
func firmwareRead(b []byte) {
	fw := strings.TrimSpace(strings.SplitN(string(b), "\x00", 2)[0])
	if len(fw) < 1 || len(fw) > 32 || strings.Trim(fw, "0123456789.") != "" || strings.Trim(fw, ".") == "" {
		failPair("Unreadable camera firmware version")
		return
	}
	settingsReady(fw)
}

// The job worker owns the single reconnect budget. Deliver an error on
// its event channel rather than racing that event with a link-loss signal.
func failToolRegistration(reason string) bool {
	if nativeSettings == nil || device == 0 || manager == 0 || quitting.Load() || msg(manager, "state") != 5 {
		return false
	}
	switch step {
	case "services", "write" + client, "read" + identity, "write" + identity, "retry", "read2A25", "write" + appInfo:
	default:
		return false
	}
	if !sameToolTarget(wake.target, nativeSettings.cameraID, peripheralID(device)) {
		return false
	}
	nativeSettings.log("Registration interrupted · " + phase + " · " + reason)
	wait.advance()
	step = "failed"
	nativeSettings.fail(errToolRegistration)
	return true
}
