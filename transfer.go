package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// All durations use Go's monotonic clock. Only the original-file request
// path is timed. Preview traffic and retries never inflate the goodput.
type transferTrace struct {
	intervals                                string
	mode                                     string
	probe                                    *pauseProbe
	job                                      *photoJob
	started, dataStart                       time.Time
	setup, download, verify, publish, writes time.Duration
	window, advertised                       uint32
	destination                              string
	chunks, busy, short, reads, stalls       int
	first, body, tail, longest, stalled      time.Duration
	current                                  chunkTrace
	details                                  []string
	tcpStart, tcpEnd                         string
	mu                                       sync.Mutex
	samples                                  []string
}

type chunkTrace struct {
	offset               uint32
	start, first, last   time.Time
	bytes, reads, stalls int
	longest, stalled     time.Duration
}

func (d *transferTrace) payload(n int, now time.Time) {
	if n <= 0 {
		return
	}
	c := &d.current
	if c.first.IsZero() {
		c.first = now
	} else {
		gap := now.Sub(c.last)
		c.longest = max(c.longest, gap)
		if gap >= 200*time.Millisecond {
			c.stalls++
			c.stalled += gap
			if d.probe != nil {
				d.probe.gap(d.dataStart, c.last, now, d.chunks+1, c.offset+uint32(c.bytes), n)
			}
		}
	}
	c.last = now
	c.bytes += n
	c.reads++
}

func keepLines(list []string, line string, limit int) []string {
	if len(list) < limit {
		return append(list, line)
	}
	list[4] = "… intermediate samples omitted …"
	copy(list[5:], list[6:])
	list[len(list)-1] = line
	return list
}
func mbps(n uint32, dt time.Duration) float64 {
	if dt <= 0 {
		return 0
	}
	return float64(n) / 1e6 / dt.Seconds()
}

func (d *transferTrace) endChunk(pos, want uint32, err error, now time.Time) {
	c := d.current
	d.chunks++
	status := "ok"
	if d.job != nil && d.job.stopped.Load() {
		status = "stopped"
	} else if errors.Is(err, rejected(0x2019)) {
		d.busy++
		status = "busy"
	} else if errors.Is(err, os.ErrDeadlineExceeded) {
		status = "timeout (30 s idle limit)"
	} else if err != nil {
		status = "failed"
	} else if c.bytes < int(want) {
		d.short++
		status = "short"
	}
	if c.first.IsZero() {
		c.first = now
		c.last = now
	}
	first, body, tail := c.first.Sub(c.start), c.last.Sub(c.first), now.Sub(c.last)
	d.first += first
	d.body += body
	d.tail += tail
	d.stalls += c.stalls
	d.reads += c.reads
	d.stalled += c.stalled
	d.longest = max(d.longest, c.longest)
	d.details = keepLines(d.details, fmt.Sprintf("#%d +%d B · %s %d/%d B · first %d ms · body %d ms · reply %d ms · %.2f MB/s · %d reads · max gap %d ms", d.chunks, pos, status, c.bytes, want, first.Milliseconds(), body.Milliseconds(), tail.Milliseconds(), mbps(uint32(c.bytes), now.Sub(c.start)), c.reads, c.longest.Milliseconds()), 32)
}

// Sample only the existing socket. Platform hooks never issue camera
// requests, run a speed test, scan nearby networks or change socket options.
var socketDetail func(uintptr) string
var radioSample func(context.Context, net.Conn) string

func socketSample(link net.Conn) string {
	conn, ok := link.(*net.TCPConn)
	if !ok {
		return "TCP details unavailable"
	}
	raw, err := conn.SyscallConn()
	if err != nil {
		return "socket closed"
	}
	var result string
	err = raw.Control(func(fd uintptr) {
		if n, e := syscall.GetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF); e == nil {
			result = fmt.Sprintf("receive buffer %d B", n)
		}
		if socketDetail != nil {
			result += socketDetail(fd)
		}
	})
	if err != nil || result == "" {
		return "TCP details unavailable"
	}
	return result
}

