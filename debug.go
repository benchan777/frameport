package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type timeline struct {
	start                   time.Time
	first, latest           []string
	savedCount, failedCount int
	savedBytes              uint64
}

func (c *camera) traceLine(s string) {
	if c.start.IsZero() {
		c.start = time.Now()
	}
	s = fmt.Sprintf("%6.2fs  %s", time.Since(c.start).Seconds(), s)
	if len(c.first) < 70 {
		c.first = append(c.first, s)
		return
	}
	if len(c.latest) >= 180 {
		c.latest = c.latest[1:]
	}
	c.latest = append(c.latest, s)
}
func (c *camera) history() string {
	s := strings.Join(c.first, "\n")
	if len(c.latest) > 0 {
		s += "\n" + strings.Join(c.latest, "\n")
	}
	return s
}
func (c *camera) record(t time.Time, op uint16, args []uint32, payload, out []byte, e error) {
	tag := fmt.Sprintf("%04X", op)
	if len(args) > 0 && (op == 0x1015 || op == 0x1016) {
		tag = fmt.Sprintf("read %04X", args[0])
		if op == 0x1016 {
			tag = fmt.Sprintf("set %04X", args[0])
			if len(payload) == 2 {
				tag += fmt.Sprintf("=%d", u16(payload))
			} else if len(payload) == 4 {
				tag += fmt.Sprintf("=%d", u32(payload))
			}
		}
	}
	if op == 0x101b && len(args) == 3 {
		tag += fmt.Sprintf(" offset %d · requested %d B", args[1], args[2])
	}
	if op == 0x9803 && len(args) == 2 {
		tag += fmt.Sprintf(" property %04X", args[1])
	}
	if (op == 0x9054 || op == 0x9055 || op == 0x1008 || op == 0x100a) && len(args) == 1 {
		tag += fmt.Sprintf(" object %08X", args[0])
	}
	s := fmt.Sprintf("2001 · %d B", len(out))
	var code rejected
	if errors.As(e, &code) {
		s = fmt.Sprintf("reply %04X", uint16(code))
	} else if e != nil {
		s = "transport failure"
		var timeout interface{ Timeout() bool }
		if errors.As(e, &timeout) && timeout.Timeout() {
			s += " · timed out"
		}
	} else if op == 0x1015 && len(args) > 0 {
		switch args[0] {
		case 0xd244:
			if len(out) == 1 {
				s += fmt.Sprintf(" · %d", out[0])
			}
		case 0xd212:
			if c.battery != nil {
				c.battery.events(out)
			}
			if len(out) > 2 && len(out) < 8 {
				s += fmt.Sprintf(" short event %X", out)
			}
			if len(out) >= 2 && int(u16(out))*6+2 <= len(out) {
				for i := 0; i < min(64, int(u16(out))); i++ {
					p := out[2+6*i:]
					s += fmt.Sprintf(" %04X", u16(p))
					if c.battery != nil {
						switch u16(p) {
						case 0x5001, 0xd242, 0xd36a:
							s += fmt.Sprintf("=0x%08X", u32(p[2:]))
						}
					}
					switch u16(p) {
					case 0xdf00, 0xd222, 0xd244, 0xd620, 0xd220, 0xd400, 0xd401, 0xd52f:
						s += fmt.Sprintf("=%d", u32(p[2:]))
					}
				}
			}
		case 0xd621, 0xd620, 0xdf28, 0xd235:
			if len(out) >= 4 {
				s += fmt.Sprintf(" · %d", u32(out))
			}
		}
	}
	if e == nil && (op == 0x1008 || op == 0x9054) && len(out) >= 18 {
		s += fmt.Sprintf(" · format %04X · object %d B · thumb %d B", u16(out[4:]), u32(out[8:]), u32(out[14:]))
	}
	if e == nil && (op == 0x100a || op == 0x9055) {
		s += fmt.Sprintf(" · JPEG %t", len(out) > 2 && out[0] == 255 && out[1] == 216)
	}
	elapsed := time.Since(t)
	if !c.batteryDeadline.IsZero() && c.timing != nil {
		c.timing.requests = append(c.timing.requests, fmt.Sprintf("  %s → %s · %s", tag, s, preciseMS(elapsed)))
	}
	c.traceLine(fmt.Sprintf("#%d %s → %s · %d ms", c.tx, tag, s, elapsed.Milliseconds()))
}

// Durations use Go's monotonic clock. Milestones include any manual
// approval time and are kept outside the rotating camera request log.
type galleryTiming struct {
	scan, start, ready, list, preview time.Time
	viewer, battery                   time.Duration
	checked                           bool
	disabled                          bool
	recovery                          string
	requests                          []string
}

func preciseMS(d time.Duration) string {
	return fmt.Sprintf("%.3f ms", float64(d)/float64(time.Millisecond))
}
func (g *galleryTiming) report() string {
	var b strings.Builder
	fmt.Fprintln(&b, "Connection timing")
	if !g.scan.IsZero() {
		fmt.Fprintf(&b, "Bluetooth scan to gallery request · %s\n", preciseMS(g.start.Sub(g.scan)))
	}
	if g.checked {
		fmt.Fprintf(&b, "Battery check · %s · %d requests\n", preciseMS(g.battery), len(g.requests))
		for _, s := range g.requests {
			fmt.Fprintln(&b, s)
		}
	} else if g.disabled {
		fmt.Fprintln(&b, "Battery check disabled · 0 requests")
	} else {
		fmt.Fprintln(&b, "Battery check skipped · 0 requests")
	}
	if g.recovery != "" {
		fmt.Fprintln(&b, g.recovery)
	}
	if !g.ready.IsZero() {
		fmt.Fprintf(&b, "Viewer setup · %s\n", preciseMS(g.viewer))
	}
	for _, p := range []struct {
		label string
		t     time.Time
	}{{"gallery ready", g.ready}, {"first photo IDs", g.list}, {"first grid thumbnail received", g.preview}} {
		if !p.t.IsZero() {
			// Keep the Wi-Fi timings independent of user approval delays.
			name := strings.TrimPrefix(p.label, "gallery ")
			fmt.Fprintf(&b, "Gallery request to %s · %s\n", name, preciseMS(p.t.Sub(g.start)))
			if !g.scan.IsZero() {
				fmt.Fprintf(&b, "Bluetooth scan to %s · %s\n", p.label, preciseMS(p.t.Sub(g.scan)))
			}
		}
	}
	return strings.TrimSpace(b.String())
}
