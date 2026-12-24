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

func TestMacStorageAccess(t *testing.T) {
	b := make([]byte, 28)
	for i, want := range []string{"read/write", "read-only", "read-only with object deletion allowed", "unknown"} {
		le.PutUint16(b[4:], uint16(i))
		if got := storageAccess(b); !strings.HasSuffix(got, want) {
			t.Fatal(got)
		}
	}
	for i := 0; i < 26; i++ {
		if !strings.Contains(storageAccess(b[:i]), "inconclusive") {
			t.Fatalf("accepted %d bytes", i)
		}
	}
}

func TestMacReadOnlyWire(t *testing.T) {
	old := cam
	defer func() { cam = old }()
	type read struct {
		op, reply  uint16
		args, data []byte
	}
	info := append(make([]byte, 52), ptpASCII("DSCF0001.RAF")...)
	le.PutUint32(info, 0x10001)
	le.PutUint16(info[6:], 1)
	device := []byte{100, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 11, 16}
	storage := make([]byte, 28)
	le.PutUint16(storage[4:], 2)
	for _, tc := range []struct {
		name  string
		reads []read
		want  []string
	}{
		{"empty device and missing list", []read{
			{0x1001, 0x2001, nil, nil}, {0x1008, 0x2001, words(42), info},
			{0x1004, 0x2005, nil, nil}, {0x1005, 0x2001, words(0x10001), storage},
		}, []string{"0 bytes", "protected (read-only)", "0x2005", "object deletion allowed"}},
		{"duplicates and invalid IDs", []read{
			{0x1001, 0x2001, nil, device}, {0x1008, 0x2001, words(42), info},
			{0x1004, 0x2001, nil, words(5, 0, 0xffffffff, 0x10001, 0x10001, 0x20001)},
			{0x1005, 0x2001, words(0x10001), storage}, {0x1005, 0x2005, words(0x20001), nil},
		}, []string{"is advertised", "0x00020001", "0x2005"}},
		{"unusable responses", []read{
			{0x1001, 0x2005, nil, nil}, {0x1008, 0x2001, words(42), words(1)},
			{0x1004, 0x2001, nil, words(999, 123)},
		}, []string{"inconclusive", "Invalid storage list", "no usable storage ID"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, peer := net.Pipe()
			defer client.Close()
			defer peer.Close()
			cam = &camera{Conn: client, ids: []uint32{7, 42}}
			peer.SetDeadline(time.Now().Add(3 * time.Second))
			done := make(chan string, 1)
			go func() {
				done <- nativeRequest(fmt.Sprintf(`{"Action":"macDeletionCheck","Version":%d,"Index":1}`, version))
			}()
			for i, r := range tc.reads {
				tx := uint32(i + 1)
				req, err := frame(peer)
				if err != nil || !bytes.Equal(req, packet(1, r.op, tx, r.args)) {
					t.Fatalf("unexpected command %x %v", req, err)
				}
				if r.data != nil {
					if _, e := peer.Write(packet(2, r.op, tx, r.data)); e != nil {
						t.Fatal(e)
					}
				}
				if _, e := peer.Write(packet(3, r.reply, tx, nil)); e != nil {
					t.Fatal(e)
				}
			}
			select {
			case report := <-done:
				for _, want := range tc.want {
					if !strings.Contains(report, want) {
						t.Fatalf("missing %s in %s", want, report)
					}
				}
			case <-time.After(time.Second):
				t.Fatal("diagnostic did not finish after expected reads")
			}
			if _, err := macDeletionCheck(version+1, 1); err == nil {
				t.Fatal("accepted stale session")
			}
		})
	}
}
