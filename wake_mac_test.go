//go:build darwin || mactest

package main

import (
	"testing"
	"time"
)

func TestStartupAdvertisement(t *testing.T) {
	for _, s := range []string{startupService, startupRED} {
		d := []byte{0xd8, 4, 2, 1, 2, 3, 4, 0}
		if s == startupRED {
			d = []byte{0xd8, 4, 1, 1, 2, 3, 4, 5, 0}
		}
		if ok, _ := startupMatch(s, d, "a", "a"); !ok {
			t.Fatal(s)
		}
		for i := range d {
			if ok, _ := startupMatch(s, d[:i], "a", "a"); ok {
				t.Fatal(i)
			}
		}
		for _, id := range []string{"", "b"} {
			if ok, _ := startupMatch(s, d, id, "a"); ok {
				t.Fatal(id)
			}
		}
		for _, i := range []int{0, 2, len(d) - 1} {
			d[i] ^= 1
			if ok, _ := startupMatch(s, d, "a", "a"); ok {
				t.Fatal(i)
			}
			d[i] ^= 1
		}
	}
}
func TestPowerLabels(t *testing.T) {
	for n := 0; n <= 65535; n++ {
		if ok, _ := remoteSwitch([]byte{byte(n), byte(n >> 8)}); ok != (n == 0x100) {
			t.Fatal(n)
		}
	}
	for _, b := range [][]byte{nil, {0}, {0, 1, 0}} {
		if ok, _ := remoteSwitch(b); ok {
			t.Fatal("bad length")
		}
	}
}

func TestStartupError15Handoff(t *testing.T) {
	if wakeError("CBErrorDomain", 15) == wakeError("CBATTErrorDomain", 15) || wakeError("CBATTErrorDomain", 15) != "CBATTErrorDomain code 15" {
		t.Fatal("domain")
	}
	s := wakeSession{requested: true, target: "xe5", requestedAt: time.Now()}.fallback()
	if s.requestedAt.IsZero() {
		t.Fatal("lost wake timestamp")
	}
	for _, phase := range []string{"wakeLink", "wakeHandoff", "scan", "connect"} {
		if s.status(phase, "scanning") != "Waking your X-E5…" || s.resumed {
			t.Fatal(phase)
		}
	}
	if s.status("failed", "retry") != "retry" {
		t.Fatal("masked failure")
	}
	for _, id := range []string{"", "other", "xe5"} {
		s.galleryConnected(id)
		if s.resumed != (id == "xe5") {
			t.Fatal(id)
		}
	}
	if s.status("services", "connected") != "connected" || !s.watchAfterRelease(false) || s.watchAfterRelease(true) {
		t.Fatal("end state")
	}
	if ok, _ := startupMatch(startupRED, []byte{0xd8, 4, 1, 1, 2, 3, 4, 5, 0}, s.observedID, "xe5"); !ok {
		t.Fatal("standby")
	}
}
func TestDirectWakeFallback(t *testing.T) {
	s := wakeSession{direct: true, target: "cam", lost: true, observedID: "old"}.fallback()
	if !s.direct || s.lost || s.watchAfterRelease(false) {
		t.Fatal("stale session")
	}
	s.galleryConnected("cam")
	if s.resumed || !s.watchAfterRelease(false) {
		t.Fatal("direct connection is not an explicit wake")
	}
}

func TestStandbyDiagnostics(t *testing.T) {
	s := wakeSession{}
	unavailable := s.standbyResult()
	s.scanStarted = true
	silent := s.standbyResult()
	s.seen = 2
	if silent == unavailable || s.standbyResult() == silent {
		t.Fatal("ambiguous standby diagnostics")
	}
}
