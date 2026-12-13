package main

import (
	"errors"
	"strings"
)

// Read properties independently, since some cameras can answer a request for
// one property before the full PTP ObjectInfo dataset becomes available.
func (c *camera) property(id, p uint32) ([]byte, error) {
	if c.propOff {
		return nil, nil
	}
	b, e := c.call(0x9803, nil, id, p)
	if e != nil {
		var r rejected
		if errors.As(e, &r) {
			if r == 0x2005 {
				c.propOff = true
				c.note(0x9803, "unsupported")
			}
			if unavailable(e) || r == 0xa801 || r == 0xa802 || r == 0xa80a {
				return nil, nil
			}
		}
	}
	return b, e
}
func (c *camera) properties(id uint32) (string, uint32, error) {
	b, e := c.property(id, 0xdc04)
	if e != nil {
		return "", 0, e
	}
	var size uint32
	if len(b) == 8 && le.Uint64(b) > 1<<30 || len(b) == 4 && u32(b) > 1<<30 {
		size = 0xffffffff
	} else if len(b) == 4 || len(b) == 8 {
		size = u32(b)
	}
	b, e = c.property(id, 0xdc07)
	if e != nil {
		return "", 0, e
	}
	name, tail, ok := takeText(b)
	if !ok || len(tail) != 0 || name == "" || strings.ContainsAny(name, "/\\:") || strings.HasPrefix(name, ".") || len(name) > 200 {
		return "", size, nil
	}
	if c.propNames == nil {
		c.propNames = make(map[uint32]string)
	}
	c.propNames[id] = name
	c.note(0x9803, "filename returned")
	return name, size, nil
}
func (c *camera) previewName(id uint32) (string, error) {
	// An uncached thumbnail needs fresh metadata, even if its name is
	// already known. Keep the two operations under the same camera lock.
	n, _, e := c.info(id)
	if c.xe5() && (unavailable(e) || e == nil && n == "") {
		name, _, err := c.properties(id)
		if err != nil {
			return "", err
		}
		if name != "" {
			return name, nil
		}
	}
	if n == "" && e == nil {
		return "", errors.New("camera returned no filename")
	}
	if c.xe5() && e == nil && n != "" {
		if c.propNames == nil {
			c.propNames = make(map[uint32]string)
		}
		c.propNames[id] = n
	}
	return n, e
}

// D226 is already set to the original transfer mode. Check the size again
// in this mode instead of trusting the gallery's thumbnail metadata.
func (c *camera) originalInfo(id uint32) (string, uint32, bool, error) {
	if !c.xe5() {
		n, s, e := c.info(id)
		return n, s, false, e
	}
	prev := c.propNames[id]
	name, size, e := c.properties(id)
	if e != nil {
		return "", 0, false, e
	}
	restore := false
	if size == 0 {
		c.traceLine("Import size · using original file metadata")
		if e = c.set(0xd227, 1); e == nil {
			restore = true
		} else if !unavailable(e) {
			return "", 0, false, e
		}
	}
	n, s, e := c.info(id)
	if e != nil && !(unavailable(e) && name != "" && size > 0) {
		return "", 0, restore, e
	}
	if name == "" {
		name = n
	}
	if n != "" && name != n || prev != "" && name != prev {
		return "", 0, restore, errors.New("the camera changed the selected file. Reopen the gallery")
	}
	if size == 0 {
		size = s
	}
	if size == 0 || size > 1<<30 {
		return "", 0, restore, errors.New("the camera did not provide a supported original size")
	}
	return name, size, restore, nil
}
