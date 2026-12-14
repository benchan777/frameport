//go:build darwin || mactest

package main

import (
	"strings"
	"testing"
	"time"
)

func TestIntervalSampling(t *testing.T) {
	start := time.Now()
	d := []byte{0xd8, 4, 1, 1, 2, 3, 4, 5, 0}
	r := intervalRun{start: start}
	r.add(start, startupRED, d, "a", "other", -65)
	r.add(start, startupRED, nil, "a", "a", -65)
	if !strings.Contains(r.summary(), "Too few") || r.partial != 1 {
		t.Fatal(r)
	}
	for _, ms := range []int{400, 401, 900, 1400, 1900, 2900, 62000} {
		r.add(start.Add(time.Duration(ms)*time.Millisecond), startupRED, d, "a", "a", -65)
	}
	if r.first != 400*time.Millisecond || r.merged != 1 || len(r.gaps) != 4 || !strings.Contains(r.summary(), "Median 500.0 ms") || !strings.Contains(r.summary(), "median) · 1") {
		t.Fatal(r.summary())
	}
	intervalDone(&r, "Measurement canceled")
	v := bleSnapshot(true)
	if v.Running || !strings.Contains(v.Details, "-65 dBm") || !strings.Contains(v.Result, "canceled") {
		t.Fatal(v)
	}
}
func TestSessionOrigin(t *testing.T) {
	explicit := wakeSession{requested: true, target: "xe5"}.fallback()
	explicit.galleryConnected("xe5")
	if explicit.classify("handoff", 0) != "explicit" || explicit.classify("wakeInitial", 0x201) != "explicit" {
		t.Fatal(explicit)
	}
	for _, id := range []string{"xe5", "wrong"} {
		direct := wakeSession{direct: true, target: "xe5"}.fallback()
		direct.galleryConnected(id)
		if direct.classify("wakeInitial", 0) != "" || (direct.classify("ready", 0x100) == "implicit") != (id == "xe5") {
			t.Fatal(direct)
		}
	}
	normal := wakeSession{observedID: "a"}
	if normal.classify("wakeInitial", 0x201) != "already on" || normal.classify("ready", remoteOff) != "already on" {
		t.Fatal(normal)
	}
	unknown := wakeSession{observedID: "a", target: "a", direct: true}
	if unknown.classify("ready", remoteOff) != "" {
		t.Fatal(unknown)
	}
}
func TestBLEView(t *testing.T) {
	for _, n := range []int{-63, 127, 0, -128} {
		setBLESignal(n)
		if (bleSnapshot(false).DBM != 0) != (n == -63) {
			t.Fatal(n)
		}
	}
	setBLESignal(-62)
	bleUI.Lock()
	bleUI.signalAt = time.Now().Add(-10 * time.Second)
	bleUI.Unlock()
	if bleSnapshot(false).DBM != 0 {
		t.Fatal("stale")
	}
	for _, s := range []string{`id="btMeter"`, `id="intervalPanel"`, `id="startupOrigin"`, `id="radioMeters"`, "function updateBLE()", "Wi-Fi <span"} {
		if strings.Count(page, s) != 1 {
			t.Fatal("UI", s)
		}
	}
}
