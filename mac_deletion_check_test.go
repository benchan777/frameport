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

func TestMacOperationsReport(t *testing.T) {
	data := []byte{100, 0, 14, 0, 0, 0, 100, 0, 2, 'X', 0, 0, 0, 0, 0, 2, 0, 0, 0, 1, 16, 0x54, 0x90}
	for i := 0; i < len(data); i++ {
		if !strings.Contains(deletionReport(data[:i]), "Inconclusive") {
			t.Fatalf("accepted truncated list at %d", i)
		}
	}
	if !strings.Contains(deletionReport(append(data, 11, 16)), "not advertised") {
		t.Fatal("read beyond operation list")
	}
	data[21] = 11
	data[22] = 16
	if !strings.Contains(deletionReport(data), "is advertised") {
		t.Fatal("missing advertised operation")
	}
	le.PutUint32(data[15:], 0xffffffff)
	if !strings.Contains(deletionReport(data), "Inconclusive") {
		t.Fatal("invalid count")
	}
}

func TestMacReadOnlyWire(t *testing.T) {
	old := cam
	defer func() { cam = old }()
	for _, code := range []uint16{0x2001, 0x2005} {
		client, peer := net.Pipe()
		cam = &camera{Conn: client}
		peer.SetDeadline(time.Now().Add(3 * time.Second))
		done := make(chan string, 1)
		go func() {
			done <- nativeRequest(fmt.Sprintf(`{"Action":"macDeletionCheck","Version":%d}`, version))
		}()
		req, err := frame(peer)
		if err != nil || !bytes.Equal(req, packet(1, 0x1001, 1, nil)) {
			peer.Close()
			t.Fatalf("unexpected request %x %v", req, err)
		}
		want := "0x2005"
		if code == 0x2001 {
			want = "is advertised"
			data := []byte{100, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 11, 16}
			if _, err = peer.Write(packet(2, 0x1001, 1, data)); err != nil {
				t.Fatal(err)
			}
		}
		if _, err = peer.Write(packet(3, code, 1, nil)); err != nil {
			t.Fatal(err)
		}
		select {
		case report := <-done:
			if !strings.Contains(report, want) {
				t.Fatal(report)
			}
		case <-time.After(time.Second):
			peer.Close()
			t.Fatal("diagnostic did not finish after a single request")
		}
		if _, err := macDeletionCheck(version + 1); err == nil {
			t.Fatal("accepted stale session")
		}
		client.Close()
		peer.Close()
	}
}
