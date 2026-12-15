package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var standbyPlatform = "Mac"

const standbyWindow = 20
const sampleWindow = 60 * time.Second

// These labels describe how the session began. A switch change later in the
// gallery must not rewrite its history. A direct lookup alone proves nothing.
func (s *wakeSession) classify(phase string, n uint16) string {
	if s.origin != "" || s.lost || s.observedID == "" {
		return s.origin
	}
	switch {
	case s.resumed && s.sleeping:
		s.origin = "sleep"
	case s.resumed:
		s.origin = "explicit"
	case phase == "wakeInitial" && n == 0x0201 && !s.requested:
		s.origin = "already on"
	case phase == "wakeInitial" && n == 0:
		s.initialZero = true
	case (phase == "wakeInitial" || (phase == "ready" && s.initialZero)) && s.direct && s.recovered && s.target == s.observedID && n == remoteOff && !s.requested:
		s.origin = "implicit"
	}
	return s.origin
}

type intervalRun struct {
	start           time.Time
	last            time.Time
	first           time.Duration
	gaps            []float64
	rows            []string
	partial, merged int
}

func (r *intervalRun) add(now time.Time, service string, data []byte, target, id string, dbm int) {
	if target == "" || target != id || (service != startupRED && service != startupService) || r.start.IsZero() || now.Before(r.start) || now.Sub(r.start) > sampleWindow {
		return
	}
	if ok, _ := startupMatch(service, data, target, id); !ok {
		r.partial++
		return
	}
	elapsed := now.Sub(r.start)
	gap := "first"
	if r.last.IsZero() {
		r.first = elapsed
	} else {
		// Coalesce adjacent callbacks from the same advertising event.
		dt := now.Sub(r.last)
		if dt < 10*time.Millisecond {
			r.merged++
			return
		}
		ms := float64(dt) / 1e6
		r.gaps = append(r.gaps, ms)
		gap = fmt.Sprintf("%.1f ms", ms)
	}
	r.last = now
	r.rows = append(r.rows, fmt.Sprintf("%7.3fs · %.4s · %d B · %s · %s", elapsed.Seconds(), service, len(data), rssiText(dbm), gap))
}
func (r *intervalRun) summary() string {
	prefix := fmt.Sprintf("%d standby reports · %d incomplete or unmatched · %d merged", len(r.rows), r.partial, r.merged)
	if len(r.rows) > 0 {
		prefix += fmt.Sprintf("\nFirst seen after %.3f s", r.first.Seconds())
	}
	if len(r.gaps) < 3 {
		return prefix + "\nToo few reports to estimate the interval."
	}
	g := append([]float64(nil), r.gaps...)
	sort.Float64s(g)
	median := (g[len(g)/2] + g[(len(g)-1)/2]) / 2
	long := 0
	for _, d := range g {
		if d > 1.75*median {
			long++
		}
	}
	return fmt.Sprintf("%s\nMedian %.1f ms · min %.1f ms · max %.1f ms\nLong gaps (>1.75× median) · %d. The OS may batch or miss broadcasts.", prefix, median, g[0], g[len(g)-1], long)
}
func rssiText(n int) string {
	if n >= 0 || n < -127 {
		return "RSSI unavailable"
	}
	return fmt.Sprintf("%d dBm", n)
}

// No peripheral identifiers or advertisement contents leave the main queue.
type bleView struct {
	Origin, Result, Details string
	Running                 bool
	DBM, Count              int
}

var bleUI struct {
	sync.Mutex
	bleView
	signalAt time.Time
}

func bleSnapshot(details bool) bleView {
	bleUI.Lock()
	defer bleUI.Unlock()
	v := bleUI.bleView
	if time.Since(bleUI.signalAt) > 8*time.Second {
		v.DBM = 0
	}
	if !details {
		v.Details = ""
	}
	return v
}
func setBLESignal(n int) {
	bleUI.Lock()
	defer bleUI.Unlock()
	if n >= 0 || n < -127 {
		n = 0
	}
	bleUI.DBM = n
	bleUI.signalAt = time.Now()
}
func showOrigin(kind string) {
	bleUI.Lock()
	defer bleUI.Unlock()
	bleUI.Origin = kind
}
func intervalDone(r *intervalRun, why string) {
	bleUI.Lock()
	defer bleUI.Unlock()
	bleUI.Running = false
	bleUI.Count = 0
	if r != nil {
		bleUI.Count = len(r.rows)
	}
	bleUI.Result = why
	bleUI.Details = ""
	if r != nil && !r.start.IsZero() {
		bleUI.Result += fmt.Sprintf(" · %.1f s\n", time.Since(r.start).Seconds()) + r.summary()
		bleUI.Details = "Frameport " + appVersion + " · " + standbyPlatform + " X-E5 standby · observed BLE intervals\n" + bleUI.Result + "\nCallback gaps below 10 ms merged.\n" + strings.Join(r.rows, "\n")
	}
}
func init() {
	intervalLog = func() string { return bleSnapshot(true).Details }
	bleAction = func(action string) (any, error) {
		switch action {
		case "wakeMeasure", "wakeCancel", "wakeSignal":
			if action == "wakeMeasure" && configActive() {
				return nil, fmt.Errorf("Finish the Bluetooth transfer first.")
			}
			bluetooth(action)
		}
		return bleSnapshot(action == "intervalReport"), nil
	}
}
