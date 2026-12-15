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

func TestMacSettingsBridge(t *testing.T) {
	for _, hook := range []string{"messageHandlers?.frameportSettings", "window.macPreferences=", "window.macStorageVisible", "prefers-color-scheme: dark", "await destination('choose')", "await $('clearThumbs').onclick()", "api('intervalStatus')", "api('copyInterval')"} {
		if !strings.Contains(page, hook) {
			t.Errorf("missing Mac settings hook %q", hook)
		}
	}
	if strings.Count(page, "window.macPreferences=") != 1 {
		t.Fatal("expected a single settings bridge")
	}
}

func TestMacPage(t *testing.T) {
	html := settingsHTML(page)
	if !strings.Contains(html, appVersion+"</small>") || !strings.Contains(html, "Gallery diagnostics") {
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

func TestOptInDiagnostics(t *testing.T) {
	preferencesInTemp(t)
	if !diagnosticsOff.Load() || !strings.Contains(settingsHTML(page), `id="diagnosticLogging">`) {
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
	if diagnosticsOff.Load() || !strings.Contains(settingsHTML(page), `id="diagnosticLogging" checked`) || !strings.Contains(c.history(), "enabled") {
		t.Fatal("diagnostics not enabled after reload")
	}
}
