package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCameraHint(t *testing.T) {
	old := preference
	defer func() { preference = old }()
	preference = filepath.Join(t.TempDir(), "Frameport", "destination")
	const id = "550e8400-e29b-41d4-a716-446655440000"
	if rememberedCamera() != "" || !rememberCamera(id) || rememberedCamera() != strings.ToUpper(id) {
		t.Fatal("first connection")
	}
	info, err := os.Stat(cameraPreference())
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("preference must be private")
	}
	for _, bad := range []string{"", "X-E5", id + "\n", id + "-extra", strings.Repeat("g", 36)} {
		if rememberCamera(bad) || rememberedCamera() != strings.ToUpper(id) {
			t.Fatal("invalid ID overwrote camera")
		}
	}
	if err := os.WriteFile(cameraPreference(), []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if rememberedCamera() != "" {
		t.Fatal("bad ID must trigger scan")
	}
	route := bluetoothSetup{quickPhoto: true, directID: id, started: time.Now()}
	route.note("Direct connection requested")
	if !strings.Contains(route.history, "Direct connection requested") || strings.Contains(route.history, id) {
		t.Fatal("bad diagnostics")
	}
}

func TestGalleryNotifications(t *testing.T) {
	if !slices.Equal(subscriptions()[:2], []string{ap, transfer}) {
		t.Fatal("short setup must include AP and transfer notifications")
	}
}

func TestShortStatsSetup(t *testing.T) {
	props := func(string) uint { return 0x32 }
	ops, deferred := statsSetup(props)
	if len(deferred) != len(subscriptions()) {
		t.Fatal("missing fallback notifications")
	}
	var keys []string
	for _, op := range ops {
		if op.kind != "read" {
			t.Fatal("unexpected notification or write")
		}
		keys = append(keys, op.key)
	}
	if !slices.Equal(keys, []string{transfer, ap, loggingSetting, powerKey, remoteBootSetting}) || len(settingsSetup(props)) != len(keys)+len(subscriptions()) {
		t.Fatal(keys)
	}
	if reads, _ := statsSetup(func(string) uint { return 0x10 }); len(reads) != 0 {
		t.Fatal("unreadable status")
	}
}

func TestPhotoScanModes(t *testing.T) {
	old := bluetooth
	defer func() { bluetooth = old }()
	var sent []string
	bluetooth = func(cmd string) { sent = append(sent, cmd) }
	for _, quick := range []bool{true, false} {
		if _, err := action(request{Action: "scan", Enabled: quick}); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(sent, []string{"quickscan", "scan"}) {
		t.Fatal(sent)
	}
}

func TestStatsPowerCheck(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		first, last          uint16
		reads, subscriptions int
	}{
		{"normal", 513, 513, 1, 0}, {"unknownThenOn", 0, 513, 2, 2}, {"stillUnknown", 0, 0, 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &newJob().wire
			w.setupValues = make(map[string][]byte)
			w.setup, w.deferredSubscriptions = statsSetup(func(k string) uint {
				if k == ap || k == transfer {
					return 0x12
				}
				if k == powerKey || k == remoteBootSetting {
					return 2
				}
				return 0
			})
			var reads, subs, status int
			w.send = func(op fileEvent) {
				switch op.kind {
				case "subscribe":
					subs++
					if reads != 1 || subs > 2 || op.key != subscriptions()[subs-1] {
						t.Fatal("unexpected subscription", op)
					}
				case "read":
					if op.key == powerKey {
						reads++
						if reads == 1 {
							op.data = shortValue(tc.first)
						} else {
							if reads > 2 || subs != 2 {
								t.Fatal("incorrect recheck")
							}
							op.data = shortValue(tc.last)
						}
					} else {
						status++
						op.data = shortValue(1)
					}
				default:
					t.Fatal("unexpected write")
				}
				w.events <- op
			}
			if err := w.prepare(); err != nil {
				t.Fatal(err)
			}
			if reads != tc.reads || status != 3 || subs != tc.subscriptions || u16(w.setupValues[powerKey]) != tc.last {
				t.Fatal(reads, subs, status)
			}
		})
	}
}
