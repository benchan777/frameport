//go:build darwin || mactest

package main

import (
	"encoding/json"
	"errors"
	"net"
)

var setupSignal func(int) *signalReading

// Native calls are independent so progress and Stop can bypass the camera lock.
func nativeRequest(input string) string {
	return nativeResponse(input, nil)
}

func nativeResponse(input string, image *[]byte) string {
	q := request{nativeImage: image}
	var v any
	err := json.Unmarshal([]byte(input), &q)
	if err == nil {
		switch q.Action {
		case "macPrepareRemoved", "macRunRemoved":
			v, err = macRemovedProbe(q)
		case "macRememberHandle", "macCompareHandles":
			v, err = macHandleReads(q.Version, q.Action == "macRememberHandle", q.Index)
		case "macInvalidHandleProbe":
			v, err = macInvalidHandleProbe(q.Version, q.Enabled)
		case "macDeletionCheck":
			v, err = macDeletionCheck(q.Version, q.Index)
		case "joinWiFi":
			// An absent or invalid address can never pass containsCamera.
			host := net.ParseIP(q.IP)
			if host.To4() == nil || !host.IsPrivate() {
				err = errors.New("Check the camera IP address. Enter a private IPv4 address.")
			} else {
				v, err = action(q)
			}
		case "macSetupSignal":
			if setupSignal != nil {
				v = setupSignal(q.Token)
			}
		case "preferences":
			theme := "light"
			if followSystem.Load() {
				theme = "auto"
			} else if darkMode.Load() {
				theme = "dark"
			}
			v = map[string]any{"theme": theme, "options": preferences(), "version": appVersion}
		default:
			v, err = action(q)
		}
	}
	if err != nil {
		v = map[string]any{"error": err.Error(), "offline": errors.Is(err, errSessionLost)}
	}
	if fields, ok := v.(map[string]any); ok && image != nil {
		if cover, ok := fields["cover"].([]byte); ok {
			*image = cover
			delete(fields, "cover")
		}
	}
	b, e := json.Marshal(v)
	if e != nil {
		return `{"error":"Invalid camera response"}`
	}
	return string(b)
}
