package main

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

type fakeWiFi struct {
	off, denied, connected, noRoute, badPassword bool
	scans, associations, delay                   int
	cancel                                       context.CancelFunc
}

func (a *fakeWiFi) power() bool                     { return !a.off }
func (a *fakeWiFi) permission(context.Context) bool { return !a.denied }
func (a *fakeWiFi) current() bool                   { return a.connected }
func (a *fakeWiFi) scan() (bool, int) {
	a.scans++
	if a.cancel != nil {
		a.cancel()
	}
	return a.scans > a.delay, 0
}
func (a *fakeWiFi) associate(key string) (bool, int) {
	a.associations++
	a.connected = key == "fictional-key" && !a.badPassword
	return a.connected, -3900
}
func (a *fakeWiFi) routed(host string) bool { return !a.noRoute && host == "192.168.0.1" }

func TestAutoJoin(t *testing.T) {
	for _, tc := range []struct {
		label         string
		fake          fakeWiFi
		ok            bool
		scans, assocs int
	}{
		{"early", fakeWiFi{delay: 2}, true, 3, 1},
		{"normal", fakeWiFi{}, true, 1, 1},
		{"already", fakeWiFi{connected: true}, true, 0, 0},
		{"permission", fakeWiFi{denied: true}, false, 0, 0},
		{"off", fakeWiFi{off: true}, false, 0, 0},
		{"missing", fakeWiFi{delay: 9}, false, 3, 0},
		{"auth", fakeWiFi{badPassword: true}, false, 1, 1},
		{"DHCP", fakeWiFi{noRoute: true}, false, 1, 1},
		{"cancel", fakeWiFi{}, false, 1, 0},
		{"missingKey", fakeWiFi{}, false, 0, 0},
	} {
		t.Run(tc.label, func(t *testing.T) {
			target := joinTarget{"Test-Camera", "fictional-key", "192.168.0.1"}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.label == "cancel" {
				tc.fake.cancel = cancel
			}
			if tc.label == "missingKey" {
				target.key = ""
			}
			result := joinNetwork(ctx, target, &tc.fake, func(stage, msg string) {
				if strings.Contains(msg, "fictional-key") {
					t.Fatal("secret exposed")
				}
			}, func(context.Context, time.Duration) bool { return true })
			if (result.Stage == "joined") != tc.ok || tc.fake.scans != tc.scans || tc.fake.associations != tc.assocs || strings.Contains(result.Message, "fictional-key") {
				t.Fatal(result, tc.fake)
			}
		})
	}
}
func TestAddressCheck(t *testing.T) {
	for address, want := range map[string]bool{"192.168.0.2/24": true, "192.168.0.1/24": false, "192.168.1.5/24": false, "169.254.1.2/16": false, "fe80::1/64": false} {
		ip, n, _ := net.ParseCIDR(address)
		n.IP = ip
		if containsCamera([]net.Addr{n}, net.ParseIP("192.168.0.1")) != want {
			t.Fatal(address)
		}
	}
}
func TestJoinIsolation(t *testing.T) {
	before := joinDriver
	entered := make(chan struct{})
	release := make(chan struct{})
	joinDriver = func(ctx context.Context, target joinTarget, report joinProgress) joinState {
		report("scan", "Scanning")
		close(entered)
		<-release
		return joined()
	}
	defer func() { joinDriver = before; update(radio{}) }()
	update(radio{Network: "X-E5", Key: "fictional-key"})
	q := request{Action: "joinWiFi", Token: status.Epoch}
	if _, e := action(q); e != nil {
		t.Fatal(e)
	}
	<-entered
	if _, e := action(q); e != nil {
		t.Fatal(e)
	}
	if _, e := action(request{Action: "connect"}); e == nil {
		t.Fatal("simultaneous launch")
	}
	update(radio{Network: "X-E5", Key: "fictional-key"})
	if status.Join.Stage != "scan" {
		t.Fatal(status.Join)
	}
	update(radio{})
	update(radio{Network: "X-E5", Key: "other-key"})
	close(release)
	nativeJoin.Lock()
	nativeJoin.Unlock()
	if status.Join.Stage != "" {
		t.Fatal("stale result")
	}
	if _, e := action(q); e == nil {
		t.Fatal("stale request")
	}
}

