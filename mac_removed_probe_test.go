//go:build darwin || mactest

package main

import (
	"bytes"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMacRemovedProbe(t *testing.T) {
	old, v, plan, attempt, pref, network := cam, version, removedPlan, lastProbeSession, preference, removedNetwork()
	defer func() {
		cam, version, removedPlan, lastProbeSession, preference = old, v, plan, attempt, pref
		radioLock.Lock()
		status.Network = network
		radioLock.Unlock()
	}()
	preference = filepath.Join(t.TempDir(), "prefs")
	if !rememberCamera("12345678-1234-1234-1234-123456789012") {
		t.Fatal("camera hint")
	}
	radioLock.Lock()
	status.Network = "test"
	radioLock.Unlock()
	photo := func(name string) []byte {
		b := make([]byte, 52)
		le.PutUint32(b, 0x10000001)
		le.PutUint32(b[8:], 1024)
		return append(append(b, ptpASCII(name)...), ptpASCII("20261223T123456")...)
	}
	control := photo("DSCF0001.JPG")
	for _, tc := range []struct{ name, want string }{
		{"unconfirmed", "Blocked"}, {"reused", "Blocked"}, {"inventory", "inventory differs"}, {"control", "control metadata changed"}, {"readable", "target readable"}, {"invalid", "2009"}, {"late change", "inventory or camera changed"}, {"busy", "0x2019\nGallery before"}, {"changed", "Inventory changed"}, {"lost", "outcome unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lastProbeSession = -1
			version = 10
			var peer net.Conn
			connect := func(ids ...uint32) {
				client, p := net.Pipe()
				t.Cleanup(func() { client.Close(); p.Close() })
				peer = p
				peer.SetDeadline(time.Now().Add(7 * time.Second))
				cam = &camera{Conn: client, name: "X-E5", ids: ids}
			}
			connect(42, 43, 44)
			var tx uint32
			exchange := func(op uint16, body []byte, code uint16, args ...uint32) {
				t.Helper()
				tx++
				b, e := frame(peer)
				if e != nil || !bytes.Equal(b, packet(1, op, tx, words(args...))) {
					t.Fatalf("unexpected request %x %v", b, e)
				}
				if body != nil {
					if _, e = peer.Write(packet(2, op, tx, body)); e != nil {
						t.Fatal(e)
					}
				}
				if code == 0 {
					peer.Close()
					return
				}
				if _, e = peer.Write(packet(3, code, tx, nil)); e != nil {
					t.Fatal(e)
				}
			}
			index := func(ids ...uint32) {
				exchange(0x1015, append(words(uint32(len(ids))), words(ids...)...), 0x2001, 0xd621)
			}
			done := make(chan string, 1)
			go func() { done <- nativeRequest(`{"Action":"macPrepareRemoved","Version":10,"Index":1}`) }()
			index(44, 43, 42)
			exchange(0x1008, photo("DSCF0002.JPG"), 0x2001, 43)
			exchange(0x1008, control, 0x2001, 42)
			if s := <-done; !strings.Contains(s, "DSCF0002.JPG") {
				t.Fatal(s)
			}
			q := request{Action: "macRunRemoved", Enabled: true, Option: "same-spare-disposable", Token: 10, Version: 10}
			if _, e := macRemovedProbe(q); e == nil {
				t.Fatal("same session")
			}
			version = 11
			q.Version = 11
			connect(42, 44)
			tx = 0
			if tc.name == "unconfirmed" {
				q.Enabled = false
			}
			if tc.name == "reused" {
				cam.ids = append(cam.ids, 43)
			}
			go func() {
				r, e := macRemovedProbe(q)
				if e != nil {
					done <- e.Error()
				} else {
					done <- r.(string)
				}
			}()
			sent := false
			switch tc.name {
			case "unconfirmed", "reused":
			case "inventory":
				index(42)
			case "control":
				index(42, 44)
				exchange(0x1008, photo("DSCF0999.JPG"), 0x2001, 42)
			case "readable", "invalid":
				index(42, 44)
				exchange(0x1008, control, 0x2001, 42)
				if tc.name == "readable" {
					exchange(0x1008, control, 0x2001, 43)
				} else {
					exchange(0x1008, nil, 0x2009, 43)
				}
			default:
				for range 3 {
					index(44, 42)
					exchange(0x1008, control, 0x2001, 42)
					exchange(0x1008, nil, 0x2019, 43)
				}
				if tc.name == "late change" {
					index(42, 43, 44)
					break
				}
				index(42, 44)
				sent = true
				switch tc.name {
				case "lost":
					exchange(0x100b, nil, 0, 43, 0)
				case "changed":
					exchange(0x100b, nil, 0x2001, 43, 0)
					index(42, 45)
				default:
					exchange(0x100b, nil, 0x2019, 43, 0)
					index(42, 44)
				}
			}
			select {
			case s := <-done:
				if !strings.Contains(s, tc.want) {
					t.Fatal(s)
				}
			case <-time.After(time.Second):
				peer.Close()
				<-done
				t.Fatal("unexpected request")
			}
			if sent != (lastProbeSession == version) {
				t.Fatal("attempt guard")
			}
			if sent {
				if removedPlan != nil {
					t.Fatal("sample retained")
				}
				if _, e := macRemovedProbe(q); e == nil {
					t.Fatal("repeat")
				}
			}
		})
	}
}
