package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// A CoreBluetooth identifier is local to this Mac. It is only a discovery
// hint. It never substitutes for pairing, service checks or a fresh report.
var peripheralUUID = regexp.MustCompile("^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$")

func cameraPreference() string { return filepath.Join(filepath.Dir(preference), "last-camera") }

func rememberedCamera() string {
	if preference == "" {
		return ""
	}
	b, err := os.ReadFile(cameraPreference())
	if err != nil || !peripheralUUID.Match(b) {
		return ""
	}
	return strings.ToUpper(string(b))
}

func rememberCamera(id string) bool {
	if preference == "" || !peripheralUUID.MatchString(id) {
		return false
	}
	id = strings.ToUpper(id)
	return id == rememberedCamera() || writePreference(cameraPreference(), id) == nil
}

func xe5Name(name string) bool {
	return strings.Contains(strings.ToUpper(strings.ReplaceAll(name, "-", "")), "XE5")
}

// This session is owned by the CoreBluetooth main queue. Never put its
// identifier in the radio snapshot or diagnostics.
type bluetoothSetup struct {
	quickPhoto          bool
	directID            string
	started             time.Time
	history             string
	extending, extended bool
}

func (s *bluetoothSetup) note(label string) {
	if !s.started.IsZero() {
		s.history += " · " + label + " " + time.Since(s.started).Round(10*time.Millisecond).String()
	}
}

// Camera stats uses the five status values in the report. File and vital
// subscriptions are registered separately by beginRequest. A recovery
// connection still runs the entire original setup.
func statsSetup(props func(string) uint) (reads, deferred []fileEvent) {
	for _, op := range settingsSetup(props) {
		if op.kind == "read" {
			reads = append(reads, op)
		} else if op.kind == "subscribe" {
			deferred = append(deferred, op)
		}
	}
	return reads, deferred
}
