package main

import (
	"errors"
	"fmt"
	"time"
)

// CurrentImageHandle in XApp. It refers to the image in playback and is
// independent of the list returned for the gallery.
const currentImage uint32 = 0x10000001

// Only skip camera-level rejections for optional metadata. A transport or
// framing error makes further transactions on this connection unsafe.
func unavailable(err error) bool {
	var code rejected
	if !errors.As(err, &code) {
		return false
	}
	switch code {
	case 0x2002, 0x2005, 0x2006, 0x2009, 0x200a, 0x2019, 0x201d:
		return true
	}
	return false
}
func (c *camera) query(op uint16, args ...uint32) ([]byte, error) {
	var data []byte
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		data, err = c.call(op, nil, args...)
		if !errors.Is(err, rejected(0x2019)) || attempt == 2 {
			break
		}
		time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
	}
	return data, err
}

func decodeHandles(b []byte) ([]uint32, error) {
	if len(b) < 4 || u32(b) > 500000 || int(u32(b))*4+4 > len(b) {
		return nil, errors.New("incomplete gallery index")
	}
	ids := make([]uint32, int(u32(b)))
	for i := range ids {
		ids[i] = u32(b[4+4*i:])
	}
	return ids, nil
}

func (c *camera) gallery() error {
	_, e := c.query(0x9054, currentImage)
	if e == nil {
		_, e = c.query(0x9055, currentImage)
	}
	if e != nil && !unavailable(e) {
		return fmt.Errorf("current image · %w", e)
	}
	// Some models require these queries before D621. Others reject them if
	// no image is selected. Do not depend on the preview or date cache.
	for _, q := range []struct {
		op   uint16
		args []uint32
	}{
		{0x9050, nil}, {0x1015, []uint32{0xd22b}}, {0x9053, []uint32{0, 30000}},
	} {
		if _, err := c.query(q.op, q.args...); err != nil && !unavailable(err) {
			return fmt.Errorf("gallery filters · %w", err)
		}
	}
	count, err := c.query(0x1015, 0xd620)
	if err != nil && !unavailable(err) {
		return fmt.Errorf("gallery count · %w", err)
	}
	known := err == nil && len(count) == 4
	b, err := c.query(0x1015, 0xd621)
	if err == nil {
		ids, parseErr := decodeHandles(b)
		if parseErr != nil {
			return fmt.Errorf("D621 · %w", parseErr)
		}
		if len(ids) > 0 || !known || u32(count) == 0 {
			c.ids = ids
			return nil
		}
		err = fmt.Errorf("D620 reported %d items but D621 returned none", u32(count))
	} else if !unavailable(err) {
		return fmt.Errorf("gallery index · %w", err)
	} else if known && u32(count) == 0 && errors.Is(err, rejected(0x2009)) {
		c.ids = nil
		return nil
	}
	// Read-only standard PTP GetObjectHandles, all stores and all formats.
	// Never guess sequential IDs from an object count.
	b, fallback := c.query(0x1007, 0xffffffff, 0, 0)
	if fallback != nil {
		return fmt.Errorf("gallery index · %v · alternate list · %w", err, fallback)
	}
	ids, fallback := decodeHandles(b)
	if fallback != nil {
		return fmt.Errorf("alternate list · %w", fallback)
	}
	if len(ids) == 0 && known && u32(count) > 0 {
		return fmt.Errorf("gallery index · %w", err)
	}
	c.ids = ids
	return nil
}
