package main

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestComparison(t *testing.T) {
	h := make([]byte, 24)
	le.PutUint32(h, 0xa1b2c3d4)
	le.PutUint32(h[20:], 101)
	seq := uint32(50)
	packetIP := func(payload []byte, reply bool, retry bool) {
		b := make([]byte, 40)
		b[0] = 0x45
		b[9] = 6
		copy(b[16:], []byte{192, 168, 0, 1})
		be := binary.BigEndian
		be.PutUint16(b[2:], uint16(len(payload)+40))
		be.PutUint16(b[20:], 35544)
		be.PutUint16(b[22:], 55740)
		if reply {
			be.PutUint16(b[22:], 35544)
		}
		b[32] = 0x50
		be.PutUint32(b[24:], seq)
		h = append(h, words(0, 0, uint32(len(payload)+40), uint32(len(payload)+40))...)
		h = append(h, b...)
		h = append(h, payload...)
		if !reply && !retry {
			seq += uint32(len(payload))
		}
	}
	hello := make([]byte, 82)
	copy(hello, words(82, 1))
	copy(hello[28:], "PRIVATE CLIENT")
	a := packet(1, 0x1016, 1, words(0xdf01))
	packetIP(append(hello, a[:5]...), false, true)
	packetIP(append(hello, a[:5]...), false, false)
	packetIP(append(a[5:], packet(2, 0x1016, 1, []byte{20, 0})...), false, false)
	packetIP(packet(2, 0x100a, 1, []byte("SECRET NAME")), true, false)
	packetIP(packet(1, 0x1015, 2, words(0xd621)), false, false)
	packetIP(packet(1, 0x1008, 3, words(0x12345678)), false, false)
	x, err := summarizeRequests(bytes.NewReader(h))
	if err != nil || !strings.HasSuffix(x, "01  1016 DF01 = 20\n02  1015 D621\n03  1008") {
		t.Fatal(x, err)
	}
	for _, s := range []string{"PRIVATE", "SECRET", "12345678", "192.168."} {
		if strings.Contains(x, s) {
			t.Fatal(x)
		}
	}
	if _, err := summarizeRequests(bytes.NewReader(h[:27])); err == nil {
		t.Fatal("ignored truncation")
	}
}
