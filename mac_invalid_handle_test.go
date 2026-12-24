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
		{"busy", 0x2019, 0, "Stopped before"},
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
			peer.SetDeadline(time.Now().Add(2 * time.Second))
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
			expect(0x1015, 1, 0xd621)
			ids := words(1, 42)
			if tc.name == "listed" {
				ids = words(2, 42, handle)
			}
			if tc.name == "short index" {
				ids = words(2, 42)
			}
			send(packet(2, 0x1015, 1, ids))
			send(packet(3, 0x2001, 1, nil))
			if tc.info != 0 {
				expect(0x1008, 2, handle)
				if tc.name == "data with rejection" {
					send(packet(2, 0x1008, 2, words(42)))
				}
				tx := uint32(2)
				if tc.name == "wrong transaction" {
					tx++
				}
				send(packet(3, tc.info, tx, nil))
			}
			if tc.reply != 0 {
				expect(0x100b, 3, handle, 0)
				if tc.reply == 0xffff {
					peer.Close()
				} else {
					send(packet(3, tc.reply, 3, nil))
				}
			}
			select {
			case report := <-done:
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
