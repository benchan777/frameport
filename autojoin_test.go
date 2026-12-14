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
	early, cacheHit, stale, profile, savedOK, silent, cancelSaved, bounded bool
	probes, attempts                                                       int
	abort                                                                  context.CancelFunc
}

func (a *shortcutWiFi) earlyMatch() bool { return a.early }
func (a *shortcutWiFi) capturePrevious() {}
func (a *shortcutWiFi) cached() bool     { a.probes++; return a.cacheHit }
func (a *shortcutWiFi) saved() bool      { a.probes++; return a.profile }
func (a *shortcutWiFi) joinSaved(ctx context.Context) bool {
	a.attempts++
	deadline, ok := ctx.Deadline()
	a.bounded = ok && time.Until(deadline) <= 3*time.Second
	if a.cancelSaved {
		a.abort()
	}
	a.connected = a.savedOK && !a.silent
	return a.savedOK
}
func (a *shortcutWiFi) associate(key string) (bool, int) {
	if a.scans == 0 && a.stale {
		a.associations++
		return false, -3900
	}
	return a.fakeWiFi.associate(key)
}
func TestJoinShortcuts(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		wifi                          shortcutWiFi
		ok                            bool
		scans, associations, attempts int
		log                           string
	}{
		{"early match", shortcutWiFi{early: true, profile: true}, true, 0, 1, 0, "Early discovery · address verified"},
		{"stale early match", shortcutWiFi{early: true, stale: true, profile: true}, true, 1, 2, 1, "Fresh scan · address verified"},
		{"cached", shortcutWiFi{cacheHit: true, profile: true}, true, 0, 1, 0, "Cache · address verified"},
		{"saved", shortcutWiFi{profile: true, savedOK: true}, true, 0, 0, 1, "Saved · address verified"},
		{"stale cache", shortcutWiFi{cacheHit: true, stale: true, profile: true, savedOK: true}, true, 0, 1, 1, "association code -3900"},
		{"missing profile", shortcutWiFi{}, true, 1, 1, 0, "Fresh scan · address verified"},
		{"saved failed", shortcutWiFi{profile: true}, true, 1, 1, 1, "Saved · networksetup"},
		{"false success", shortcutWiFi{profile: true, savedOK: true, silent: true}, true, 1, 1, 1, "Saved · no secure link"},
		{"both failed", shortcutWiFi{cacheHit: true, stale: true, profile: true}, true, 1, 2, 1, "using standard join"},
		{"no DHCP", shortcutWiFi{fakeWiFi: fakeWiFi{noRoute: true}, cacheHit: true}, false, 0, 1, 0, "Fallback · address verified"},
		{"cancel", shortcutWiFi{profile: true, cancelSaved: true}, false, 0, 0, 1, "Saved · networksetup"},
		{"permission denied", shortcutWiFi{fakeWiFi: fakeWiFi{denied: true}}, false, 0, 0, 0, "Location authorization"},
		{"already joined", shortcutWiFi{fakeWiFi: fakeWiFi{connected: true}}, true, 0, 0, 0, "Already connected · address verified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			a := &tc.wifi
			a.abort = cancel
			target := joinTarget{"Test-Camera", "fictional-key", "192.168.0.1"}
			var logs strings.Builder
			result := joinNetwork(ctx, target, a, func(stage, message string) {
				logs.WriteString(stage + " " + message + "\n")
			}, func(ctx context.Context, _ time.Duration) bool { return ctx.Err() == nil })
			if (result.Stage == "joined") != tc.ok || a.scans != tc.scans || a.associations != tc.associations || a.attempts != tc.attempts || a.attempts > 0 && !a.bounded ||
				(tc.name == "already joined" || a.denied) && a.probes != 0 {
				t.Fatalf("%+v %+v %s", result, a, logs.String())
			}
			log := logs.String()
			if !strings.Contains(log, tc.log) || !strings.Contains(log, " ms") || strings.Contains(log, target.ssid) || strings.Contains(log, target.key) {
				t.Fatal(log)
			}
		})
	}
}

func TestLateSavedNetwork(t *testing.T) {
	for _, mode := range []string{"late", "cache", "cancel", "late without route"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			a := &shortcutWiFi{profile: true}
			target := joinTarget{"Camera", "fictional-key", "192.168.0.1"}
			pauses := 0
			var log strings.Builder
			result := joinNetwork(ctx, target, a, func(line, _ string) { log.WriteString(line + "\n") }, func(_ context.Context, d time.Duration) bool {
				if d == 250*time.Millisecond {
					pauses++
					if pauses == 2 {
						switch mode {
						case "late":
							a.connected = true
						case "late without route":
							a.connected = true
							a.noRoute = true
						case "cache":
							a.cacheHit = true
						case "cancel":
							cancel()
						}
					}
				}
				return ctx.Err() == nil
			})
			if (result.Stage == "joined") != (mode == "late" || mode == "cache") || a.scans != 0 || a.attempts != 1 || (a.associations == 1) != (mode == "cache") || !strings.Contains(log.String(), "Saved · link poll 2") {
				t.Fatalf("%+v %+v %s", result, a, log.String())
			}
		})
	}
}
