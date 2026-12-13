package main

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"
)

// Only run on the CoreBluetooth main queue. One outstanding operation per
// peripheral. Neither the UI nor the transfer worker touches Objective-C IDs.
var nativeSettings *settingsJob
var fileOp fileEvent
var settingsLost bool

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
		settingsLost = false
		nativeSettings.log("Looking for X-E5 over Bluetooth")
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
	nativeSettings.log("Connected · X-E5 · firmware " + fw)
	nativeSettings.ready <- fw
}
func afterAppInfo() {
	if nativeSettings == nil {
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
	if kind == "read" && (k == fileState || k == backupState || k == restoreState) {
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
		ev.err = fmt.Errorf("Bluetooth %s on %s failed (%d)", kind, k[:4], int(msg(e, "code")))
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
		ev.err = errors.New("camera settings notifications unavailable")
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
func allowWindowClose(_ ID, _ SEL, _ ID) bool {
	if configActive() {
		msg(msg(cls("NSApplication"), "sharedApplication"), "activateIgnoringOtherApps:", true)
		return false
	}
	return true
}
