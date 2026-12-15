//go:build !darwin

package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func preferencesInTemp(t *testing.T) {
	off := diagnosticsOff.Load()
	t.Cleanup(func() { diagnosticsOff.Store(off) })
	path, old := preference, preferences()
	preference = filepath.Join(t.TempDir(), "prefs", "destination")
	loadConnections()
	t.Cleanup(func() { preference = path; options.Lock(); options.connectionSettings = old; options.Unlock() })
}
func TestConnectionPreferences(t *testing.T) {
	preferencesInTemp(t)
	if preferences() != (connectionSettings{true, true, false}) {
		t.Fatal("defaults")
	}
	for i := 0; i < 8; i++ {
		want := connectionSettings{i&1 != 0, i&2 != 0, i&4 != 0}
		for id, v := range map[string]bool{"autoGallery": want.Gallery, "restore": want.Restore, "diagnosticLogging": want.Diagnostics} {
			if e := setOption(id, v); e != nil {
				t.Fatal(e)
			}
			if strings.Contains(settingsHTML(page), "id=\""+id+"\" checked") != v {
				t.Fatal(id)
			}
		}
		loadConnections()
		if preferences() != want {
			t.Fatal("reload", i)
		}
	}
	if setOption("unknown", false) == nil {
		t.Fatal("invalid key")
	}
}
func TestRestoreRouting(t *testing.T) {
	preferencesInTemp(t)
	for _, tc := range []struct {
		name, initial, second, after, want string
		calls                              int
	}{
		{"camera", "cam", "cam", "home", restoredWiFi, 1},
		{"no network", "", "", "home", restoredWiFi, 1},
		{"manual switch", "other", "other", "", keptWiFi, 0},
		{"switch while waiting", "cam", "other", "", keptWiFi, 0},
		{"already home", "home", "home", "", restoredWiFi, 0},
		{"failure", "cam", "cam", "cam", failedWiFi, 1},
		{"off", "off", "off", "", failedWiFi, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current := tc.initial
			calls := 0
			result := checkPrevious(context.Background(), priorWiFi{"en0", "home", "cam"}, func() (string, bool) { return current, current != "off" }, func(_ context.Context, _ priorWiFi) { calls++; current = tc.after }, func(context.Context, time.Duration) bool {
				if calls == 0 {
					current = tc.second
				}
				return true
			})
			if calls != tc.calls || result != tc.want {
				t.Fatal(calls, result)
			}
		})
	}
}
func TestRememberOnlyActualSwitch(t *testing.T) {
	preferencesInTemp(t)
	old := restoreDriver
	defer func() { restoreDriver = old; previousWiFi = priorWiFi{} }()
	calls := 0
	restoreDriver = func(ctx context.Context, p priorWiFi) string { calls++; return p.previous }
	rememberNetwork("en0", "cam", "cam")
	rememberNetwork("en0", "", "cam")
	if finishWiFi() != "" || calls > 0 {
		t.Fatal("nothing to restore")
	}
	rememberNetwork("en0", "home", "cam")
	if finishWiFi() != "home" || finishWiFi() != "" || calls != 1 {
		t.Fatal("single restore")
	}
	rememberNetwork("en0", "home", "cam")
	if err := setOption("restore", false); err != nil {
		t.Fatal(err)
	}
	if finishWiFi() != "" || calls != 1 {
		t.Fatal("disabled")
	}
}

func TestOlderConnectionFile(t *testing.T) {
	preferencesInTemp(t)
	if err := writePreference(settingsFile(), `{"Single":false,"Gallery":false,"Restore":true}`); err != nil {
		t.Fatal(err)
	}
	loadConnections()
	if preferences() != (connectionSettings{false, true, false}) || strings.Contains(page, `id="single"`) {
		t.Fatal("old setting migration")
	}
	if setOption("single", true) == nil {
		t.Fatal("obsolete preference")
	}
}
