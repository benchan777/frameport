//go:build darwin || mactest

package main

import (
	"strings"
	"testing"
	"time"
)

func TestNativeJoinAddress(t *testing.T) {
	for _, tc := range []struct {
		args    string
		invalid bool
	}{
		{"", true}, {`,"IP":""`, true}, {`,"IP":"invalid"`, true}, {`,"IP":"192.168.0.1"`, false}, {`,"IP":"10.0.1.1"`, false},
	} {
		// A stale token keeps the test away from the real network.
		reply := nativeRequest(`{"Action":"joinWiFi","Token":-1` + tc.args + `}`)
		if strings.Contains(reply, "private IPv4") != tc.invalid || (!tc.invalid && !strings.Contains(reply, "waiting for the X-E5")) {
			t.Fatalf("%s: %s", tc.args, reply)
		}
	}
}

func TestRediscoveryCallbacks(t *testing.T) {
	var s rediscoveryStats
	now := time.Now()
	if !s.record(now, false, false) || s.record(now, false, false) || !s.record(now, true, true) || s.record(now, true, true) || !s.record(now.Add(6*time.Second), true, false) {
		t.Fatal("expected first callback, first paired callback and periodic updates")
	}
	if s.callbacks != 5 || s.startup != 2 || s.normal != 1 {
		t.Fatalf("%+v", s)
	}
}
