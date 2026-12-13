package main

import (
	"errors"
	"fmt"
)

// ImportImageConstantsKt: JPEG=1, HEIF=2, RAW=16. The descriptor is
// a DevicePropDesc with two UInt16 defaults and a range form.
func stillFormats(b []byte) uint16 {
	if len(b) < 4 || u32(b) > 128 {
		return 0
	}
	n := int(u32(b))
	b = b[4:]
	for i := 0; i < n; i++ {
		if len(b) < 8 || u32(b) < 8 || int(u32(b)) > len(b) {
			return 0
		}
		r := b[4:u32(b)]
		b = b[u32(b):]
		if u16(r) == 0xd604 && u16(r[2:]) == 4 && len(r) >= 16 && r[9] == 1 {
			return u16(r[12:]) & 0x13
		}
	}
	return 0
}
func (c *camera) scanXE5(clear bool) error {
	if c.checks > 1 {
		if _, e := c.query(0x1015, 0xd212); e != nil && !unavailable(e) {
			return e
		}
	}
	c.stage = "Waiting for the camera index"
	if clear && len(c.ids) == 0 {
		if _, err := c.retry(0x9051, words(0)); err != nil {
			return err
		}
		c.note(0x9051, "search cleared by user")
		c.direct = 0
		c.pending = false
		c.refused = false
		if err := c.filterInfo(); err != nil {
			return err
		}
	}
	if c.checks == 3 && len(c.ids) == 0 {
		b, e := c.query(0x9052)
		if e == nil {
			c.describeSearch(b)
		} else if !unavailable(e) {
			return e
		}
	}
	// Check for the authoritative list even after a busy metadata response.
	// A busy response does not invalidate the current object number.
	if c.direct == 0 || c.pending || c.checks%8 == 0 {
		before := len(c.ids)
		if err := c.readIndex(); err != nil {
			return err
		}
		if len(c.ids) > before {
			c.direct = 0
			c.pending = false
			return nil
		}
	}
	if c.direct != 0 {
		if c.pending && c.checks%8 == 0 {
			if e := c.dates(); e != nil {
				return e
			}
		}
		return c.nextDirect()
	}
	if len(c.ids) > 0 {
		return nil
	}
	if c.checks%8 == 0 {
		if err := c.dates(); err != nil {
			return err
		}
	}
	if !c.refused && c.checks >= 4 && c.expected == 0 && c.dated == 0 {
		c.traceLine("No index yet · checking object metadata")
		c.direct = 1
		if c.current != 0 && c.current != currentImage && c.current != 0xffffffff {
			c.direct = c.current
			c.traceLine("Using the current photo ID from D22B")
		}
		return c.nextDirect()
	}
	return nil
}
func (c *camera) dates() error {
	b, e := c.query(0x9053, 0, 30000)
	if e == nil {
		c.searchInfo(0x9053, b)
	} else if !unavailable(e) {
		return e
	}
	return nil
}

// Older Fuji galleries use one-based object numbers. Validate metadata
// before displaying each entry. Stop at the first missing object.
func (c *camera) nextDirect() error {
	for i := 0; i < 4 && c.direct != 0; i++ {
		id := c.direct
		b, err := c.call(0x1008, nil, id)
		name, _, e := metadata(b, err)
		if errors.Is(e, rejected(0x2019)) {
			c.pending = true
			c.busyHits++
			c.stage = fmt.Sprintf("Camera busy · retrying photo %d", id)
			c.note(0x1008, fmt.Sprintf("2019 · camera busy on object %d (%d checks)", id, c.busyHits))
			return nil
		}
		c.pending = false
		if e != nil || name == "" {
			c.refused = true
			c.direct = 0
			if e != nil && !unavailable(e) {
				return e
			}
			return nil
		}
		c.note(0x1008, fmt.Sprintf("metadata returned for object %d", id))
		c.merge([]uint32{id})
		if id == c.current && id != 1 {
			c.direct = 0
			return nil
		}
		c.direct++
		if id >= 500000 || c.countHint != 0 && id >= c.countHint {
			c.direct = 0
		}
		if id == 1 {
			return nil
		}
	}
	return nil
}
