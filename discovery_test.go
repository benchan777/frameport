//go:build darwin || mactest

package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDiscoveryHandoff(t *testing.T) {
	for _, mode := range []string{"ready", "wrong name", "stop", "cancel join", "failed scan"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			name := "Test-Camera"
			d := newDiscovery[int](name)
			defer d.cancel()
			if mode == "wrong name" {
				name = "Other"
			}
			if mode == "stop" {
				d.cancel()
			}
			if mode == "cancel join" {
				cancel()
			}
			go func() {
				defer close(d.done)
				if mode != "failed scan" {
					d.serve(42)
				}
			}()
			seen := 0
			used := d.use(ctx, name, func(v int) { seen = v })
			if used != (mode == "ready") || (seen == 42) != used {
				t.Fatalf("%v %d", used, seen)
			}
			select {
			case <-d.done:
			case <-time.After(time.Second):
				t.Fatal("worker left running")
			}
			if d.use(ctx, name, func(int) {}) {
				t.Fatal("stale handoff")
			}
		})
	}
}

func TestMacPage(t *testing.T) {
	html := settingsHTML(page)
	if !strings.Contains(html, "0.39.10</small>") || !strings.Contains(html, "Gallery diagnostics") {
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
