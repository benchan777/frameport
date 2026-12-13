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

// Let the UI show each slow playback command as it happens. Never
// re-negotiate DF28 on Refresh, or repeatedly trigger a full media scan.
func (c *camera) playbackStep() error {
	switch c.opening {
	case 1:
		_, e := c.call(0x9054, nil, currentImage)
		if e != nil && !unavailable(e) {
			return e
		}
		c.hasPlayback = e == nil
		if e == nil || errors.Is(e, rejected(0x2009)) {
			c.opening = 2
			c.stage = "Requesting the current thumbnail"
		} else {
			c.opening = 3
			c.stage = "Reading folders and dates"
		}
	case 2:
		b, e := c.call(0x9055, nil, currentImage)
		if e != nil && !unavailable(e) {
			return e
		}
		if len(b) > 2 && b[0] == 0xff && b[1] == 0xd8 {
			c.cover = b
		}
		c.opening = 3
		c.stage = "Reading folders and dates"
	case 3:
		if err := c.filterInfo(); err != nil {
			return err
		}
		c.opening = 0
		c.stage = "Checking the photo list"
		c.attempts++
		return c.readIndex()
	}
	return nil
}
func (c *camera) scanXE5(clear bool) error {
	if c.opening != 0 {
		return c.playbackStep()
	}
	if c.stalled && !clear {
		return nil
	}
	if _, e := c.query(0x1015, 0xd212); e != nil && !unavailable(e) {
		return e
	}
	c.stage = "Checking the camera’s photo list"
	if clear && len(c.ids) == 0 {
		if _, err := c.retry(0x9051, words(0)); err != nil {
			return err
		}
		c.note(0x9051, "search cleared by user")
		c.direct = 0
		c.pending = false
		c.refused = false
		c.stalled = false
		c.attempts = 0
		if err := c.filterInfo(); err != nil {
			return err
		}
	}
	c.attempts++
	if c.attempts == 2 && len(c.ids) == 0 {
		b, e := c.query(0x9052)
		if e == nil {
			c.describeSearch(b)
		} else if !unavailable(e) {
			return e
		}
	}
	if c.direct == 0 || c.pending || c.attempts%8 == 0 {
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
		return c.nextDirect()
	}
	if len(c.ids) > 0 {
		return nil
	}
	if c.attempts == 5 || c.attempts == 10 {
		if err := c.dates(); err != nil {
			return err
		}
	}
	if !c.refused && c.attempts >= 3 && c.expected == 0 && c.dated == 0 {
		c.direct = 1
		if c.current != 0 && c.current != currentImage && c.current != 0xffffffff {
			c.direct = c.current
			c.traceLine("Checking the current photo ID from D22B")
		} else {
			c.traceLine("No index · checking whether object 1 is addressable")
		}
		return c.nextDirect()
	}
	if c.attempts >= 10 && max(c.expected, c.dated, c.countHint) == 0 {
		c.stalled = true
		c.stage = "No photo IDs returned"
		c.traceLine("Paused · both the index and direct lookup returned no files")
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
		name, _, e := c.properties(id)
		if e != nil {
			return e
		}
		if name == "" {
			b, err := c.call(0x1008, nil, id)
			name, _, e = metadata(b, err)
		}
		if errors.Is(e, rejected(0x2019)) {
			c.pending = true
			c.busyHits++
			c.stage = "Camera busy · checking the photo list"
			if c.busyHits >= 3 {
				c.pending = false
				c.refused = true
				c.direct = 0
				c.traceLine("Stopped direct lookup after three busy replies")
			}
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
		c.busyHits = 0
		if c.propNames[id] == "" {
			c.note(0x1008, fmt.Sprintf("metadata returned for object %d", id))
		}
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
