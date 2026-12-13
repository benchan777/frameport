package main

import (
	"net"
	"reflect"
	"testing"
	"time"
)

func TestGrowingIndex(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	right.SetDeadline(time.Now().Add(4 * time.Second))
	c := &camera{Conn: left}
	go func() {
		scans := 0
		for {
			req, e := frame(right)
			if e != nil {
				return
			}
			op, tx := u16(req[6:]), u32(req[8:])
			b := words(0)
			if op == 0x1015 {
				switch u32(req[12:]) {
				case 0xd620:
					if scans > 0 {
						b = words(3)
					}
				case 0xd621:
					scans++
					switch scans {
					case 2:
						b = words(1, 50)
					case 3:
						b = words(2, 100, 50)
					case 4:
						b = words(4, 100, 50, 60, 60)
					}
				}
			}
			right.Write(packet(2, op, tx, b))
			right.Write(packet(3, 0x2001, tx, nil))
		}
	}()
	for i, want := range [][]uint32{nil, {50}, {50, 100}, {50, 100, 60}} {
		if e := c.scan(false); e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(c.ids, want) {
			t.Fatalf("scan %d got %v", i, c.ids)
		}
	}
}
