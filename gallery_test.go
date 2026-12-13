package main

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"
)

// Emulate the X-E5 response to the preview request, then independently
// serve metadata and a small file through a real framed PTP stream.
func TestGalleryWithoutPreview(t *testing.T) {
	for _, mode := range []string{"missing", "noThumbnail", "noFilters", "fallback", "empty", "shortIndex", "denied", "disconnect", "busy", "countMismatch"} {
		t.Run(mode, func(t *testing.T) {
			left, right := net.Pipe()
			defer left.Close()
			right.SetDeadline(time.Now().Add(4 * time.Second))
			const handle = 0x271b
			const file = "JPEG sample"
			var ops []uint16
			done := make(chan error, 1)
			go func() {
				defer right.Close()
				done <- func() error {
					busy := mode == "busy"
					for {
						req, err := frame(right)
						if err != nil {
							return err
						}
						op, tx := u16(req[6:]), u32(req[8:])
						ops = append(ops, op)
						var data []byte
						resp := uint16(0x2001)
						last := false
						if tx != uint32(len(ops)) {
							return fmt.Errorf("unexpected transaction %d", tx)
						}
						switch op {
						case 0x9054:
							if len(req) != 16 || u32(req[12:]) != currentImage {
								return errors.New("wrong preview handle")
							}
							if mode == "disconnect" {
								return nil
							}
							if mode == "denied" {
								resp = 0x200f
								last = true
							} else if mode != "noThumbnail" {
								resp = 0x2009
							}
						case 0x9055:
							if mode != "noThumbnail" {
								return errors.New("asked for thumbnail after invalid handle")
							}
							resp = 0x200a
						case 0x9050, 0x9053:
							if mode == "noFilters" {
								resp = 0x2005
							}
						case 0x1015:
							switch u32(req[12:]) {
							case 0xd22b:
								if mode == "noFilters" {
									resp = 0x200a
								}
							case 0xd620:
								data = words(1)
								if mode == "empty" {
									data = words(0)
								}
							case 0xd621:
								if busy {
									busy = false
									resp = 0x2019
									break
								}
								data = words(1, handle)
								switch mode {
								case "fallback":
									data = nil
									resp = 0x200a
								case "countMismatch":
									data = words(0)
								case "empty":
									data = words(0)
									last = true
								case "shortIndex":
									data = words(3, handle)
									last = true
								}
							default:
								return errors.New("unexpected property")
							}
						case 0x1007:
							if !bytes.Equal(req[12:], words(0xffffffff, 0, 0)) {
								return errors.New("wrong list arguments")
							}
							data = words(1, handle)
						case 0x1008:
							if u32(req[12:]) != handle {
								return errors.New("wrong info handle")
							}
							data = make([]byte, 53)
							le.PutUint32(data[8:], uint32(len(file)))
							data[52] = 6
							for _, x := range "A.JPG\x00" {
								data = le.AppendUint16(data, uint16(x))
							}
						case 0x101b:
							if !bytes.Equal(req[12:], words(handle, 0, uint32(len(file)))) {
								return errors.New("wrong download arguments")
							}
							data = []byte(file)
							last = true
						default:
							return fmt.Errorf("unexpected operation %x", op)
						}
						if data != nil {
							if _, e := right.Write(packet(2, op, tx, data)); e != nil {
								return e
							}
						}
						if _, e := right.Write(packet(3, resp, tx, nil)); e != nil {
							return e
						}
						if last {
							return nil
						}
					}
				}()
			}()
			c := &camera{Conn: left}
			err := c.gallery()
			switch mode {
			case "denied":
				if !errors.Is(err, rejected(0x200f)) {
					t.Fatal(err)
				}
			case "shortIndex", "disconnect":
				if err == nil {
					t.Fatal("expected error")
				}
			case "empty":
				if err != nil || len(c.ids) != 0 {
					t.Fatal(err, c.ids)
				}
			default:
				if err != nil || len(c.ids) != 1 || c.ids[0] != handle {
					t.Fatal(err, c.ids)
				}
				name, size, e := c.info(c.ids[0])
				if e != nil || name != "A.JPG" {
					t.Fatal(name, e)
				}
				var out bytes.Buffer
				if e = c.download(&out, c.ids[0], size); e != nil || out.String() != file {
					t.Fatal(e, out.String())
				}
			}
			if e := <-done; e != nil {
				t.Fatal(e)
			}
		})
	}
}
