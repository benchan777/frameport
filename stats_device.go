package main

import (
	"errors"
	"fmt"
	"time"
)

var errOptionalRead = errors.New("optional read unavailable")

// XApp 2.7.6(1) BTCamera.analyzeReadCharacteristic and standard Bluetooth
// Device Information and Battery characteristics. Never read pairing keys,
// network credentials, the separate activity log or arbitrary GATT values.
const (
	lensFirmware  = "621A98D8-6314-4C3E-A683-EEA1D6166606"
	lensSerial    = "DF287E0C-C23F-4F80-AFDD-C2B570288CDB"
	bodySerial    = "E8E40D50-A625-4F1D-96ED-8CEC034F5690"
	syncLocation  = "AAB609C4-94DD-4D89-BC60-665D5090B828"
	resizeEnabled = "82A9F452-C5CE-4EF5-8203-3FC9A47F8171"
	resizeRate    = "2A125640-706D-4DD1-B420-C0F4AB93C361"
	iptcSetting   = "DEEF7187-3F43-4364-9E22-11A8C8A15951"
	errorState    = "1587B102-0B6D-4B63-9226-66FCC6D17387"
	wakeUpMode    = "9C72C205-5740-4F17-9949-0D3FADF2F67A"
)

func readableStats(props func(string) uint, mobile bool) []string {
	var keys []string
	for _, k := range []string{lensFirmware, "2A19", "2A24", "2A29", "2A27", "2A28", lensSerial, bodySerial, "2A25", syncLocation, resizeEnabled, resizeRate, iptcSetting, wakeUpMode, errorState} {
		if !mobile && k == "2A19" {
			continue
		}
		if props(k)&2 != 0 {
			keys = append(keys, k)
		}
	}
	return keys
}

// The core transfer and its acknowledgement always run first. A slow optional
// read must not delay the report indefinitely or leave another read in flight.
func (j *settingsJob) readAdditionalStats(r *cameraReport) {
	if len(j.extraReads) == 0 {
		return
	}
	j.stage("Reading device information", "Checking optional camera and lens information…")
	w := &j.wire
	old := w.timeout
	defer func() { w.timeout = old }()
	end := time.Now().Add(5 * time.Second)
	for _, key := range j.extraReads {
		w.timeout = min(old, 2*time.Second, time.Until(end))
		if w.timeout <= 0 {
			w.trace("Optional reads reached time limit")
			break
		}
		select {
		case <-w.stop:
			return
		default:
		}
		b, err := w.do("read", key, nil)
		if err != nil {
			w.trace("Skipped optional reading " + key[:4] + " · " + err.Error())
			// A failed read callback has cleared the pending operation. On a timeout
			// or disconnect, stop immediately. Never repeat a Bluetooth request.
			if !errors.Is(err, errOptionalRead) {
				break
			}
			continue
		}
		r.record(key, b)
		w.trace(fmt.Sprintf("Optional reading %s · %d bytes", key[:4], len(b)))
	}
}

var logLabels = []string{"Camera model", "Camera ID", "Power events", "Shooting events", "Shooting location", "Shooting settings", "Shooting results", "Lens model", "Lens ID", "Camera status", "Function buttons", "Image transfers", "Thumbnails"}

func codeLabel(n uint16, labels ...string) string {
	if int(n) < len(labels) {
		return labels[n]
	}
	return fmt.Sprintf("Code 0x%04X", n)
}

func (r *cameraReport) record(k string, b []byte) {
	if len(b) == 0 {
		return
	}
	n := uint16(b[0])
	if len(b) >= 2 {
		n = u16(b)
	}
	label, value := "", ""
	switch k {
	case "2A25", lensSerial, bodySerial:
		label = map[string]string{"2A25": "Device serial", lensSerial: "Lens serial", bodySerial: "Camera serial"}[k]
		if text := cleanLens(b); text != "" {
			r.private.Bluetooth[label] = text
		}
		return
	case "2A24", "2A29", "2A27", "2A28", lensFirmware:
		label = map[string]string{"2A24": "Model", "2A29": "Manufacturer", "2A27": "Hardware revision", "2A28": "Software revision", lensFirmware: "Lens firmware"}[k]
		value = cleanLens(b)
	case "2A19":
		if len(b) != 1 || n > 100 {
			return
		}
		label, value = "Battery charge", fmt.Sprintf("%d%%", n)
	case loggingSetting:
		if len(b) == len(logLabels) {
			r.Logging = map[string]string{}
			for i, v := range b {
				r.Logging[logLabels[i]] = codeLabel(uint16(v), "Off", "On")
			}
		}
		label = "Logging flags"
	case remoteBootSetting, resizeEnabled, syncLocation:
		label = map[string]string{remoteBootSetting: "Remote power-on", resizeEnabled: "Resize on transfer", syncLocation: "Location sync"}[k]
		value = codeLabel(n, "Off", "On")
	case iptcSetting:
		label, value = "IPTC metadata", codeLabel(n, "Unavailable", "On", "Off")
	case resizeRate:
		label, value = "Transfer size", codeLabel(n, "XS", "S")
		if n == 65535 {
			value = "None"
		}
	case powerKey:
		label = "Power switch"
		value = map[uint16]string{256: "Off (remote)", 257: "On (remote)", 512: "Off", 513: "On"}[n]
	case ap:
		label = "Camera Wi-Fi"
		if n >= 0x8000 {
			value = codeLabel(n-0x8000, "Off", "Ready", "Starting", "Reserved for auto transfer")
		}
	case transfer:
		label = "Photo transfer"
		if n == 0x8000 || n == 0x8001 {
			value = codeLabel(n-0x8000, "Unavailable", "Ready")
		}
	case wakeUpMode:
		label, value = "Wake mode", fmt.Sprintf("0x%04X", n)
	case errorState:
		label, value = "Camera status code", fmt.Sprintf("0x%04X", n)
	default:
		return
	}
	if value != "" {
		r.Device[label] = value
	}
	r.private.Bluetooth[label] = fmt.Sprintf("% X", b)
}
