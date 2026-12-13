package main

import (
	"bytes"
	"testing"
)

func TestPairing(t *testing.T) {
	if string(deviceName()) != "Frameport\x00" {
		t.Fatal("name encoding")
	}
	for _, v := range [][]byte{nil, {0, 0, 0, 0}, {1, 2, 3}, {1, 2, 3, 4, 5}} {
		if pairingReply(v) != nil {
			t.Fatal("premature reply")
		}
	}
	if !bytes.Equal(pairingReply([]byte{1, 2, 3, 0x81}), []byte{1, 2, 3, 0xa1}) {
		t.Fatal("identifier bits")
	}
	var w pairingWait
	old := w.advance()
	w.advance()
	if w.serial == old {
		t.Fatal("stale timer")
	}
	for w.retry() {
		w.attempt++
		if w.attempt > 20 {
			t.Fatal("unbounded retries")
		}
	}
	if w.attempt != 20 {
		t.Fatal(w.attempt)
	}
}
