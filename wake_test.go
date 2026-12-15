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
		if s.status(phase, "scanning") != "Waking your powered-off X-E5…" || s.resumed {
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

func TestSleepingGalleryWake(t *testing.T) {
	for _, tc := range []struct {
		service string
		data    []byte
	}{
		{startupRED, []byte{216, 4, 1, 0, 0, 0, 0, 0, 1}},
		{startupService, []byte{216, 4, 2, 0, 0, 0, 0, 1}},
	} {
		ok, sleeping, _ := galleryStartup(tc.service, tc.data, "xe5", "xe5")
		if !ok || !sleeping {
			t.Fatal("missed sleeping camera")
		}
		if off, _ := startupMatch(tc.service, tc.data, "xe5", "xe5"); off {
			t.Fatal("sleep counted as power off")
		}
		if ok, _, _ := galleryStartup(tc.service, tc.data, "xe5", "other"); ok {
			t.Fatal("different peripheral")
		}
		tc.data[len(tc.data)-1] = 0
		if ok, sleeping, _ := galleryStartup(tc.service, tc.data, "xe5", "xe5"); !ok || sleeping {
			t.Fatal("power off")
		}
	}
	s := wakeSession{target: "xe5", requested: true, sleeping: true}
	for i := 0; i <= 2; i++ {
		s = s.fallback()
		if s.status("scan", "") != "Waking your X-E5 from sleep…" || s.canRetryRegistration("other") || s.canRetryRegistration("xe5") != (i < 2) {
			t.Fatal(i, s)
		}
		s.galleryConnected("xe5")
		if s.classify("handoff", 0) != "sleep" {
			t.Fatal(s)
		}
		s.registrationRetries++
	}
	if (wakeSession{target: "xe5"}).canRetryRegistration("xe5") {
		t.Fatal("normal connection")
	}
}

func TestAfterRelease(t *testing.T) {
	for _, ad := range []struct {
		service string
		data    []byte
	}{
		{startupRED, []byte{0xd8, 4, 1, 0, 0, 0, 0, 0, 1}},
		{startupService, []byte{0xd8, 4, 2, 0, 0, 0, 0, 1}},
	} {
		for _, d := range [][]byte{nil, ad.data[:len(ad.data)-1]} {
			if _, ok := afterRelease(ad.service, d, "xe5", "xe5"); ok {
				t.Fatal("incomplete record ended scan")
			}
		}
		if _, ok := afterRelease(ad.service, ad.data, "xe5", "other"); ok {
			t.Fatal("other camera")
		}
		if _, ok := afterRelease("", ad.data, "xe5", "xe5"); ok {
			t.Fatal("missing startup service")
		}
		for _, want := range []string{"Sleep observed · physical switch ON", "Standby observed · physical switch OFF"} {
			if got, ok := afterRelease(ad.service, ad.data, "xe5", "xe5"); !ok || got != want {
				t.Fatalf("%s: %q", ad.service, got)
			}
			ad.data[len(ad.data)-1] = 0
		}
	}
}
