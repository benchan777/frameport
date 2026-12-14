//go:build darwin || batterytest

package main

import (
	"fmt"
	"strings"
	"time"
)

// XApp 2.7.6(1) reads StateErrorDetails after NotLaunched. This is
// independent of the AP status (A68E) and of the write acknowledgement.
const launchReason = "1587B102-0B6D-4B63-9226-66FCC6D17387"

func macStartup(action string, live bool) wifiStartup {
	s := wifiStartup{automatic: live || action == "autowifi", request: 3}
	if live || action == "alternate" {
		s.request = 4
	}
	return s
}

type liveStartup struct {
	start                 time.Time
	log                   string
	lastAP                string
	asked, freshOff, busy bool
	pending               int
}

func (l *liveStartup) note(format string, args ...any) {
	if l.start.IsZero() || len(l.log) > 4096 {
		return
	}
	l.log += fmt.Sprintf("\n%5.2fs  %s", time.Since(l.start).Seconds(), fmt.Sprintf(format, args...))
}
func (l *liveStartup) begin() {
	*l = liveStartup{start: time.Now(), log: "Frameport " + appVersion + " · X-E5 · remote Wi-Fi startup"}
}
func (l *liveStartup) sent(s wifiStartup, w wifiState) {
	l.asked, l.freshOff, l.busy = false, false, false
	l.lastAP = ""
	l.note("6006 · request %d · attempt %d · %s", s.request, s.attempt, w.label())
}
func (l *liveStartup) observe(w wifiState, s wifiStartup, waiting, readable bool) bool {
	if l.lastAP != w.label() {
		l.lastAP = w.label()
		l.note("A68E · %s", l.lastAP)
	}
	if !waiting {
		return false
	}
	l.freshOff = w.valid && w.state == 0x8000
	if !l.freshOff {
		l.busy = false
		return false
	}
	if l.asked || l.pending != 0 {
		return false
	}
	l.asked = true
	if !readable {
		l.note("1587 · unavailable")
		return false
	}
	l.pending = s.attempt
	return true
}

// Only a confirmed short busy response warrants a fast retry.
// A late callback must never affect a different launch attempt.
func (l *liveStartup) detail(s wifiStartup, w wifiState, b []byte) string {
	pending := l.pending
	l.pending = 0
	if pending == 0 || pending != s.attempt || !l.freshOff || !w.valid || w.state != 0x8000 {
		return ""
	}
	if len(b) != 2 {
		l.note("1587 · no usable reply")
		return ""
	}
	code := u16(b)
	l.note("1587 · %04X", code)
	switch code {
	case 1:
		return "The camera is using FTP. End the FTP session and retry."
	case 2:
		l.busy = true
	case 3:
		return "The camera is busy. Wait for its current operation to finish and retry."
	case 4:
		return "Finish the current operation on the camera and retry."
	case 5:
		return "Complete the camera’s initial setup and retry."
	case 6, 9, 10:
		return "The camera is using USB. End the USB connection and retry."
	case 7, 8:
		return "The camera is in tethered mode. End tethering and retry."
	case 11:
		return "A remote session is already in use. End it on the camera and retry."
	case 12:
		return "The camera reports a pending image transfer. Check its transfer screen and retry."
	case 13:
		return "The camera is using Frame.io. End that session and retry."
	}
	return ""
}

func (l *liveStartup) retry(s wifiStartup, w wifiState) bool {
	if !l.freshOff || !s.automatic || s.request != 4 || s.attempt < 1 || s.attempt >= maxWiFiStarts || !w.valid || w.state != 0x8000 {
		return false
	}
	return l.busy || s.retryDue(w)
}

func (l *liveStartup) status(s wifiStartup, w wifiState) string {
	suffix := strings.Split(w.label(), " (")[0]
	if l.busy {
		suffix = "Camera busy"
	}
	return fmt.Sprintf("Starting remote Wi-Fi · attempt %d of %d · %s", s.attempt, maxWiFiStarts, suffix)
}
