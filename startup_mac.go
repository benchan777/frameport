//go:build darwin || mactest

package main

import (
	"context"
	"fmt"
	"time"
)

const (
	discoveryDelay  = 5 * time.Second
	firstRetryDelay = 8 * time.Second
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
	if !s.automatic || s.attempt == 0 || s.discoveryTried || !w.valid {
		return false
	}
	// An off status on the first launch often persists until the retry.
	// Avoid scanning a silent channel then. On a retry the X-E5 can go
	// straight from off to ready, about 7.6 s after the latest request.
	starting := w.state == 0x8002
	retryWindow := s.attempt > 1 && w.state == 0x8000 && now.Sub(s.last) >= discoveryDelay
	if !starting && !retryWindow {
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

// Re-enter the same path as the Retry button with a fresh adapter. Both
// passes use the original context and lock, including any native wait.
func runMacJoins(ctx context.Context, progress joinProgress, run func(int) joinState, pause func(context.Context, time.Duration) bool) joinState {
	const attempts = 2
	for i := 1; i <= attempts && ctx.Err() == nil; i++ {
		start := time.Now()
		progress(fmt.Sprintf("Join attempt %d of %d", i, attempts), "")
		result := run(i)
		detail := fmt.Sprintf("Join attempt %d · %s · %s", i, result.Stage, preciseMS(time.Since(start)))
		if result.Stage == "manual" {
			detail += " · " + result.Message
		}
		progress(detail, "")
		if result.Stage != "manual" || !result.retryable || i == attempts || ctx.Err() != nil {
			return result
		}
		progress("retry", "Retrying camera Wi-Fi automatically…")
		if !pause(ctx, time.Second) {
			break
		}
	}
	return manual("Wi-Fi setup interrupted.")
}