type shortcutWiFi struct {
	fakeWiFi
	early, cacheHit, stale bool
	probes, links          int
	cancelCache            context.CancelFunc
}

func (a *shortcutWiFi) earlyMatch() bool { return a.early }
func (a *shortcutWiFi) capturePrevious() {}
func (a *shortcutWiFi) cached() bool {
	a.probes++
	if a.cancelCache != nil {
		a.cancelCache()
	}
	return a.cacheHit
}
func (a *shortcutWiFi) linkRadio() string { a.links++; return "channel 44 · RSSI -50 dBm" }
func (a *shortcutWiFi) associate(key string) (bool, int) {
	if a.scans == 0 && a.stale {
		a.associations++
		return false, -3900
	}
	return a.fakeWiFi.associate(key)
}

func TestJoinShortcuts(t *testing.T) {
	for _, tc := range []struct {
		label                 string
		wifi                  shortcutWiFi
		ok                    bool
		scans, assocs, probes int
		log                   string
	}{
		{"early", shortcutWiFi{early: true}, true, 0, 1, 0, "Early discovery · address verified"},
		{"cached", shortcutWiFi{cacheHit: true}, true, 0, 1, 1, "Cache · address verified"},
		{"stale early", shortcutWiFi{early: true, stale: true}, true, 1, 2, 0, "Fresh scan · address verified"},
		{"stale cache", shortcutWiFi{cacheHit: true, stale: true}, true, 1, 2, 1, "association code -3900"},
		{"miss", shortcutWiFi{}, true, 1, 1, 1, "Fresh scan 1"},
		{"late broadcast", shortcutWiFi{fakeWiFi: fakeWiFi{delay: 5}}, true, 6, 1, 1, "Brief scan miss"},
		{"missing", shortcutWiFi{fakeWiFi: fakeWiFi{delay: 20}}, false, 8, 0, 1, "Fresh scan 8"},
		{"address timeout", shortcutWiFi{fakeWiFi: fakeWiFi{noRoute: true}, cacheHit: true}, false, 0, 1, 1, "Fallback · address verified"},
		{"cancel", shortcutWiFi{cacheHit: true}, false, 0, 0, 1, "Secure cached match"},
		{"denied", shortcutWiFi{fakeWiFi: fakeWiFi{denied: true}}, false, 0, 0, 0, "Location authorization"},
		{"already", shortcutWiFi{fakeWiFi: fakeWiFi{connected: true}}, true, 0, 0, 0, "Already connected · address verified"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			a := &tc.wifi
			if tc.label == "cancel" {
				a.cancelCache = cancel
			}
			target := joinTarget{"Test-Camera", "fictional-key", "192.168.0.1"}
			var logs strings.Builder
			result := joinNetwork(ctx, target, a, func(stage, message string) {
				logs.WriteString(stage + " " + message + "\n")
			}, func(ctx context.Context, d time.Duration) bool {
				if d != 1300*time.Millisecond && d != 500*time.Millisecond {
					t.Fatalf("unexpected wait %v", d)
				}
				return ctx.Err() == nil
			})
			log := logs.String()
			if (result.Stage == "joined") != tc.ok || a.scans != tc.scans || a.associations != tc.assocs || a.probes != tc.probes ||
				(a.links == 1) != tc.ok || strings.Contains(log, "RSSI -50 dBm") != tc.ok ||
				!strings.Contains(log, tc.log) || !strings.Contains(log, " ms") || strings.Contains(log, target.ssid) || strings.Contains(log, target.key) {
				t.Fatalf("%+v %+v %s", result, a, log)
			}
		})
	}
}
