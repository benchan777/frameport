package main

import "fmt"

const ap = "A68E3F66-0FCC-4395-8D4C-AA980B5877FA"
const ssid = "BF6DC9CF-3606-4EC9-A4C8-D77576E93EA4"
const remoteBootSetting = "7170FD5A-56D9-4C19-B043-7A7047D8E1A0"
const loggingSetting = "75823784-FBB7-4B71-ABAE-CD9A34072E3C"
const transfer = "BD17BA04-B76B-4892-A545-B73BA1F74DAE"

// XApp's first and second registration lists. Notifications only. Frameport
// does not change time, location, logging, IPTC or transfer preferences.
func subscriptions() []string {
	return []string{
		ap, transfer, "F9150137-5D40-4801-A8DC-F7FC5B01DA50", "AD06C7B7-F41A-46F4-A29A-712055319122",
		remoteBootSetting, ssid, loggingSetting,
		"E6692C5C-B7CD-44F4-95FC-EDA07CE32560", "AAB609C4-94DD-4D89-BC60-665D5090B828",
		"2A125640-706D-4DD1-B420-C0F4AB93C361", "82A9F452-C5CE-4EF5-8203-3FC9A47F8171",
		"DEEF7187-3F43-4364-9E22-11A8C8A15951", "C95D91AE-B247-4D6D-8661-7DD5D6A0F85B",
	}
}

type wifiState struct {
	state uint16
	valid bool
}

func (w *wifiState) parse(b []byte) {
	w.valid = len(b) == 2
	if w.valid {
		w.state = u16(b)
	}
}
func (w wifiState) ready() bool { return w.valid && w.state == 0x8001 }
func (w wifiState) label() string {
	if !w.valid {
		return "No Wi-Fi status received"
	}
	switch w.state {
	case 0x8000:
		return "Camera Wi-Fi is off (8000)"
	case 0x8001:
		return "Camera Wi-Fi is ready (8001)"
	case 0x8002:
		return "Camera Wi-Fi is starting (8002)"
	case 0x8003:
		return "Wi-Fi reserved for automatic transfer (8003)"
	}
	return fmt.Sprintf("Unrecognized Wi-Fi status (%04X)", w.state)
}

// Automatic starts may repeat the same launch request. The X-E5 can
// acknowledge the BLE write without actually starting its access point.
const maxWiFiStarts = 4
const wifiStatusLimit = 25

type wifiStartup struct {
	request        byte
	automatic      bool
	attempt, ticks int
	history        string
}

func (s *wifiStartup) sent() {
	s.attempt++
	s.ticks = 0
}

func (s *wifiStartup) retryDue(w wifiState) bool {
	if !s.automatic || s.attempt < 1 || s.attempt >= maxWiFiStarts || !w.valid || w.state != 0x8000 {
		return false
	}
	// Give the last retry time to work even if pairing took ~25 seconds.
	delay := [maxWiFiStarts - 1]int{6, 8, 12}
	return s.ticks >= delay[s.attempt-1]
}

func (s *wifiStartup) label() string {
	if !s.automatic {
		return "Starting camera Wi-Fi"
	}
	return fmt.Sprintf("Starting camera Wi-Fi · attempt %d of %d", s.attempt, maxWiFiStarts)
}
func (s *wifiStartup) record(w wifiState) {
	if s.attempt == 0 {
		return
	}
	state := "unknown"
	if w.valid {
		state = fmt.Sprintf("%04X", w.state)
	}
	s.history += fmt.Sprintf(" · #%d %ds %s", s.attempt, s.ticks, state)
}
