package main

import "testing"

func TestWifiVersions(t *testing.T) {
	if got := versionReport([]byte{4, 1, 2, 0, 3}); got != "gallery 2 · remote 1 · firmware update 3 · count 4 · reserved 0" {
		t.Fatal(got)
	}
	if versionReport(nil) != "unexpected response (0 bytes)" {
		t.Fatal("missing data")
	}
}