// Sampling runs off the import path. A stalled OS call cannot block a
// camera read, and a late result belongs only to this file's report.
func (d *transferTrace) monitor(link net.Conn, m *importMeter) func() {
	d.tcpStart = socketSample(link)
	d.dataStart = time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	if platformProbe != nil {
		if read := platformProbe(link); read != nil {
			d.probe = &pauseProbe{rates: rateHistory{origin: d.dataStart, prev: d.dataStart, total: m.total}}
			go d.probe.collect(ctx, read, m)
		}
	}
	sample := radioSample
	go func() {
		timer := time.NewTicker(5 * time.Second)
		defer timer.Stop()
		prev, n := d.dataStart, uint32(0)
		for {
			now, count := time.Now(), m.received.Load()
			line := fmt.Sprintf("+%.1fs · ", now.Sub(d.dataStart).Seconds())
			if now.Sub(prev) >= time.Second {
				line += fmt.Sprintf("%.2f MB/s · %d B · %s · ", mbps(count-n, now.Sub(prev)), count, socketSample(link))
			}
			prev, n = now, count
			if sample != nil {
				line += sample(ctx, link)
			}
			if ctx.Err() != nil {
				return
			}
			d.mu.Lock()
			d.samples = keepLines(d.samples, line, 48)
			d.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
		}
	}()
	return func() {
		end := time.Now()
		d.download = end.Sub(d.dataStart)
		cancel()
		if d.probe != nil {
			d.intervals = d.probe.finish(end, m.received.Load())
		}
		d.tcpEnd = socketSample(link)
	}
}

func (d *transferTrace) report(state string, received, total uint32) string {
	elapsed := time.Since(d.started)
	rate := mbps(received, d.download)
	platform := map[string]string{"darwin": "macOS", "android": "Android"}[runtime.GOOS]
	if platform == "" {
		platform = runtime.GOOS
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Frameport "+appVersion+" · X-E5 · %s/%s · last photo · %s\n", platform, runtime.GOARCH, state)
	fmt.Fprintf(&b, "%d/%d B · %.2f s total · %.2f MB/s end to end\n", received, total, elapsed.Seconds(), mbps(received, elapsed))
	fmt.Fprintf(&b, "Download loop %.2f s · %.2f MB/s (%.2f Mbps) · includes temp writes and retries\n", d.download.Seconds(), rate, 8*rate)
	fmt.Fprintf(&b, "Setup through metadata %d ms · temp writes %d ms · verify/sync %d ms · publish %d ms (%s)\n", d.setup.Milliseconds(), d.writes.Milliseconds(), d.verify.Milliseconds(), d.publish.Milliseconds(), d.destination)
	if d.mode != "" {
		fmt.Fprintf(&b, "Mac request mode · %s\n", d.mode)
	}
	fmt.Fprintf(&b, "D235 %d B · request limit %d B · %d requests · %d busy · %d short\n", d.advertised, d.window, d.chunks, d.busy, d.short)
	fmt.Fprintf(&b, "101B totals · wait for first payload %d ms · receiving %d ms · final reply %d ms\n", d.first.Milliseconds(), d.body.Milliseconds(), d.tail.Milliseconds())
	fmt.Fprintf(&b, "%d payload reads · %d gaps ≥200 ms (%d ms combined) · longest %d ms\n", d.reads, d.stalls, d.stalled.Milliseconds(), d.longest.Milliseconds())
	if d.tcpStart != "" {
		fmt.Fprintf(&b, "TCP start · %s\nTCP end · %s\n", d.tcpStart, d.tcpEnd)
	}
	d.mu.Lock()
	if len(d.samples) > 0 {
		fmt.Fprintf(&b, "Link samples · interval payload rates, cumulative TCP counters\n%s\n", strings.Join(d.samples, "\n"))
	} else {
		b.WriteString("Link sample unavailable\n")
	}
	d.mu.Unlock()
	if d.intervals != "" {
		fmt.Fprintf(&b, "Payload rates · ~1 s intervals and final fraction · cumulative file position · recovery and retransmits observed on Mac only\n%s\n", d.intervals)
	}
	if d.probe != nil && len(d.probe.lines) > 0 {
		fmt.Fprintf(&b, "Payload pauses ≥200 ms · start time and file offset · sampled every 50 ms inside each pause · AWDL totals system-wide\n%s\n", strings.Join(d.probe.lines, "\n"))
	}
	if len(d.details) > 0 {
		fmt.Fprintf(&b, "Camera requests · offset, received/requested, timing\n%s\n", strings.Join(d.details, "\n"))
	}
	return strings.TrimSpace(b.String())
}
