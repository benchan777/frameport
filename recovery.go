package main

import (
	"fmt"
	"strings"
	"time"
)

// Decode the fixed arm64 Darwin tcp_connection_info prefix only. Receive
// reordering can be seen here, but only the Mac's own retransmits are known.
func (s *pauseSample) decodeTCP(b []byte) {
	if len(b) < 104 {
		return
	}
	s.tcp = true
	s.flags = u32(b[8:]) & 3 // loss recovery and reordering detected
	s.rto = u32(b[12:])
	s.window, s.rtt = u32(b[36:]), u32(b[44:])
	s.retrans = le.Uint64(b[72:])
	s.packets, s.rx, s.disorder = le.Uint64(b[80:]), le.Uint64(b[88:]), le.Uint64(b[96:])
}

func (s pauseSample) counters() string {
	return fmt.Sprintf("receive window %d B · smoothed RTT %d ms · RTO %d ms · RX out of order %d B · Mac TX retransmitted %d B · recovery %t · reordering %t", s.window, s.rtt, s.rto, s.disorder, s.retrans, s.flags&1 != 0, s.flags&2 != 0)
}

// Use the existing 50 ms sampler. Report the time actually covered by TCP
// samples, which can be shorter than the interval, especially at either end.
type recoveryWindow struct {
	first, last   pauseSample
	flags, maxRTO uint32
}

func (w *recoveryWindow) add(s pauseSample) {
	if !s.tcp {
		return
	}
	if w.first.at.IsZero() {
		w.first = s
	}
	w.last = s
	w.flags |= s.flags
	w.maxRTO = max(w.maxRTO, s.rto)
}
func (w recoveryWindow) summary() string {
	a, b := w.first, w.last
	if a.at.IsZero() {
		return "TCP unavailable"
	}
	text := fmt.Sprintf("max RTO %d ms · recovery %t · reordering %t", w.maxRTO, w.flags&1 != 0, w.flags&2 != 0)
	if !b.at.After(a.at) || b.disorder < a.disorder || b.retrans < a.retrans {
		return text + " · deltas unavailable"
	}
	return fmt.Sprintf("%s · RX out of order +%d B · Mac TX retransmitted +%d B", text, b.disorder-a.disorder, b.retrans-a.retrans)
}

// The sampler owns the intermediate intervals. The import goroutine records
// the final fraction of a second under the same lock, even on cancellation.
type rateHistory struct {
	origin, prev time.Time
	count, total uint32
	window       recoveryWindow
	lines        []string
	finished     bool
}

func (h *rateHistory) add(s pauseSample, count uint32) {
	if h.finished {
		return
	}
	h.window.add(s)
	if s.at.Sub(h.prev) >= time.Second {
		h.record(s.at, count)
		h.window = recoveryWindow{}
		h.window.add(s)
	}
}
func (h *rateHistory) record(at time.Time, count uint32) {
	dt := at.Sub(h.prev)
	if dt <= 0 || count < h.count {
		return
	}
	line := fmt.Sprintf("+%.3fs · %d ms · %d B (%.1f%%) · %.2f MB/s · TCP coverage %d ms · %s", at.Sub(h.origin).Seconds(), dt.Milliseconds(), count, 100*float64(count)/float64(max(h.total, 1)), mbps(count-h.count, dt), h.window.last.at.Sub(h.window.first.at).Milliseconds(), h.window.summary())
	h.lines = keepLines(h.lines, line, 120)
	h.count, h.prev = count, at
}
func (p *pauseProbe) finish(at time.Time, count uint32) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	h := &p.rates
	h.finished = true
	h.record(at, count)
	return strings.Join(h.lines, "\n")
}
