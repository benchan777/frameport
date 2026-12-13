package main

import "testing"

func TestWifiConfirmation(t *testing.T) {
	var w wifiState
	for _, b := range [][]byte{nil, {1}, {0, 128}, {2, 128}, {3, 128}, {1, 0}, {128, 1}, {1, 128}, {0, 128}, {1, 128, 1}} {
		w.parse(b)
		if w.ready() != (string(b) == "\x01\x80") {
			t.Fatal(b, w.label())
		}
	}
}

func TestWiFiRetryPolicy(t *testing.T) {
	off := wifiState{state: 0x8000, valid: true}
	var manual wifiStartup
	manual.sent()
	manual.ticks = wifiStatusLimit
	if manual.retryDue(off) {
		t.Fatal("manual retry")
	}
	quick := wifiStartup{automatic: true}
	for i, delay := range []int{6, 8, 12, 25} {
		quick.sent()
		for tick := 1; tick <= delay; tick++ {
			quick.ticks = tick
			for _, w := range []wifiState{{}, {0x8001, true}, {0x8002, true}, {0x8003, true}, {0x8000, false}} {
				if quick.retryDue(w) {
					t.Fatal(i, w)
				}
			}
			if quick.retryDue(off) != (tick == delay && i < 3) {
				t.Fatal(i, tick)
			}
		}
	}
}
