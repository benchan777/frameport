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
	ops := statsSetup(props)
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
	if len(statsSetup(func(string) uint { return 0x10 })) != 0 {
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
