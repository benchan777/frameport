package main

import (
	"fmt"
	"github.com/ebitengine/purego"
	"time"
	"unsafe"
)

// Only the two listen-only modes enable duplicate reporting. Resolve the
// exported NSString constant instead of assuming its underlying value.
func repeatedScan(m ID) bool {
	addr, err := purego.Dlsym(purego.RTLD_DEFAULT, "CBCentralManagerScanOptionAllowDuplicatesKey")
	if err != nil || addr == 0 {
		return false
	}
	key := *(*ID)(unsafe.Pointer(addr))
	if key == 0 {
		return false
	}
	opts := msg(cls("NSDictionary"), "dictionaryWithObject:forKey:", msg(cls("NSNumber"), "numberWithBool:", true), key)
	msg(m, "scanForPeripheralsWithServices:options:", ID(0), opts)
	return true
}

var measurement *intervalRun

func endMeasurement(why string) {
	intervalDone(measurement, why)
	measurement = nil
	resetRadio()
}
func measurementCommand(self ID, action string) bool {
	switch action {
	case "wakeMeasure":
		if measurement != nil {
			return true
		}
		if step != "" || device != 0 || manager != 0 || endingWake || nativeSettings != nil || quitting.Load() {
			intervalDone(nil, "Wait for the current Bluetooth session or post-disconnect scan to finish.")
			return true
		}
		target := rememberedCamera()
		if target == "" {
			intervalDone(nil, "Connect once with the X-E5 turned on, then disconnect.")
			return true
		}
		wake = wakeSession{target: target}
		step = "measureStandby"
		measurement = &intervalRun{}
		bleUI.Lock()
		bleUI.Running = true
		bleUI.Count = 0
		bleUI.Details = ""
		bleUI.Result = "Starting Bluetooth…"
		bleUI.Unlock()
		schedule("wakeMeasureEnd", 10)
		manager = msg(msg(cls("CBCentralManager"), "alloc"), "initWithDelegate:queue:", self, ID(0))
	case "wakeCancel":
		if measurement != nil {
			endMeasurement("Measurement canceled")
		}
	case "wakeSignal":
		if device != 0 && nativeSettings == nil && !endingWake && step == "ready" && link == "Bluetooth connected" && msg(device, "state") == 2 && time.Since(wake.lastRSSI) >= 3*time.Second {
			wake.lastRSSI = time.Now()
			msg(device, "readRSSI")
		}
	default:
		if action != fmt.Sprintf("wakeMeasureEnd:%d", wait.serial) || measurement == nil {
			return false
		}
		if measurement.start.IsZero() {
			endMeasurement("Bluetooth did not become ready")
		} else {
			endMeasurement("Measurement complete")
		}
	}
	return true
}
func startMeasurement(m ID) {
	state := msg(m, "state")
	if (state == 0 || state == 1) && measurement.start.IsZero() {
		return
	}
	if state != 5 {
		endMeasurement("Check Bluetooth power and permission.")
		return
	}
	if !measurement.start.IsZero() {
		return
	}
	if !repeatedScan(m) {
		endMeasurement("Repeated Bluetooth reports unavailable.")
		return
	}
	measurement.start = time.Now()
	bleUI.Lock()
	bleUI.Result = "Listening for standby broadcasts"
	bleUI.Unlock()
	schedule("wakeMeasureEnd", int(sampleWindow/time.Second))
}
func recordMeasurement(p, adv, rssi ID) {
	id := peripheralID(p)
	if id != wake.target {
		return
	}
	measurement.add(time.Now(), startupUUID(adv), wakeData(msg(adv, "objectForKey:", str("kCBAdvDataManufacturerData"))), wake.target, id, int(msg(rssi, "integerValue")))
	bleUI.Lock()
	bleUI.Count = len(measurement.rows)
	bleUI.Unlock()
}
func readSignal(_ ID, _ SEL, p, rssi, e ID) {
	if p != device || nativeSettings != nil || link != "Bluetooth connected" {
		return
	}
	if e != 0 {
		setBLESignal(0)
		return
	}
	setBLESignal(int(msg(rssi, "integerValue")))
}
