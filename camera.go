package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
	"unicode/utf16"
)

var le = binary.LittleEndian
var u32 = le.Uint32
var u16 = le.Uint16

type camera struct {
	net.Conn
	tx   uint32
	name string
	ids  []uint32
}

func words(xs ...uint32) (b []byte) {
	for _, x := range xs {
		b = le.AppendUint32(b, x)
	}
	return
}
func wide(b []byte) string {
	var s []uint16
	for len(b) >= 2 && u16(b) != 0 {
		s = append(s, u16(b))
		b = b[2:]
	}
	return string(utf16.Decode(s))
}
func frame(r io.Reader) ([]byte, error) {
	var h [4]byte
	if _, e := io.ReadFull(r, h[:]); e != nil {
		return nil, e
	}
	n := u32(h[:])
	if n < 12 || n > 16<<20 {
		return nil, errors.New("invalid frame length")
	}
	b := make([]byte, n)
	copy(b, h[:])
	_, e := io.ReadFull(r, b[4:])
	return b, e
}
func packet(kind, code uint16, tx uint32, b []byte) []byte {
	return append(words(uint32(len(b)+12), uint32(code)<<16|uint32(kind), tx), b...)
}

type rejected uint16

func (e rejected) Error() string { return fmt.Sprintf("camera response %04X", uint16(e)) }
func (c *camera) call(code uint16, data []byte, args ...uint32) (out []byte, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("operation %04X %X: %w", code, args, err)
		}
	}()
	c.SetDeadline(time.Now().Add(25 * time.Second))
	c.tx++
	if _, err = c.Write(packet(1, code, c.tx, words(args...))); err != nil {
		return
	}
	if data != nil {
		if _, err = c.Write(packet(2, code, c.tx, data)); err != nil {
			return
		}
	}
	for {
		b, e := frame(c)
		if e != nil {
			return nil, e
		}
		if u32(b[8:]) != c.tx {
			return nil, errors.New("transaction out of sequence")
		}
		k, v := u16(b[4:]), u16(b[6:])
		if k == 2 && v == code && out == nil {
			out = b[12:]
			continue
		}
		if k != 3 {
			return nil, errors.New("invalid PTP response")
		}
		if v != 0x2001 {
			return nil, rejected(v)
		}
		return out, nil
	}
}
func (c *camera) get(p uint32) ([]byte, error) { return c.call(0x1015, nil, p) }
func (c *camera) set(p uint32, val uint16) error {
	_, e := c.call(0x1016, le.AppendUint16(nil, val), p)
	return e
}
func (c *camera) setup() error {
	c.SetDeadline(time.Now().Add(15 * time.Second))
	hello := make([]byte, 82)
	copy(hello, words(82, 1, 0x8f53e4f2, 0x5d48a5ad, 0xb7fb287, 0xd0ded5d3, 0))
	for i, v := range "Frameport" {
		hello[28+i*2] = byte(v)
	}
	if _, e := c.Write(hello); e != nil {
		return e
	}
	b, e := frame(c)
	if e != nil {
		return e
	}
	if len(b) < 30 || u32(b[4:]) != 2 {
		return errors.New("connection declined. Start pairing again on the camera")
	}
	c.name = wide(b[28:])
	time.Sleep(100 * time.Millisecond)
	if _, e = c.call(0x1002, nil, 1); e != nil {
		return e
	}
	for i := 0; ; i++ {
		b, e = c.get(0xd212)
		if e != nil {
			return e
		}
		if len(b) < 2 || int(u16(b))*6+2 > len(b) {
			return errors.New("invalid event list")
		}
		ready := false
		for j := 0; j < int(u16(b)); j++ {
			p := b[2+j*6:]
			if u16(p) == 0xdf00 && u32(p[2:]) > 0 {
				ready = true
			}
		}
		if ready {
			break
		}
		if i >= 200 {
			return errors.New("camera approval timed out")
		}
		time.Sleep(200 * time.Millisecond)
	}
	var reject rejected
	for _, p := range []uint32{0xdf25, 0xdf24} {
		if _, e = c.get(p); e != nil && !errors.As(e, &reject) {
			return e
		}
	}
	if e = c.set(0xdf01, 20); e != nil {
		return e
	}
	if _, e = c.get(0xd212); e != nil {
		return e
	}
	b, e = c.get(0xdf28)
	if e != nil {
		return e
	}
	if len(b) != 4 {
		return errors.New("unknown gallery version")
	}
	if _, e = c.call(0x1016, b, 0xdf28); e != nil {
		return e
	}
	for _, p := range []uint32{0xd226, 0xd227} {
		if e = c.set(p, 0); e != nil {
			return e
		}
	}
	if _, e = c.get(0xd244); e != nil && !errors.As(e, &reject) {
		return e
	}
	if _, e = c.call(0x9054, nil, 0x10000001); e != nil {
		if errors.Is(e, rejected(0x2009)) {
			return errors.New("no preview object. Check the SD card for photos")
		}
		return e
	}
	if _, e = c.call(0x9055, nil, 0x10000001); e != nil {
		return e
	}
	if _, e = c.call(0x9050, nil); e != nil {
		return e
	}
	if _, e = c.get(0xd22b); e != nil {
		return e
	}
	if _, e = c.call(0x9053, nil, 0, 30000); e != nil {
		return e
	}
	if _, e = c.get(0xd620); e != nil {
		return e
	}
	b, e = c.get(0xd621)
	if e != nil {
		return e
	}
	if len(b) < 4 || u32(b) > 500000 || int(u32(b))*4+4 > len(b) {
		return errors.New("bad gallery index")
	}
	for i := 0; i < int(u32(b)); i++ {
		c.ids = append(c.ids, u32(b[4+i*4:]))
	}
	return nil
}
func (c *camera) info(id uint32) (string, uint32, error) {
	b, e := c.call(0x1008, nil, id)
	if e != nil {
		return "", 0, e
	}
	if len(b) < 53 || 53+2*int(b[52]) > len(b) {
		return "", 0, errors.New("invalid image metadata")
	}
	name := wide(b[53 : 53+2*int(b[52])])
	if strings.ContainsAny(name, "/\\:") || strings.HasPrefix(name, ".") || len(name) > 200 {
		return "", 0, errors.New("invalid filename")
	}
	return name, u32(b[8:]), nil
}
func (c *camera) download(w io.Writer, id, size uint32) error {
	for pos := uint32(0); pos < size; {
		n := min(size-pos, 1<<20)
		b, e := c.call(0x101b, nil, id, pos, n)
		if e != nil {
			return e
		}
		if len(b) == 0 || len(b) > int(n) {
			return errors.New("unexpected image length")
		}
		if _, e = w.Write(b); e != nil {
			return e
		}
		pos += uint32(len(b))
	}
	return nil
}
