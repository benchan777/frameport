package main

import (
	"fmt"
	"net"
	"reflect"
	"testing"
	"time"
)

func TestXE5Trace(t *testing.T) {
	for _, test := range []string{"events", "current", "empty", "noThumb", "busy", "busyForever", "properties", "alternate", "altNoPreview"} {
		t.Run(test, func(t *testing.T) {
			a, b := net.Pipe()
			defer a.Close()
			c := camera{Conn: a, name: "X-E5", launch: 3}
			if test == "alternate" || test == "altNoPreview" {
				c.launch = 4
			}
			done := make(chan error, 1)
			go func() {
				defer b.Close()
				b.SetDeadline(time.Now().Add(4 * time.Second))
				done <- func() error {
					if _, e := frame(b); e != nil {
						return e
					}
					hello := make([]byte, 82)
					copy(hello, words(82, 2))
					copy(hello[28:], []byte("X\x00-\x00E\x005\x00"))
					b.Write(hello)
					events, sets, capReads, info, thumb, lookups := 0, 0, 0, 0, 0, 0
					viewerModes := 0
					for {
						x, e := frame(b)
						if e != nil {
							return e
						}
						op, tx := u16(x[6:]), u32(x[8:])
						resp := uint16(0x2001)
						var data []byte
						switch op {
						case 0x1002:
						case 0x1003:
							if viewerModes != 1 {
								return fmt.Errorf("expected one playback transition, got %d", viewerModes)
							}
							expectedCaps, expectedThumb := 0, 1
							if c.launch == 4 {
								expectedCaps = 4
							}
							if test == "altNoPreview" || test == "busyForever" || test == "noThumb" {
								expectedThumb = 0
							}
							if capReads != expectedCaps || info != 1 || thumb != expectedThumb {
								return fmt.Errorf("wrong prelude: %d caps, %d info, %d thumbs", capReads, info, thumb)
							}
							if test == "busyForever" && lookups != 0 {
								return fmt.Errorf("retried %d times", lookups)
							}
							if sets != 1 {
								return fmt.Errorf("version sent %d times", sets)
							}
							_, err := b.Write(packet(3, resp, tx, nil))
							return err
						case 0x1016:
							payload, err := frame(b)
							if err != nil {
								return err
							}
							switch u32(x[12:]) {
							case 0xdf01:
								if len(payload) != 14 || u16(payload[12:]) != 20 {
									return fmt.Errorf("unexpected playback mode %x", payload)
								}
								viewerModes++
							case 0xdf28, 0xd226, 0xd227:
							default:
								return fmt.Errorf("unexpected property write %x", x[12:])
							}
							if u32(x[12:]) == 0xdf28 {
								sets++
							}
						case 0x9054:
							info++
							if u32(x[12:]) != currentImage {
								return fmt.Errorf("unexpected preview")
							}
							if test == "altNoPreview" || test == "busyForever" {
								resp = 0x2009
							} else {
								data = make([]byte, 53)
								if test != "noThumb" {
									le.PutUint32(data[14:], 4)
								}
							}
						case 0x9055:
							thumb++
							if test == "altNoPreview" || test == "busyForever" {
								resp = 0x2009
							} else {
								data = []byte{0xff, 0xd8, 0xff, 0xd9}
							}
						case 0x9050:
							data = words(0)
						case 0x9052:
							data = words(0)
						case 0x9053:
							data = make([]byte, 27)
						case 0x1015:
							prop := u32(x[12:])
							data = words(0)
							switch prop {
							case 0xdf24, 0xdf25, 0xdf22, 0xdf21:
								if capReads >= 4 || prop != []uint32{0xdf22, 0xdf25, 0xdf21, 0xdf24}[capReads] {
									return fmt.Errorf("unexpected capability %x", prop)
								}
								capReads++
								data = words(5)
							case 0xd22b:
								if test == "current" || test == "busy" || test == "properties" {
									data = words(57)
								} else if test == "alternate" {
									data = words(35)
								} else if test == "busyForever" {
									return fmt.Errorf("slow D22B query")
								}
							case 0xdf28:
								data = words(3)
							case 0xd244:
								data = []byte{1}
							case 0xd212:
								events++
								data = []byte{0, 0}
								if events == 1 {
									data = []byte{1, 0, 0, 0xdf, 6, 0, 0, 0}
								}
								if events == 4 {
									data = []byte{2, 0, 0, 0xdf, 20, 0, 0, 0, 0x22, 0xd2, 0, 0, 0, 0}
								}
								if events == 6 {
									data = make([]byte, 7)
								}
							case 0xd620, 0xd621:
								if events < 4 {
									return fmt.Errorf("index before mode event")
								}
								if (test == "events" || c.launch == 4) && events >= 7 {
									data = words(2)
									if prop == 0xd621 {
										data = words(2, 35, 42)
									}
								}
							default:
								return fmt.Errorf("unexpected property %X", prop)
							}
						case 0x9803:
							if test == "properties" {
								if u32(x[12:]) != 57 {
									resp = 0x2009
								} else if u32(x[16:]) == 0xdc04 {
									data = words(1000000, 0)
								} else if u32(x[16:]) == 0xdc07 {
									data = append([]byte{6}, []byte("A\x00.\x00J\x00P\x00G\x00\x00\x00")...)
								} else {
									return fmt.Errorf("unexpected property")
								}
							} else {
								resp = 0x2005
							}
						case 0x1008:
							lookups++
							if test == "busy" && lookups < 3 || test == "busyForever" || test == "properties" {
								resp = 0x2019
							} else if (test == "current" || test == "busy") && u32(x[12:]) == 57 {
								data = make([]byte, 53)
								data[52] = 6
								data = append(data, []byte("A\x00.\x00J\x00P\x00G\x00\x00\x00")...)
							} else {
								resp = 0x2009
							}
						default:
							return fmt.Errorf("unexpected operation %X", op)
						}
						if data != nil {
							b.Write(packet(2, op, tx, data))
						}
						b.Write(packet(3, resp, tx, nil))
					}
				}()
			}()
			if err := c.setup(); err != nil {
				t.Fatal(err)
			}
			for i := 1; i < 36; i++ {
				if err := c.scan(false); err != nil {
					t.Fatal(err)
				}
			}
			previous := cam
			defer func() { cam = previous }()
			cam = &c
			if _, err := action(request{Action: "disconnect", Version: version}); err != nil || cam != nil || c.lost {
				t.Fatalf("unclean disconnect · %v · %s", err, c.history())
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			want := map[string][]uint32{"events": {35, 42}, "alternate": {35, 42}, "altNoPreview": {35, 42}, "current": {57}, "busy": {57}, "properties": {57}}[test]
			if test == "busyForever" && (!c.stalled || c.pending || len(c.ids) > 0) {
				t.Fatal("unbounded retry or fake item")
			}
			if test == "properties" && c.propNames[57] != "A.JPG" {
				t.Fatal(c.propNames)
			}
			if !reflect.DeepEqual(c.ids, want) {
				t.Fatal(c.ids)
			}
		})
	}
}
