//go:build darwin || batterytest

package main

import (
	"strings"
	"testing"
)

func TestRemoteOffAfterAcknowledgement(t *testing.T) {
	off := wifiState{0x8000, true}
	s := macStartup("alternate", true)
	var l liveStartup
	l.begin()
	for i, delay := range []int{6, 8, 12, 25} {
		s.sent()
		l.sent(s, off)
		if s.request != 4 || s.attempt != i+1 || !s.automatic {
			t.Fatal(s)
		}
		if strings.Contains(l.status(s, off), "gallery") || strings.Contains(l.status(s, off), "8000") {
			t.Fatal(l.status(s, off))
		}
		s.ticks = delay
		if l.retry(s, off) {
			t.Fatal("used stale pre-launch status")
		}
		if l.observe(off, s, true, false) {
			t.Fatal("read unavailable characteristic")
		}
		for tick := 1; tick <= delay; tick++ {
			s.ticks = tick
			if l.retry(s, off) != (tick == delay && i < 3) {
				t.Fatalf("attempt %d at tick %d", i+1, tick)
			}
		}
	}
	if strings.Count(l.log, "request 4") != 4 || !strings.Contains(l.log, "8000") {
		t.Fatal(l.log)
	}
}
func TestRemoteReason(t *testing.T) {
	off := wifiState{0x8000, true}
	for _, code := range []uint16{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 0xffff} {
		s := macStartup("alternate", true)
		var l liveStartup
		l.begin()
		s.sent()
		l.sent(s, off)
		if !l.observe(off, s, true, true) || l.observe(off, s, true, true) {
			t.Fatal("expected one detail read")
		}
		reason := l.detail(s, off, shortValue(code))
		if (reason != "") != (code >= 1 && code <= 13 && code != 2) {
			t.Fatal(code, reason)
		}
		if l.retry(s, off) != (code == 2) {
			t.Fatal("incorrect fast retry", code)
		}
		if code == 2 {
			for _, state := range []wifiState{{}, {0x8001, true}, {0x8002, true}, {0x8003, true}} {
				if l.retry(s, state) {
					t.Fatal("retried while not off")
				}
			}
			for s.attempt < 4 {
				s.sent()
				l.sent(s, off)
				l.observe(off, s, true, true)
				l.detail(s, off, shortValue(2))
			}
			if l.retry(s, off) {
				t.Fatal("fifth write")
			}
		}
	}
}
func TestRemoteReplyOutOfOrder(t *testing.T) {
	off := wifiState{0x8000, true}
	s := macStartup("alternate", true)
	var l liveStartup
	l.begin()
	s.sent()
	l.sent(s, off)
	l.observe(off, s, true, true)
	s.sent()
	l.sent(s, off)
	l.observe(off, s, true, true)
	if l.detail(s, off, shortValue(2)) != "" || l.retry(s, off) {
		t.Fatal("stale reply")
	}
	l.observe(off, s, true, true)
	ready := wifiState{0x8001, true}
	l.observe(ready, s, true, true)
	if l.detail(s, ready, shortValue(6)) != "" || l.retry(s, ready) {
		t.Fatal("stale conflict")
	}
}
func TestCameraWiFiRequestSelection(t *testing.T) {
	for _, c := range []struct {
		action  string
		live    bool
		request byte
		auto    bool
	}{
		{"autowifi", false, 3, true}, {"startwifi", false, 3, false}, {"alternate", false, 4, false},
		{"alternate", true, 4, true}, {"autowifi", true, 4, true}, {"startwifi", true, 4, true},
	} {
		s := macStartup(c.action, c.live)
		if s.request != c.request || s.automatic != c.auto {
			t.Fatal(c, s)
		}
	}
}
