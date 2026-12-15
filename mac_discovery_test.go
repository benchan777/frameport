//go:build darwin || mactest

package main

import (
	"strings"
	"testing"
)

// On macOS, only showNetwork publishes the credentials. Until the
// camera reports ready, even a request with the current token must wait.
func TestMacJoinRequiresReadyNetwork(t *testing.T) {
	defer update(radio{})
	for _, w := range []wifiState{{}, {0x8000, true}, {0x8002, true}, {0x8003, true}} {
		update(radio{Message: w.label(), Link: "Bluetooth connected"})
		if _, err := startJoin(request{Token: status.Epoch}); err == nil {
			t.Fatalf("join accepted without a ready network for %v", w)
		}
	}
}

func TestOptInDiagnostics(t *testing.T) {
	preferencesInTemp(t)
	if !diagnosticsOff.Load() {
		t.Fatal("expected diagnostics off")
	}
	c := &camera{}
	c.traceLine("disabled")
	c.observe(0xd212, []byte{2, 0, 0, 0xdf, 20, 0, 0, 0, 0x22, 0xd2, 14, 0, 0, 0}, nil)
	if c.history() != "" || c.summary()["details"] != "" || c.details[0xdf00] != "20" || c.countHint != 14 {
		t.Fatal("viewer state must survive disabled diagnostics")
	}
	if err := setOption("diagnosticLogging", true); err != nil {
		t.Fatal(err)
	}
	loadConnections()
	c.traceLine("enabled")
	if diagnosticsOff.Load() || !strings.Contains(c.history(), "enabled") {
		t.Fatal("diagnostics not enabled after reload")
	}
}
