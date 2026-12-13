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
