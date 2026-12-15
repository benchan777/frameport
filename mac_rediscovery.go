//go:build darwin || mactest

package main

import "time"

// Main queue only. Count callbacks, not devices or radio transmissions.
// Keep identifiers and advertisement payloads out of the diagnostics.
type rediscoveryStats struct {
	started, scanning, lastReport time.Time
	callbacks, startup, normal    int
}

var rediscovery rediscoveryStats

func (s *rediscoveryStats) record(now time.Time, paired, startup bool) bool {
	s.callbacks++
	if paired {
		if startup {
			s.startup++
		} else {
			s.normal++
		}
	}
	if s.callbacks == 1 || (paired && s.startup+s.normal == 1) || now.Sub(s.lastReport) >= 5*time.Second {
		s.lastReport = now
		return true
	}
	return false
}

func (s *rediscoveryStats) report(now time.Time, event string) {
	if s.started.IsZero() || diagnosticsOff.Load() {
		return
	}
	if s.scanning.IsZero() {
		wakeNote("Rediscovery · %s · scan not started after %.3f s", event, now.Sub(s.started).Seconds())
		return
	}
	wakeNote("Rediscovery · %s · manager setup %.3f s · scanning %.3f s · callbacks %d · paired startup %d · paired normal %d · other %d",
		event, s.scanning.Sub(s.started).Seconds(), now.Sub(s.scanning).Seconds(), s.callbacks, s.startup, s.normal, s.callbacks-s.startup-s.normal)
}
