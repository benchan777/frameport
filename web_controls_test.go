//go:build !darwin

package main

import (
	"strings"
	"testing"
)

func webPreferenceMatches(id string, v bool) bool {
	if id == "single" {
		return !strings.Contains(page, `id="single"`)
	}
	return strings.Contains(settingsHTML(page), "id=\""+id+"\" checked") == v
}
func TestBLEControls(t *testing.T) {
	for _, s := range []string{`id="btMeter"`, `id="intervalPanel"`, `id="startupOrigin"`, `id="radioMeters"`, "function updateBLE()", "Wi-Fi <span"} {
		if strings.Count(page, s) != 1 {
			t.Fatal("UI", s)
		}
	}
}
