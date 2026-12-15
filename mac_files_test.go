//go:build darwin || mactest

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMacFileRoundTrip(t *testing.T) {
	preferencesInTemp(t)
	if err := saveSettings("Trip", "01.12", []byte("settings")); err != nil {
		t.Fatal(err)
	}
	list, err := listBackups()
	if err != nil || len(list.Items) != 1 {
		t.Fatal(list, err)
	}
	id := list.Items[0].ID
	path := filepath.Join(t.TempDir(), "Renamed.fpbackup")
	if _, err = exportMacBackup(id, path); err != nil {
		t.Fatal(err)
	}
	if _, err = exportMacBackup(id, path); err == nil {
		t.Fatal("overwrote export")
	}
	if _, err = importMacBackup(path); err == nil {
		t.Fatal("duplicate")
	}
	preference = filepath.Join(t.TempDir(), "destination")
	if _, err = importMacBackup(path); err != nil {
		t.Fatal(err)
	}
	b, err := loadBackup(id)
	if err != nil || b.Name != "Trip" || string(b.Data) != "settings" {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	preference = filepath.Join(t.TempDir(), "destination")
	if err = os.WriteFile(path, bytes.Replace(raw, []byte("Trip"), []byte("Fake"), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = importMacBackup(path); err == nil {
		t.Fatal("bad digest")
	}
	if err = os.Truncate(path, 6<<20+1); err != nil {
		t.Fatal(err)
	}
	if _, err = importMacBackup(path); err == nil {
		t.Fatal("oversized")
	}
}

func TestMacReportsAfterDisconnect(t *testing.T) {
	preferencesInTemp(t)
	defer func() { lastGallery = ""; lastPhoto = "" }()
	diagnosticsOff.Store(false)
	archiveDiagnostics(&camera{name: "X-E5", lastTransfer: "sample"})
	for _, k := range []string{"macGallery", "macPhoto"} {
		v, err := action(request{Action: k})
		if err != nil || !strings.Contains(v.(string), "sample") {
			t.Fatal(k, v, err)
		}
	}
	diagnosticsOff.Store(true)
	if v, _ := action(request{Action: "macPhoto"}); v != "" {
		t.Fatal("disabled")
	}
}
func TestMacTools(t *testing.T) {
	for _, s := range []string{"tools.append($('statsLaunch'),$('backupLaunch'))", "macBackupActions(item,controls,choose,notice);", "macProgress('stats',s);", "macProgress('backup',s);", "api('macExport'", "api('macImport'", "updateConnectionCopy()", "api('macGallery')", "api('macPhoto')", "$('pairingTip').hidden=!r.SetupFailed"} {
		if !strings.Contains(page, s) {
			t.Error(s)
		}
	}
}
