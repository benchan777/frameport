package main

import (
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
	if len(c.ids) > 0 && c.direct != 0 {
		return c.nextDirect()
	}
	c.stage = "Waiting for the camera index"
	if clear {
		c.recovered = true
		if _, e := c.retry(0x9051, words(0)); e != nil {
			return e
		}
		c.applied = false
		c.note(0x9051, "search cleared by user")
		if err := c.filterInfo(); err != nil {
			return err
		}
	}
	if len(c.ids) == 0 && c.checks == 3 {
		b, e := c.query(0x9052)
		if e == nil {
			c.describeSearch(b)
		} else if !unavailable(e) {
			return e
		}
	}
	if err := c.readIndex(); err != nil || len(c.ids) > 0 {
		return err
	}
	if c.expected > 0 || c.dated > 0 {
		c.stage = "Waiting for the camera’s photo IDs"
		return nil
	}
	if !c.recovered && c.checks >= 7 && c.formatMask != 0 {
		c.recovered = true
		c.stage = "Checking JPEG, HEIF and RAW formats"
		c.traceLine(fmt.Sprintf("Searching supported photo formats · D604=%04X", c.formatMask))
		payload := le.AppendUint16(le.AppendUint16(words(1, 8), 0xd604), c.formatMask)
		if _, e := c.retry(0x9051, payload); e != nil {
			if unavailable(e) {
				return nil
			}
			return e
		}
		c.applied = true
		c.note(0x9051, fmt.Sprintf("photo formats %04X", c.formatMask))
		if err := c.dates(); err != nil {
			return err
		}
		return c.readIndex()
	}
	if c.applied && c.checks >= 12 {
		if _, e := c.retry(0x9051, words(0)); e != nil {
			return e
		}
		c.applied = false
		c.note(0x9051, "temporary photo search ended")
		if err := c.filterInfo(); err != nil {
			return err
		}
		return c.readIndex()
	}
	if c.checks == 14 || c.countHint > 0 && c.checks == 4 {
		c.traceLine("Checking Fuji sequential object numbering")
		c.direct = 1
		return c.nextDirect()
	}
	if c.checks%6 == 0 {
		return c.dates()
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
		name, _, e := c.info(id)
		if e != nil || name == "" {
			c.direct = 0
			if e != nil && !unavailable(e) {
				return e
			}
			return nil
		}
		c.merge([]uint32{id})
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
