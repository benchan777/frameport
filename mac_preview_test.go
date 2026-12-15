//go:build darwin || mactest

package main

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMacBinaryPreviewRevisit(t *testing.T) {
	old, dir, n, stamp := cam, thumbDir, diskBytes, measuredAt
	defer func() { cam, thumbDir, diskBytes, measuredAt = old, dir, n, stamp }()
	thumbDir, diskBytes = t.TempDir(), -1
	client, peer := net.Pipe()
	defer client.Close()
	defer peer.Close()
	peer.SetDeadline(time.Now().Add(4 * time.Second))
	cam = &camera{Conn: client, name: "X-E5", ids: []uint32{1}}
	info := append(make([]byte, 52), ptpASCII("A.RAF")...)
	le.PutUint32(info[8:], 42000000)
	info = append(info, ptpASCII("20251201T142300")...)
	jpeg := []byte{255, 216, 0, 1, 0, 255, 217}
	done := make(chan error, 1)
	go func() {
		defer peer.Close()
		// Initial load, then no wire traffic until a corrupt cache entry.
		for _, op := range []uint16{0x1008, 0x100a, 0x1008, 0x100a} {
			req, e := frame(peer)
			if e != nil {
				done <- e
				return
			}
			if len(req) != 16 || u16(req[6:]) != op {
				done <- fmt.Errorf("expected %x", op)
				return
			}
			payload := info
			if op == 0x100a {
				payload = jpeg
			}
			tx := u32(req[8:])
			if _, e = peer.Write(append(packet(2, op, tx, payload), packet(3, 0x2001, tx, nil)...)); e != nil {
				done <- e
				return
			}
		}
		done <- nil
	}()
	input := fmt.Sprintf(`{"Action":"preview","Version":%d}`, version)
	check := func() {
		t.Helper()
		var data []byte
		result := nativeResponse(input, &data)
		if !bytes.Equal(data, jpeg) || strings.Contains(result, "image") || !strings.Contains(result, "A.RAF") {
			t.Fatal(result, data)
		}
	}
	check()
	file := filepath.Join(thumbDir, thumbKey(cam.name, 1, info))
	before, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	check()
	after, err := os.Stat(file)
	if err != nil || !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("unexpected metadata write", err)
	}
	if err = os.WriteFile(file, make([]byte, 50), 0600); err != nil {
		t.Fatal(err)
	}
	check()
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if _, err = action(request{Action: "clearThumbs"}); err != nil || cam.verifiedPreviews != nil {
		t.Fatal("clear failed", err)
	}
}
