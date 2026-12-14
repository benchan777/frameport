//go:build darwin || mactest

package main

import (
	"strings"
	"testing"
	"time"
)

func TestMacDelayedStartup(t *testing.T) {
	t0 := time.Unix(1000, 0)
	off := wifiState{0x8000, true}
	ready := wifiState{0x8001, true}
	// Two observed runs reported ready 14.00 s and 13.81 s after
	// request one. Replay the timing without injecting another launch.
	for _, delay := range []time.Duration{5 * time.Second, 13813 * time.Millisecond, 14001 * time.Millisecond} {
		s := macStartup{wifiStartup: wifiStartup{automatic: true}}
		s.sentAt(t0)
		for tick := 1; time.Duration(tick)*time.Second < delay; tick++ {
			s.ticks = tick
			now := t0.Add(time.Duration(tick) * time.Second)
			if s.startDiscovery(now, off) != (tick == 8) || s.retryAt(now, off) {
				t.Fatalf("unexpected discovery or retry at %d", tick)
			}
		}
		at := t0.Add(delay)
		if s.retryAt(at, ready) || s.startDiscovery(at, ready) {
			t.Fatal("delayed ready camera")
		}
		s.recordAt(at, ready)
		if !strings.Contains(s.history, "#1 · status 8001") || !strings.Contains(s.history, "since first request "+preciseMS(delay)) {
			t.Fatal(s.history)
		}
	}
}
func TestMacStartupFallback(t *testing.T) {
	start := time.Unix(1000, 0)
	off := wifiState{0x8000, true}
	for _, automatic := range []bool{false, true} {
		s := macStartup{wifiStartup: wifiStartup{automatic: automatic}}
		now := start
		for attempt, limit := range []int{16, 8, 12, 25} {
			s.sentAt(now)
			for tick := 1; tick <= limit; tick++ {
				s.ticks = tick
				now = now.Add(time.Second)
				if s.startDiscovery(now, off) != (automatic && attempt == 0 && tick == 8) {
					t.Fatal("duplicate or missed discovery")
				}
				if s.retryAt(now, off) != (automatic && attempt < 3 && tick == limit) {
					t.Fatalf("attempt %d poll %d", attempt, tick)
				}
				for _, w := range []wifiState{{}, {0x8001, true}, {0x8002, true}, {0x8003, true}} {
					if s.retryAt(now, w) {
						t.Fatal("unsafe retry")
					}
				}
			}
			s.recordAt(now, off)
		}
	}
}
func TestMacRadioDetails(t *testing.T) {
	for _, tc := range []struct{ band, channel, want int }{{1, 1, 2412}, {1, 6, 2437}, {1, 13, 2472}, {1, 14, 2484}, {2, 36, 5180}, {2, 44, 5220}, {2, 149, 5745}, {2, 165, 5825}, {1, 36, 0}, {2, 0, 0}, {0, 44, 0}} {
		if got := primaryMHz(tc.band, tc.channel); got != tc.want {
			t.Fatalf("frequency %+v · got %d", tc, got)
		}
	}
	if got := formatRadio(2, 36, 3, -53, -89); got != "5 GHz · channel 36 · primary 5180 MHz · width 80 MHz · RSSI -53 dBm · noise -89 dBm · SNR 36 dB" {
		t.Fatal(got)
	}
	if got := formatRadio(1, 6, 1, -60, 0); got != "2.4 GHz · channel 6 · primary 2437 MHz · width 20 MHz · RSSI -60 dBm" {
		t.Fatal(got)
	}
	if got := formatRadio(0, 0, 0, 0, -127); got != "Radio measurements unavailable" {
		t.Fatal(got)
	}
}
