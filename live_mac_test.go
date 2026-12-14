//go:build darwin || batterytest

package main

import (
	"bytes"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func liveRecord(key, kind uint16, fields ...byte) []byte {
	return append(words(uint32(len(fields)+8), uint32(kind)<<16|uint32(key)), fields...)
}

func TestLiveBatteryList(t *testing.T) {
	list := words(3)
	list = append(list, liveRecord(0xd801, 0xffff, []byte("PRIVATE")...)...)
	list = append(list, liveRecord(0x5001, 4, 0, 1, 0, 3, 0, 0)...)
	list = append(list, liveRecord(0xd242, 2, 0, 1, 10, 0)...)
	for _, remote := range []bool{true, false} {
		found, s := batteryList(list, remote)
		if !found || strings.Contains(s, "PRIVATE") || !strings.Contains(s, "raw 10") || strings.Contains(s, "4/5 bars") != remote || strings.Contains(s, "3/3 bars") != remote {
			t.Fatal(s)
		}
	}
	for i := 0; i < len(list); i++ {
		if ok, s := batteryList(list[:i], true); ok || strings.Contains(s, "bars") {
			t.Fatal(i, s)
		}
	}
	for _, b := range [][]byte{words(0), words(0xffffffff), words(1, 0xffffffff, 1, 1), words(1, 8, 0x25001), append(words(1), liveRecord(0xd242, 2, 0, 11, 0, 0)...), append(words(1), liveRecord(0xd36b, 0xffff, 0, 255, 0, 0)...)} {
		if ok, s := batteryList(b, true); ok || strings.Contains(s, "bars") {
			t.Fatal(s)
		}
	}
}

func TestLiveBatteryWire(t *testing.T) {
	for _, scenario := range []string{"ok", "event only", "unknown version", "wrong camera", "no access", "unsupported", "drop"} {
		t.Run(scenario, func(t *testing.T) {
			client, srv := net.Pipe()
			defer client.Close()
			defer srv.Close()
			srv.SetDeadline(time.Now().Add(4 * time.Second))
			c := &camera{Conn: client, launch: 4}
			done := make(chan string, 1)
			go func() {
				defer client.Close()
				result := macLiveTest(c).(map[string]any)
				if scenario == "event only" && result["found"] != true {
					t.Error("event not detected")
				}
				done <- result["log"].(string)
			}()
			if q, e := frame(srv); e != nil || len(q) != 82 {
				t.Fatal(e)
			}
			name := "X-E5"
			if scenario == "wrong camera" {
				name = "X-T5"
			}
			b := make([]byte, 82)
			copy(b, words(82, 2))
			copy(b[28:], ratioPacket(name)[1:])
			srv.Write(b)
			tx := uint32(0)
			expect := func(code uint16, args, write, read []byte, reply uint16) {
				t.Helper()
				tx++
				want := packet(1, code, tx, args)
				q, e := frame(srv)
				if e != nil || !bytes.Equal(q, want) {
					t.Fatalf("command %d got %x · %v, expected %x", tx, q, e, want)
				}
				if write != nil {
					d, e := frame(srv)
					if e != nil || !bytes.Equal(d, packet(2, code, tx, write)) {
						t.Fatalf("unexpected mode write %x", d)
					}
				}
				if reply == 0 {
					srv.Close()
					return
				}
				if read != nil {
					srv.Write(packet(2, code, tx, read))
				}
				srv.Write(packet(3, reply, tx, nil))
			}
			expect(0x1002, words(1), nil, nil, 0x2001)
			mode := uint32(6)
			if scenario == "no access" {
				mode = 20
			}
			expect(0x1015, words(0xd212), nil, words(0xdf000001, mode), 0x2001)
			if mode == 6 && name == "X-E5" {
				expect(0x1016, words(0xdf01), []byte{22, 0}, nil, 0x2001)
				ver := uint32(4)
				if scenario == "unknown version" {
					ver = 5
				}
				expect(0x1015, words(0xdf2a), nil, words(ver), 0x2001)
				if ver == 4 {
					expect(0x1016, words(0xdf2a), words(ver), nil, 0x2001)
					data := append(words(1), liveRecord(0xd242, 2, 0, 0, 10, 0)...)
					reply := uint16(0x2001)
					level := uint32(10)
					if scenario == "event only" {
						data = words(11)
						for i := 0; i < 11; i++ {
							data = append(data, liveRecord(uint16(0xd800+i), 2, 0, 0, 1, 0)...)
						}
						level = 11
					}
					if scenario == "unsupported" {
						reply = 0x2005
						data = nil
					}
					if scenario == "drop" {
						reply = 0
					}
					expect(0x902b, nil, nil, data, reply)
					if scenario != "drop" {
						expect(0x1015, words(0xd212), nil, words(0xd2420001, level), 0x2001)
					}
				}
			}
			if scenario != "drop" {
				expect(0x1003, nil, nil, nil, 0x2001)
			}
			select {
			case s := <-done:
				want := map[string]string{"event only": "Remote after 902B · Event D242 = 0x0000000B · XApp icon 5/5 bars", "ok": "4/5 bars", "unknown version": "unsupported remote version", "no access": "did not grant", "wrong camera": "identity mismatch", "unsupported": "2005", "drop": "transport interrupted"}[scenario]
				if !strings.Contains(s, want) || strings.Contains(s, "%") {
					t.Fatal(s)
				}
				if scenario == "ok" && !strings.Contains(s, fmt.Sprintf("Event D242 = 0x%08X", 10)) {
					t.Fatal(s)
				}
			case <-time.After(time.Second):
				t.Fatal("unexpected additional command")
			}
		})
	}
}
