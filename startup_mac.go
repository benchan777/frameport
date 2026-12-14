//go:build darwin || mactest

package main

import (
	"fmt"
	"time"
)

const (
	discoveryDelay  = 8 * time.Second
	firstRetryDelay = 16 * time.Second
)

// Track elapsed time independently from the shared Android retry policy.
// CoreBluetooth invokes the launch, status and poll callbacks on its main queue.
type macStartup struct {
	wifiStartup
	first, last    time.Time
	discoveryTried bool
}

func (s *macStartup) sentAt(now time.Time) {
	s.sent()
	if s.attempt == 1 {
		s.first = now
	}
	s.last = now
}

// Called only on a live poll with the current timer token. If Wi-Fi
// becomes ready before this point the normal join runs immediately.
func (s *macStartup) startDiscovery(now time.Time, w wifiState) bool {
	if !s.automatic || s.attempt != 1 || s.discoveryTried || w.ready() || now.Sub(s.first) < discoveryDelay {
		return false
	}
	s.discoveryTried = true
	return true
}

func (s *macStartup) retryAt(now time.Time, w wifiState) bool {
	if s.attempt == 1 && now.Sub(s.first) < firstRetryDelay {
		return false
	}
	return s.retryDue(w)
}

func (s *macStartup) recordAt(now time.Time, w wifiState) {
	if s.attempt == 0 {
		return
	}
	status := "unknown"
	if w.valid {
		status = fmt.Sprintf("%04X", w.state)
	}
	s.history += fmt.Sprintf("\n  #%d · status %s · %d polls · since request %s · since first request %s", s.attempt, status, s.ticks, preciseMS(now.Sub(s.last)), preciseMS(now.Sub(s.first)))
}
