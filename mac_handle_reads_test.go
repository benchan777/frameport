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

func TestNearbyHandles(t *testing.T) {
	for _, tc := range []struct {
		ids                  []uint32
		previous, gap, above uint32
	}{
		{[]uint32{1, 2, 3}, 0, 0, 4},
		{[]uint32{2, 4, 6}, 3, 5, 7},
		{[]uint32{2, 4}, 5, 3, 0},
		{[]uint32{currentImage - 1, currentImage + 1}, 0, 0, currentImage + 2},
		{[]uint32{probeHandle - 1}, 0, 0, 0},
		{[]uint32{0xfffffffe}, 0, 0, 0},
	} {
		if g, a := nearbyHandles(tc.ids, tc.previous); g != tc.gap || a != tc.above {
			t.Fatalf("%v got %x %x", tc, g, a)
		}
	}
}

func TestMacReadOnlyHandles(t *testing.T) {
	old, sample, session, last := cam, handleSample, version, lastProbeSession
	defer func() { cam, handleSample, version = old, sample, session }()
	handleSample = rememberedPhoto{}
	type read struct {
		id    uint32
		reply uint16
	}
	run := func(action string, ids []uint32, reads []read, want ...string) {
		t.Helper()
		client, peer := net.Pipe()
		defer client.Close()
		defer peer.Close()
		// Cached IDs deliberately include 43 after it disappears from the fresh index.
		cam = &camera{name: "X-E5", Conn: client, ids: []uint32{42, 43, 46}}
		peer.SetDeadline(time.Now().Add(2 * time.Second))
		done := make(chan string, 1)
		go func() { done <- nativeRequest(fmt.Sprintf(`{"Action":"%s","Version":%d,"Index":1}`, action, version)) }()
		exchange := func(tx uint32, op uint16, arg uint32, body []byte, reply uint16) {
			t.Helper()
			req, err := frame(peer)
			if err != nil || !bytes.Equal(req, packet(1, op, tx, words(arg))) {
				t.Fatalf("unexpected request %x %v", req, err)
			}
			if body != nil {
				if _, e := peer.Write(packet(2, op, tx, body)); e != nil {
					t.Fatal(e)
				}
			}
			if _, e := peer.Write(packet(3, reply, tx, nil)); e != nil {
				t.Fatal(e)
			}
		}
		exchange(1, 0x1015, 0xd621, append(words(uint32(len(ids))), words(ids...)...), 0x2001)
		for i, r := range reads {
			var b []byte
			if r.reply == 0x2001 {
				b = append(make([]byte, 52), ptpASCII("DSCF0043.RAF")...)
			}
			exchange(uint32(i+2), 0x1008, r.id, b, r.reply)
		}
		select {
		case report := <-done:
			for _, s := range want {
				if !strings.Contains(report, s) {
					t.Fatalf("missing %s in %s", s, report)
				}
			}
		case <-time.After(time.Second):
			client.Close()
			<-done
			t.Fatal("unexpected additional command")
		}
		if lastProbeSession != last {
			t.Fatal("active probe changed")
		}
	}
	ok := read{42, 0x2001}
	run("macRememberHandle", []uint32{43, 42, 46}, []read{{43, 0x2001}}, "DSCF0043.RAF", "0x0000002B")
	version++
	run("macCompareHandles", []uint32{46, 42}, []read{ok, {44, 0x2019}, ok, {47, 0x2009}, ok, {43, 0x2001}}, "device busy", "invalid handle", "readable despite absence")
	run("macCompareHandles", []uint32{42, 43}, []read{{42, 0x2019}}, "no distinct usable gap", "control unavailable", "still listed or reused")
	run("macCompareHandles", []uint32{0xffffffff}, nil, "Unexpected")
	run("macCompareHandles", []uint32{42, 42}, nil, "duplicate")
	if _, e := macHandleReads(version-1, false, 0); e == nil {
		t.Fatal("stale session")
	}
}
