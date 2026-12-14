//go:build darwin || mactest

package main

import (
	"fmt"
	"strings"
)

// CoreWLAN reports a channel and band. Calculate the primary channel
// frequency, not the center of a bonded channel.
func primaryMHz(band, channel int) int {
	switch band {
	case 1: // 2.4 GHz
		if channel == 14 {
			return 2484
		}
		if channel >= 1 && channel <= 13 {
			return 2407 + 5*channel
		}
	case 2: // 5 GHz
		if channel >= 32 && channel <= 177 {
			return 5000 + 5*channel
		}
	}
	return 0
}

func formatRadio(band, channel, width, rssi, noise int) string {
	var parts []string
	if band == 1 {
		parts = append(parts, "2.4 GHz")
	} else if band == 2 {
		parts = append(parts, "5 GHz")
	}
	if channel > 0 && channel <= 233 {
		parts = append(parts, fmt.Sprintf("channel %d", channel))
		if mhz := primaryMHz(band, channel); mhz != 0 {
			parts = append(parts, fmt.Sprintf("primary %d MHz", mhz))
		}
	}
	if width >= 1 && width <= 4 {
		parts = append(parts, fmt.Sprintf("width %d MHz", 20<<(width-1)))
	}
	valid := func(v int) bool { return v < 0 && v > -127 }
	if valid(rssi) {
		parts = append(parts, fmt.Sprintf("RSSI %d dBm", rssi))
	}
	if valid(noise) {
		parts = append(parts, fmt.Sprintf("noise %d dBm", noise))
	}
	if valid(rssi) && valid(noise) {
		parts = append(parts, fmt.Sprintf("SNR %d dB", rssi-noise))
	}
	if len(parts) == 0 {
		return "Radio measurements unavailable"
	}
	return strings.Join(parts, " · ")
}
