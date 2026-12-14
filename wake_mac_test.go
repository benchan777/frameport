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
