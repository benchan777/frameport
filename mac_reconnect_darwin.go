package main

import (
	"strings"
	"time"
)

var setupBLE bluetoothSetup

func peripheralID(p ID) string {
	return strings.ToUpper(text(msg(msg(p, "identifier"), "UUIDString")))
}

// Called once at the start of automatic photo setup or a camera tool session.
func startLookup(quickPhoto bool) {
	setupBLE = bluetoothSetup{quickPhoto: quickPhoto, started: time.Now(), directID: rememberedCamera()}
}

func lookupLog(line string) {
	if nativeSettings != nil {
		nativeSettings.log(line)
	} else {
		setupBLE.note(line)
	}
}

// The central must be powered on before performing a lookup. Returning false
// leaves discovery on the normal scan path. Only bind a stats job to the
// peripheral after it actually connects, so a stale hint cannot lock out a scan.
func tryDirect(m ID) bool {
	id := setupBLE.directID
	if id == "" {
		return false
	}
	uid := msg(msg(cls("NSUUID"), "alloc"), "initWithUUIDString:", str(id))
	if uid == 0 {
		return false
	}
	ids := msg(cls("NSArray"), "arrayWithObject:", uid)
	msg(uid, "release")
	matches := msg(m, "retrievePeripheralsWithIdentifiers:", ids)
	p := msg(matches, "firstObject")
	if p == 0 || peripheralID(p) != id {
		return false
	}
	if name := text(msg(p, "name")); name != "" && !xe5Name(name) {
		return false
	}
	device = msg(p, "retain")
	step = "direct"
	if setupBLE.quickPhoto && id == wake.target {
		wake.direct = true
		wakeNote("Direct connection issued to remembered peripheral")
	}
	phase = "Connecting to the remembered X-E5"
	lookupLog("Direct connection requested")
	report(phase + "…")
	if nativeSettings != nil {
		nativeSettings.stage("Connecting", phase+"…")
	}
	schedule("timeout", 6)
	msg(m, "connectPeripheral:options:", device, ID(0))
	return true
}

// Replace the manager so a late failure or pending connection from the old
// central cannot interfere with a scan, even when the peer is the same.
func fallbackScan(self ID, reason string) {
	route := setupBLE
	previous := wake.fallback()
	route.directID = ""
	resetRadio()
	setupBLE = route
	if nativeSettings != nil && previous.target != "" {
		wake = previous
		// A direct fallback or startup handoff must stay with this camera.
		nativeSettings.matchCamera(previous.target)
	}
	if route.quickPhoto {
		wake = previous
		if wake.target != "" && !diagnosticsOff.Load() {
			rediscovery.started = time.Now()
		}
		wakeNote("%s · fallback scan · target retained %t · direct attempted %t", reason, wake.target != "", wake.direct)
	}
	lookupLog(reason + " · scanning")
	step = "scan"
	phase = "Looking for the camera"
	if nativeSettings != nil {
		nativeSettings.stage("Connecting", "Scanning for your X-E5…")
		schedule("timeout", 35)
	}
	report("Scanning for your X-E5…")
	manager = msg(msg(cls("CBCentralManager"), "alloc"), "initWithDelegate:queue:", self, ID(0))
}
