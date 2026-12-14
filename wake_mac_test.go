//go:build darwin || mactest

package main

import "testing"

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
func TestWakePowerGuard(t *testing.T) {
	for mask := 0; mask < 64; mask++ {
		s := wakeSession{requested: mask&1 != 0, resumed: mask&2 != 0, confirmed: mask&4 != 0, lost: mask&8 != 0, target: "cam"}
		id := "cam"
		if mask&16 != 0 {
			id = "wrong"
		}
		if s.canEnd(id, mask&32 != 0) != (mask == 39) {
			t.Fatal(mask)
		}
	}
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

func TestDirectWakeFallback(t *testing.T) {
	before := wakeSession{target: "saved", direct: true, lost: true, confirmed: true}
	s := before.fallback()
	if s.canEnd("saved", true) || s.confirmed || s.lost {
		t.Fatal("stale authorization or loss state")
	}
	s.confirmed = true
	if !s.canEnd("saved", true) || s.canEnd("other", true) || s.canEnd("saved", false) {
		t.Fatal("direct wake guard")
	}
	s.lost = true
	if s.canEnd("saved", true) {
		t.Fatal("lost link")
	}
	s.lost = false
	s.requested = true
	if s.canEnd("saved", true) {
		t.Fatal("incomplete explicit handoff")
	}
}

func TestPassiveStandbyIndependentOfWrite(t *testing.T) {
	s := wakeSession{direct: true, target: "cam", observedID: "cam"}
	s.confirmed, _ = remoteSwitch([]byte{0, 0})
	if s.canEnd("cam", true) || !s.watchAfterRelease(false) || s.watchAfterRelease(true) {
		t.Fatal("unknown initial state should only allow observation")
	}
	s.confirmed = true
	s.pending = true
	if s.canEnd("cam", true) {
		t.Fatal("earlier read outstanding")
	}
	s.pending = false
	if !s.canEnd("cam", true) {
		t.Fatal("verified session")
	}
	s.lost = true
	if !s.watchAfterRelease(false) || s.canEnd("cam", true) {
		t.Fatal("lost link")
	}
	if s.fallback().watchAfterRelease(false) {
		t.Fatal("no gallery peripheral")
	}
}

func TestWiFiSampleCannotGrantShutdown(t *testing.T) {
	for _, initial := range []bool{false, true} {
		for _, sample := range []bool{false, true} {
			s := wakeSession{confirmed: initial, direct: true, target: "cam"}
			s.observePower(sample)
			if s.canEnd("cam", true) != (initial && sample) {
				t.Fatal(initial, sample)
			}
		}
	}
}
