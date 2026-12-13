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
	return c.retry(op, nil, args...)
}
func (c *camera) retry(op uint16, payload []byte, args ...uint32) ([]byte, error) {
	var data []byte
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		data, err = c.call(op, payload, args...)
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
	if err := c.initializeList(); err != nil {
		return err
	}
	return c.scan(false)
}
func (c *camera) initializeList() error {
	if c.xe5() && (c.launch != 4 || c.previewTried) {
		return c.filterInfo()
	}
	c.previewTried = true
	c.current = 0
	c.cover = nil
	_, e := c.query(0x9054, currentImage)
	if e == nil {
		c.cover, e = c.query(0x9055, currentImage)
	}
	if e != nil && !unavailable(e) {
		return fmt.Errorf("current image · %w", e)
	}
	return c.filterInfo()
}
func (c *camera) filterInfo() error {
	// Some models require these queries before D621. Others reject them if
	// no image is selected. Do not depend on the preview or date cache.
	for _, q := range []struct {
		op   uint16
		args []uint32
	}{
		{0x9050, nil}, {0x1015, []uint32{0xd22b}}, {0x9053, []uint32{0, 30000}},
	} {
		if c.xe5() && q.op == 0x1015 && (len(c.cover) == 0 || c.checks > 0) {
			continue
		}
		b, err := c.query(q.op, q.args...)
		if err == nil {
			c.searchInfo(q.op, b)
		}
		if q.op == 0x1015 && len(b) == 4 {
			c.current = u32(b)
		}
		if err != nil && !unavailable(err) {
			return fmt.Errorf("gallery filters · %w", err)
		}
	}
	return nil
}
