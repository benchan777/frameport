package main

import (
	"io"
	"sync/atomic"
	"time"
)

// A second loopback request can read this snapshot while the import holds
// the camera lock. No additional commands are sent to the camera.
type importMeter struct {
	version, index, token int
	name                  string
	total                 uint32
	received              atomic.Uint32
	trace                 *transferTrace
	loopStart             atomic.Pointer[time.Time]
}

var activeImport atomic.Pointer[importMeter]

func progressSnapshot(q request) any {
	m := activeImport.Load()
	if m == nil || m.version != q.Version || m.index != q.Index || m.token != q.Token {
		return false
	}
	n := m.received.Load()
	out := map[string]any{"name": m.name, "size": m.total, "received": n}
	if t := m.loopStart.Load(); t != nil && n > 0 && n < m.total && time.Since(*t) >= 500*time.Millisecond {
		out["rate"] = mbps(n, time.Since(*t))
	}
	return out
}

// Each 101B data packet may take several seconds. Count its body as it
// arrives. Use the absolute file offset so retries never count bytes twice.
type payloadCounter struct {
	meter *importMeter
	pos   uint32
}

func (c *payloadCounter) Write(p []byte) (int, error) {
	if c.meter.trace != nil {
		c.meter.trace.payload(len(p), time.Now())
	}
	c.pos += uint32(len(p))
	if c.pos > c.meter.received.Load() {
		c.meter.received.Store(c.pos)
	}
	return len(p), nil
}

func readPacket(r io.Reader, m *importMeter, tx, pos, requested uint32) ([]byte, error) {
	var h [4]byte
	if _, e := io.ReadFull(r, h[:]); e != nil {
		return nil, e
	}
	n := u32(h[:])
	if n < 12 || n > 16<<20 {
		return nil, errFrameLength
	}
	b := make([]byte, n)
	copy(b, h[:])
	start := 4
	if m != nil {
		if _, e := io.ReadFull(r, b[4:12]); e != nil {
			return nil, e
		}
		start = 12
		if u16(b[4:]) == 2 && u16(b[6:]) == 0x101b && u32(b[8:]) == tx && n-12 <= requested && pos <= m.total && n-12 <= m.total-pos {
			r = io.TeeReader(r, &payloadCounter{meter: m, pos: pos})
		}
	}
	_, e := io.ReadFull(r, b[start:])
	return b, e
}
