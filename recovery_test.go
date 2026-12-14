package main

import (
	"bytes"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestDarwinRecovery(t *testing.T) {
	var s pauseSample
	b := make([]byte, 104)
	s.decodeTCP(b[:103])
	if s.tcp {
		t.Fatal("short info")
	}
	le.PutUint32(b[8:], 0x83)
	le.PutUint32(b[12:], 201)
	le.PutUint32(b[36:], 2000000)
	le.PutUint32(b[44:], 24)
	le.PutUint64(b[72:], 709)
	le.PutUint64(b[80:], 111)
	le.PutUint64(b[88:], 88888)
	le.PutUint64(b[96:], 1448)
	s.decodeTCP(b)
	if !s.tcp || s.flags != 3 || s.rto != 201 || s.window != 2000000 || s.rtt != 24 || s.retrans != 709 || s.packets != 111 || s.rx != 88888 || s.disorder != 1448 {
		t.Fatal(s)
	}
	start := time.Now()
	p := pauseProbe{rates: rateHistory{origin: start, prev: start, total: 5_000_000}}
	p.rates.add(pauseSample{at: start, tcp: true, retrans: 100}, 0)
	s.at = start.Add(500 * time.Millisecond)
	p.rates.add(s, 2_000_000)
	s.at = start.Add(time.Second)
	s.flags = 0
	p.rates.add(s, 4_000_000)
	s.at = start.Add(2 * time.Second)
	p.rates.add(s, 4_000_000)
	s.at = start.Add(2200 * time.Millisecond)
	p.rates.add(s, 4_950_000)
	got := p.finish(start.Add(2250*time.Millisecond), 5_000_000)
	for _, match := range []string{"(80.0%) · 4.00 MB/s", "recovery true", "reordering true", "RX out of order +1448 B", "Mac TX retransmitted +609 B", "0.00 MB/s", "(100.0%) · 4.00 MB/s", "TCP coverage 200 ms"} {
		if !strings.Contains(got, match) {
			t.Fatal(match, got)
		}
	}
	p.rates.add(pauseSample{at: start.Add(4 * time.Second)}, 5_000_000)
	if len(p.rates.lines) != 3 {
		t.Fatal("late sample")
	}
	w := recoveryWindow{}
	w.add(s)
	w.add(pauseSample{tcp: true, at: s.at.Add(time.Second)})
	if !strings.Contains(w.summary(), "deltas unavailable") {
		t.Fatal(w.summary())
	}
}
func TestOriginalRequestLimits(t *testing.T) {
	for _, small := range []bool{true, false} {
		if photoLimit(0, small) != 1<<20 || photoLimit(333, small) != 333 {
			t.Fatal("camera limit ignored")
		}
	}
	const size = 13_000_017
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i % 251)
	}
	for _, tc := range []struct {
		small    bool
		requests []uint32
	}{
		{true, []uint32{4000000, 4000000, 4000000, 1000017}},
		{false, []uint32{12582880, 417137}},
	} {
		t.Run(fmt.Sprint(tc.small), func(t *testing.T) {
			left, right := net.Pipe()
			defer left.Close()
			right.SetDeadline(time.Now().Add(10 * time.Second))
			done := make(chan error, 1)
			go func() {
				defer right.Close()
				done <- func() error {
					var offset uint32
					for i := 0; i <= len(tc.requests); i++ {
						q, e := frame(right)
						if e != nil {
							return e
						}
						op, tx := u16(q[6:]), u32(q[8:])
						payload := words(12582880)
						if i == 0 {
							if op != 0x1015 || u32(q[12:]) != 0xd235 {
								return fmt.Errorf("wrong capability request")
							}
						} else {
							want := tc.requests[i-1]
							if op != 0x101b || u32(q[12:]) != 7 || u32(q[16:]) != offset || u32(q[20:]) != want {
								return fmt.Errorf("unexpected request %x", q)
							}
							payload = data[offset : offset+want]
							offset += want
						}
						if _, e = right.Write(packet(2, op, tx, payload)); e != nil {
							return e
						}
						if _, e = right.Write(packet(3, 0x2001, tx, nil)); e != nil {
							return e
						}
					}
					return nil
				}()
			}()
			c := camera{Conn: left, name: "X-E5"}
			var dst bytes.Buffer
			err := c.downloadOriginal(&dst, 7, size, tc.small)
			if e := <-done; e != nil {
				t.Fatal(e)
			}
			if err != nil || !bytes.Equal(dst.Bytes(), data) {
				t.Fatalf("mismatch %d %v", dst.Len(), err)
			}
		})
	}
}
