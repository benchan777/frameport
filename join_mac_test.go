//go:build darwin || mactest

package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestColdDiscovery(t *testing.T) {
	now := time.Unix(100, 0)
	s := macStartup{wifiStartup: wifiStartup{automatic: true}}
	s.sentAt(now)
	off := wifiState{0x8000, true}
	s.ticks = 8
	if s.retryAt(now.Add(7999*time.Millisecond), off) || !s.retryAt(now.Add(8100*time.Millisecond), off) {
		t.Fatal("retry timing")
	}
	second := now.Add(8100 * time.Millisecond)
	s.sentAt(second)
	if s.startDiscovery(second, off) || s.startDiscovery(second.Add(4999*time.Millisecond), off) || !s.startDiscovery(second.Add(5100*time.Millisecond), off) || s.startDiscovery(second.Add(6100*time.Millisecond), off) {
		t.Fatal("discovery window")
	}
	if s.retryAt(second.Add(7650*time.Millisecond), wifiState{0x8001, true}) {
		t.Fatal("retried ready AP")
	}
	s = macStartup{wifiStartup: wifiStartup{automatic: true}}
	s.sentAt(now)
	if s.startDiscovery(now, wifiState{}) || s.startDiscovery(now, wifiState{0x8003, true}) || !s.startDiscovery(now.Add(time.Second), wifiState{0x8002, true}) {
		t.Fatal("explicit starting status")
	}
}

func TestMacJoinRecovery(t *testing.T) {
	for _, tc := range []struct {
		name     string
		first    joinState
		attempts int
		want     string
	}{
		{"immediate", joined(), 1, "joined"},
		{"retry", systemFailure("timeout", -3905), 2, "joined"},
		{"both failed", systemFailure("no network", 0), 2, "manual"},
		{"denied", systemFailure("denied", -3930), 1, "manual"},
		{"authentication", systemFailure("bad key", -3924), 1, "manual"},
		{"permission", manual("permission"), 1, "manual"},
		{"stop", systemFailure("timeout", -3905), 1, "manual"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			n := 0
			var log strings.Builder
			result := runMacJoins(ctx, func(stage, msg string) { log.WriteString(stage) }, func(i int) joinState {
				n++
				if i == 1 || tc.name == "both failed" {
					return tc.first
				}
				return joined()
			}, func(_ context.Context, d time.Duration) bool {
				if d != time.Second {
					t.Fatal(d)
				}
				if tc.name == "stop" {
					cancel()
				}
				return true
			})
			if n != tc.attempts || result.Stage != tc.want || (n > 1 && (!strings.Contains(log.String(), tc.first.Message) || !strings.Contains(log.String(), "attempt 2"))) {
				t.Fatal(n, result, log.String())
			}
		})
	}
}

func TestMacRetryHistory(t *testing.T) {
	old, prep := joinDriver, prepareWiFi
	defer func() { joinDriver = old; prepareWiFi = prep; update(radio{}) }()
	prepareWiFi = func() {}
	count := 0
	joinDriver = func(_ context.Context, _ joinTarget, p joinProgress) joinState {
		count++
		if count == 1 {
			p("First scan", "")
			return manual("failed first")
		}
		p("Second scan", "")
		return joined()
	}
	r := radio{Network: "Test-Camera", Key: "fictional-key"}
	update(r)
	for i := 0; i < 2; i++ {
		if _, e := startJoin(request{Token: status.Epoch}); e != nil {
			t.Fatal(e)
		}
		nativeJoin.Lock()
		nativeJoin.Unlock()
		update(r)
	}
	log := status.Join.Log
	for _, item := range []string{"First scan", "failed first", "manual retry", "Second scan", "Wi-Fi total · joined"} {
		if !strings.Contains(log, item) {
			t.Fatal(log)
		}
	}
	if strings.Contains(log, r.Key) || strings.Contains(log, r.Network) {
		t.Fatal("credentials in history")
	}
	update(radio{})
	update(r)
	if status.Join.Log != "" {
		t.Fatal("history crossed sessions")
	}
}
