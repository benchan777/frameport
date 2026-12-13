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
		meta, e := c.call(0x9054, nil, currentImage)
		if e != nil && !unavailable(e) {
			return e
		}
		c.hasPlayback = e == nil
		// XApp checks ImageInformation.dataSizeThumbnail before 9055.
		// The PTP ObjectInfo thumbnail byte count is a u32 at byte 14.
		if e == nil && len(meta) >= 18 && u32(meta[14:]) > 0 && u32(meta[14:]) < 1<<31 {
			c.opening = 2
			c.stage = "Requesting the current thumbnail"
		} else {
			c.traceLine("No playback thumbnail advertised · skipping 9055")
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
	if !c.refused && c.attempts >= 3 && c.expected == 0 && c.dated == 0 && c.current != 0 && c.current != currentImage && c.current != 0xffffffff {
		// D22B is camera supplied. No object number can be inferred from an empty D621.
		c.direct = c.current
		c.traceLine("Verifying the current photo ID from D22B")
		return c.nextDirect()
	}
	if c.attempts >= 10 && max(c.expected, c.dated, c.countHint) == 0 {
		c.stalled = true
		c.stage = "No photo IDs returned"
		c.traceLine("Paused · no camera-provided IDs. No assumed photo numbers.")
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

// This fallback only verifies the single ID supplied by D22B. Never
// extrapolate a second handle or replace a list with guessed handles.
func (c *camera) nextDirect() error {
	id := c.direct
	if id == 0 || id != c.current || id == currentImage || id == 0xffffffff {
		c.direct = 0
		c.pending = false
		return nil
	}
	b, e := c.call(0x1008, nil, id)
	n, _, e := metadata(b, e)
	if errors.Is(e, rejected(0x2019)) {
		c.busyHits++
		c.note(0x1008, fmt.Sprintf("2019 · current image busy (%d checks)", c.busyHits))
		if c.busyHits < 3 {
			c.pending = true
			return nil
		}
	}
	c.pending = false
	c.refused = true
	c.direct = 0
	if e != nil && !unavailable(e) {
		return e
	}
	if n == "" {
		n, _, e = c.properties(id)
		if e != nil {
			return e
		}
	}
	if n != "" {
		c.merge([]uint32{id})
	}
	return nil
}
