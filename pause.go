package main

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"
)

// Optional, passive Darwin counters. Never inspect packet contents, addresses
// or other processes. The independent clock also reveals sampler delays.
type pauseSample struct {
	flags, rto             uint32
	retrans                uint64
	at                     time.Time
	queue                  int
	tcp, peer              bool
	packets, rx, disorder  uint64
	window, rtt, peerBytes uint32
}

var platformProbe func(net.Conn) func() pauseSample

type pauseProbe struct {
	mu    sync.Mutex
	ring  [200]pauseSample
	rates rateHistory
	next  int
	// The rest is owned by the import goroutine.
	previous time.Time
	lines    []string
	read     time.Duration
}

func (p *pauseProbe) collect(ctx context.Context, sample func() pauseSample, m *importMeter) {
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for ctx.Err() == nil {
		s := sample()
		s.at = time.Now()
		count := m.received.Load()
		p.mu.Lock()
		if ctx.Err() != nil {
			p.mu.Unlock()
			return
		}
		p.ring[p.next] = s
		p.next = (p.next + 1) % len(p.ring)
		p.rates.add(s, count)
		p.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
func (p *pauseProbe) gap(origin, start, end time.Time, chunk int, offset uint32, n int) {
	duration := end.Sub(start)
	read := min(p.read, duration)
	line := fmt.Sprintf("+%d ms · #%d at %d B · gap %d ms · in read %d ms · outside %d ms · resumed %d B", start.Sub(origin).Milliseconds(), chunk, offset, duration.Milliseconds(), read.Milliseconds(), (duration - read).Milliseconds(), n)
	if !p.previous.IsZero() {
		line += fmt.Sprintf(" · start spacing %d ms", start.Sub(p.previous).Milliseconds())
	}
	p.previous = start
	prev := start
	var longest time.Duration
	var first, last, peerStart, peerEnd pauseSample
	var recovery recoveryWindow
	count, peak := 0, -1
	var window, rtt uint32
	p.mu.Lock()
	for i := range p.ring {
		s := p.ring[(i+p.next)%len(p.ring)]
		if s.at.Before(start) || s.at.After(end) {
			continue
		}
		count++
		longest = max(longest, s.at.Sub(prev))
		prev = s.at
		peak = max(peak, s.queue)
		if s.tcp {
			recovery.add(s)
			if first.at.IsZero() {
				first = s
				window = s.window
			}
			last = s
			window = min(window, s.window)
			rtt = max(rtt, s.rtt)
		}
		if s.peer {
			if peerStart.at.IsZero() {
				peerStart = s
			}
			peerEnd = s
		}
	}
	p.mu.Unlock()
	longest = max(longest, end.Sub(prev))
	line += fmt.Sprintf(" · %d samples · largest sample gap %d ms", count, longest.Milliseconds())
	if peak >= 0 {
		line += fmt.Sprintf(" · queue peak %d B", peak)
	} else {
		line += " · queue unavailable"
	}
	if last.at.After(first.at) && last.rx >= first.rx && last.packets >= first.packets && last.disorder >= first.disorder {
		line += fmt.Sprintf(" · TCP over %d ms · RX %d B / %d packets · min window %d B · max smoothed RTT %d ms", last.at.Sub(first.at).Milliseconds(), last.rx-first.rx, last.packets-first.packets, window, rtt)
		line += " · " + recovery.summary()
	} else {
		line += " · TCP delta unavailable"
	}
	if peerEnd.at.After(peerStart.at) {
		line += fmt.Sprintf(" · AWDL traffic %d B", peerEnd.peerBytes-peerStart.peerBytes)
	} else {
		line += " · AWDL unavailable"
	}
	p.lines = keepLines(p.lines, line, 40)
}
