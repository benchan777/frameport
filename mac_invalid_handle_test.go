//go:build darwin || mactest

package main

import (
	"bytes"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestMacInvalidHandleProbe(t *testing.T) {
	old, prev := cam, lastProbeSession
	defer func() { cam, lastProbeSession = old, prev }()
	const handle = 0x6A4B5C3D
	for _, tc := range []struct {
		name        string
		info, reply uint16
		want        string
	}{
		{"listed", 0, 0, "Stopped before"},
		{"short index", 0, 0, "Stopped before"},
		{"valid", 0x2001, 0, "Stopped before"},
		{"busy", 0x2019, 0, "Metadata retry limit reached"},
		{"busy then invalid", 0x2009, 0x2005, "unsupported"},
		{"busy control", 0x2009, 0x2009, "validation"},
		{"control rejected", 0, 0, "Stopped before"},
		{"invalid metadata", 0, 0, "Invalid or changed"},
		{"control disappeared", 0x2019, 0, "No matching control"},
		{"handle appeared", 0x2019, 0, "test handle in use"},
		{"data with rejection", 0x2009, 0, "Stopped before"},
		{"wrong transaction", 0x2009, 0, "Stopped before"},
		{"unsupported", 0x2009, 0x2005, "unsupported"},
		{"invalid", 0x2009, 0x2009, "validation"},
		{"unexpected success", 0x2009, 0x2001, "Unexpected success"},
		{"no retry", 0x2009, 0x2019, "No retry"},
		{"lost reply", 0x2009, 0xffff, "outcome unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, peer := net.Pipe()
			defer client.Close()
			defer peer.Close()
			cam = &camera{name: "X-E5", Conn: client, ids: []uint32{42}}
			lastProbeSession = -1
			peer.SetDeadline(time.Now().Add(6 * time.Second))
			done := make(chan string, 1)
			go func() {
				done <- nativeRequest(fmt.Sprintf(`{"Action":"macInvalidHandleProbe","Enabled":true,"Index":0,"Version":%d}`, version))
			}()
			expect := func(op uint16, tx uint32, args ...uint32) {
				t.Helper()
				b, e := frame(peer)
				if e != nil || !bytes.Equal(b, packet(1, op, tx, words(args...))) {
					t.Fatalf("unexpected request %x %v", b, e)
				}
			}
			send := func(b []byte) {
				t.Helper()
				if _, e := peer.Write(b); e != nil {
					t.Fatal(e)
				}
			}
			var tx uint32
			index := func(ids []byte) {
				tx++
				expect(0x1015, tx, 0xd621)
				send(packet(2, 0x1015, tx, ids))
				send(packet(3, 0x2001, tx, nil))
			}
			read := func(id uint32, code uint16, data []byte) {
				tx++
				expect(0x1008, tx, id)
				if data != nil {
					send(packet(2, 0x1008, tx, data))
				}
				response := tx
				if id == handle && tc.name == "wrong transaction" {
					response++
				}
				send(packet(3, code, response, nil))
			}
			ids := words(1, 42)
			info := append(make([]byte, 52), ptpASCII("DSCF0001.RAF")...)
			switch tc.name {
			case "listed":
				index(words(2, 42, handle))
			case "short index":
				index(words(2, 42))
			case "control rejected":
				index(ids)
				read(42, 0x2009, nil)
			case "invalid metadata":
				index(ids)
				read(42, 0x2001, words(0))
			default:
				index(ids)
				if tc.name == "busy control" {
					read(42, 0x2019, nil)
					index(ids)
				}
				read(42, 0x2001, info)
				switch tc.name {
				case "busy", "busy then invalid", "control disappeared", "handle appeared":
					read(handle, 0x2019, nil)
					if tc.name == "control disappeared" {
						index(words(1, 43))
						break
					}
					if tc.name == "handle appeared" {
						index(words(2, 42, handle))
						break
					}
					index(ids)
					read(42, 0x2001, info)
					if tc.name == "busy" {
						read(handle, 0x2019, nil)
						index(ids)
						read(42, 0x2001, info)
					}
					read(handle, tc.info, nil)
				case "data with rejection":
					read(handle, tc.info, words(42))
				default:
					read(handle, tc.info, nil)
				}
			}
			if tc.reply != 0 {
				tx++
				expect(0x100b, tx, handle, 0)
				if tc.reply == 0xffff {
					peer.Close()
				} else {
					send(packet(3, tc.reply, tx, nil))
				}
			}
			select {
			case report := <-done:
				if tc.name == "busy" && (strings.Count(report, "0x2019") != 3 || strings.Count(report, "photo metadata verified") != 3 || !strings.Contains(report, "Stopped before")) {
					t.Fatal(report)
				}
				if !strings.Contains(report, tc.want) {
					t.Fatal(report)
				}
			case <-time.After(time.Second):
				client.Close()
				<-done
				t.Fatal("unexpected follow-up request")
			}
			if tc.reply != 0 && lastProbeSession != version {
				t.Fatal("probe could repeat")
			}
		})
	}
}

func TestMacProbeGuards(t *testing.T) {
	old, prev := cam, lastProbeSession
	defer func() { cam, lastProbeSession = old, prev }()
	lastProbeSession = -1
	cam = &camera{name: "X-E5", ids: []uint32{42}}
	blocked := func(v int, confirmed bool) {
		t.Helper()
		if msg, e := macInvalidHandleProbe(v, confirmed); e == nil && !strings.Contains(msg, "Stopped before") {
			t.Fatal(msg)
		}
	}
	blocked(version, false)
	blocked(version+1, true)
	cam.current = probeHandle
	blocked(version, true)
	cam.current = 0
	cam.ids = []uint32{probeHandle}
	blocked(version, true)
	cam.ids = []uint32{42}
	lastProbeSession = version
	blocked(version, true)
}
