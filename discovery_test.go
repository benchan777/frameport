//go:build darwin || mactest

package main

import (
	"os"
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

func TestMacPage(t *testing.T) {
	html := settingsHTML(page)
	if !strings.Contains(html, "0.39.11</small>") || !strings.Contains(html, "Gallery diagnostics") {
		t.Fatal("wrong page")
	}
	for _, needle := range []string{`id="wifiMeter"`, "startMeter(gallery)", "gallery.offline=true;stopMeter()", "gallery=null;stopMeter()", "api('wifiSignal')"} {
		if !strings.Contains(html, needle) {
			t.Fatal("missing signal meter hook", needle)
		}
	}
	if dst := os.Getenv("MAC_TEST_HTML"); dst != "" {
		if err := os.WriteFile(dst, []byte(html), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
