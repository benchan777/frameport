package main

import (
	"errors"
	"fmt"
	"strings"
)

// Only numeric status, lengths and counts go into the on-screen diagnostics.
type scanState struct {
	checks   int
	seen     map[uint32]bool
	details  map[uint32]string
	expected uint32
}

func (c *camera) note(k uint32, s string) {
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
			if prop == 0xd222 || prop == 0xdf00 {
				c.note(prop, fmt.Sprint(u32(p[2:])))
			}
		}
		return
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
	lines := []string{fmt.Sprintf("Frameport 0.5 · %s · check %d", c.name, c.checks)}
	for _, k := range []uint32{0xdf00, 0xd222, 0x9054, 0x9055, 0x9050, 0xd22b, 0x9053, 0xd620, 0xd621, 0x9052, 0x9051, 0x1007} {
		if s, ok := c.details[k]; ok {
			lines = append(lines, fmt.Sprintf("%04X  %s", k, s))
		}
	}
	return map[string]any{"name": c.name, "count": len(c.ids), "version": version, "expected": c.expected, "details": strings.Join(lines, "\n")}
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
	if clear {
		// Empty XApp search criteria. Only requested via the clear-filter button.
		_, err := c.call(0x9051, words(0))
		if err != nil {
			return err
		}
		c.note(0x9051, "search cleared")
	}
	if c.checks > 1 {
		_, e := c.query(0x1015, 0xd212)
		if e != nil && !unavailable(e) {
			return e
		}
		if len(c.ids) == 0 && c.checks == 3 {
			_, e = c.query(0x9052)
			if e != nil && !unavailable(e) {
				return e
			}
		}
		if clear || len(c.ids) == 0 && (c.checks == 2 || c.checks%6 == 0) {
			if e = c.filterInfo(); e != nil {
				return e
			}
		}
	}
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
