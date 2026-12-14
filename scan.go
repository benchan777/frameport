package main

import (
	"errors"
	"fmt"
	"strings"
)

// Only numeric status, lengths and counts go into the on-screen diagnostics.
type scanState struct {
	checks  int
	current uint32
	cover   []byte
	timeline
	search      []byte
	dated       uint32
	recovered   bool
	lost        bool
	formatMask  uint16
	opening     int
	hasPlayback bool
	stalled     bool
	attempts    int
	propNames   map[uint32]string
	propOff     bool
	stage       string
	direct      uint32
	countHint   uint32
	pending     bool
	busyHits    int
	refused     bool
	seen        map[uint32]bool
	details     map[uint32]string
	expected    uint32
}

func (c *camera) xe5() bool { return strings.Contains(strings.ToUpper(c.name), "X-E5") }
func (c *camera) note(k uint32, s string) {
	// Viewer setup uses DF00 even without a diagnostic log.
	if diagnosticsOff.Load() && k != 0xdf00 {
		return
	}
	if c.details == nil {
		c.details = make(map[uint32]string)
	}
	c.details[k] = s
}
func (c *camera) observe(k uint32, b []byte, err error) {
	var code rejected
	if errors.As(err, &code) {
		c.note(k, fmt.Sprintf("reply %04X", uint16(code)))
		return
	}
	if err != nil {
		c.note(k, "transport error")
		return
	}
	switch k {
	case 0xd212:
		if len(b) < 2 || 2+6*int(u16(b)) > len(b) {
			return
		}
		for i := 0; i < int(u16(b)); i++ {
			p := b[2+i*6:]
			prop := uint32(u16(p))
			if prop == 0xd222 {
				c.countHint = u32(p[2:])
			}
			if prop == 0xd222 || prop == 0xdf00 || prop == 0xd400 || prop == 0xd401 || prop == 0xd52f || prop == 0xd220 {
				c.note(prop, fmt.Sprint(u32(p[2:])))
			}
		}
		return
	case 0xdf28, 0xd244, 0xd235:
		if len(b) == 1 {
			c.note(k, fmt.Sprint(b[0]))
			return
		}
		if len(b) == 2 {
			c.note(k, fmt.Sprint(u16(b)))
			return
		}
		if len(b) == 4 {
			c.note(k, fmt.Sprint(u32(b)))
			return
		}
	case 0xd620, 0xd621, 0x9053, 0x9052, 0x1007:
		if len(b) >= 4 {
			c.note(k, fmt.Sprintf("%d (%d B)", u32(b), len(b)))
			return
		}
	case 0xd22b:
		if len(b) == 4 {
			c.note(k, fmt.Sprintf("%08X", u32(b)))
			return
		}
	}
	c.note(k, fmt.Sprintf("%d B", len(b)))
}

func (c *camera) summary() map[string]any {
	var details string
	var cover []byte
	if len(c.ids) == 0 && len(c.cover) < 2<<20 {
		cover = c.cover
	}
	if !diagnosticsOff.Load() {
		lines := []string{fmt.Sprintf("Frameport "+appVersion+" · %s · check %d", c.name, c.checks), fmt.Sprintf("Wi-Fi launch %d · %d gallery items", c.launch, len(c.ids))}
		if c.savedCount+c.failedCount > 0 {
			lines = append(lines, fmt.Sprintf("Imports · %d saved · %d B · %d failed", c.savedCount, c.savedBytes, c.failedCount))
		}
		for _, k := range []uint32{0xdf00, 0xdf28, 0xd244, 0xd235, 0xd400, 0xd401, 0xd52f, 0xd220, 0xd222, 0x9054, 0x9055, 0x9050, 0xd22b, 0x9053, 0xd620, 0xd621, 0x9052, 0x9051, 0x9803, 0x1008, 0x1007} {
			if s, ok := c.details[k]; ok {
				lines = append(lines, fmt.Sprintf("%04X  %s", k, s))
			}
		}
		if c.lastTransfer != "" {
			lines = append(lines, "", c.lastTransfer)
		}
		if c.lost {
			lines = append(lines, "Connection lost")
		}
		if c.timing != nil {
			lines = append(lines, "", c.timing.report())
		}
		details = strings.Join(lines, "\n") + "\n\nCamera requests · first 70 and latest 180\n" + c.history()
	}
	return map[string]any{"dates": c.dateIndex(), "raw": c.raw, "launch": c.launch, "opening": c.opening, "stalled": c.stalled, "stage": c.stage, "waiting": c.pending, "direct": c.direct != 0 && !c.pending, "cover": cover, "name": c.name, "count": len(c.ids), "version": version, "expected": max(c.expected, c.dated), "details": details}
}

// Keep existing indices stable when the camera prepends newer files.
func (c *camera) merge(ids []uint32) {
	if c.seen == nil {
		c.seen = make(map[uint32]bool)
	}
	for _, id := range ids {
		if id == 0 || id == 0xffffffff || c.seen[id] {
			continue
		}
		c.seen[id] = true
		c.ids = append(c.ids, id)
	}
}
func (c *camera) scan(clear bool) error {
	c.checks++
	if c.lost {
		return errors.New("connection lost · disconnect and reopen the gallery")
	}
	if c.xe5() {
		return c.scanXE5(clear)
	}
	if clear {
		c.recovered = true
		if _, err := c.retry(0x9051, words(0)); err != nil {
			return err
		}
		c.note(0x9051, "search cleared by user")
		if e := c.initializeList(); e != nil {
			return e
		}
	} else if c.checks > 1 {
		_, e := c.query(0x1015, 0xd212)
		if e != nil && !unavailable(e) {
			return e
		}
		if len(c.ids) == 0 && c.checks == 3 {
			criteria, e := c.query(0x9052)
			if e == nil {
				c.describeSearch(criteria)
			}
			if e != nil && !unavailable(e) {
				return e
			}
		}
		if len(c.ids) == 0 && (c.checks == 2 || c.checks%6 == 0) {
			if e = c.initializeList(); e != nil {
				return e
			}
		}
	}
	return c.readIndex()
}
func (c *camera) readIndex() error {
	count, e := c.query(0x1015, 0xd620)
	if e != nil && !unavailable(e) {
		return fmt.Errorf("gallery count · %w", e)
	}
	known := e == nil && len(count) == 4
	if known && u32(count) <= 500000 {
		c.expected = u32(count)
	}
	b, err := c.query(0x1015, 0xd621)
	if err == nil {
		ids, parseErr := decodeHandles(b)
		if parseErr != nil {
			return fmt.Errorf("D621 · %w", parseErr)
		}
		c.merge(ids)
		if len(c.ids) > 0 {
			return nil
		}
	} else if !unavailable(err) {
		return fmt.Errorf("gallery index · %w", err)
	}
	if len(c.ids) > 0 {
		return nil
	}
	if c.xe5() {
		return nil
	}
	// Do not settle on an empty index. Try a separate list even when the
	// initial count is zero, but avoid repeatedly requesting unsupported ops.
	if c.checks != 4 && c.checks != 15 && !(c.checks == 1 && (c.expected > 0 || (!known && err != nil))) {
		return nil
	}
	b, e = c.query(0x1007, 0xffffffff, 0, 0)
	if e != nil {
		if unavailable(e) {
			return nil
		}
		return fmt.Errorf("alternate list · %w", e)
	}
	ids, e := decodeHandles(b)
	if e != nil {
		return fmt.Errorf("alternate list · %w", e)
	}
	c.merge(ids)
	return nil
}
