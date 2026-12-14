package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTransferTiming(t *testing.T) {
	start := time.Now()
	d := &transferTrace{started: start, current: chunkTrace{start: start}}
	for _, ms := range []int{75, 95, 545} {
		d.payload(100, start.Add(time.Duration(ms)*time.Millisecond))
	}
	d.endChunk(0, 300, nil, start.Add(600*time.Millisecond))
	if d.first != 75*time.Millisecond || d.body != 470*time.Millisecond || d.tail != 55*time.Millisecond || d.stalls != 1 || d.longest != 450*time.Millisecond || d.stalled != d.longest || d.reads != 3 {
		t.Fatal(d.details)
	}
	if mbps(43800000, 150*time.Second) != 0.292 || mbps(0, 0) != 0 {
		t.Fatal("decimal rate")
	}
	for i := 0; i < 2000; i++ {
		d.current = chunkTrace{start: start}
		d.endChunk(0, 2, rejected(0x2019), start.Add(time.Second))
	}
	if len(d.details) != 32 || d.busy != 2000 || !strings.Contains(d.details[31], "#2001 ") || !strings.Contains(d.details[0], "#1 ") {
		t.Fatal("unbounded log or lost endpoints")
	}
}

// Run the normal import path with one busy response, a short data packet
// and a deliberate gap inside a second packet. No diagnostic commands
// should reach the camera. Check that no filename or directory leaks.
func TestTransferReport(t *testing.T) {
	oldCam, oldFolder, oldPublish, oldRadio := cam, folder, publishPhoto, radioSample
	defer func() { cam, folder, publishPhoto, radioSample = oldCam, oldFolder, oldPublish, oldRadio }()
	folder = t.TempDir()
	publishPhoto = nil
	radioSample = func(ctx context.Context, _ net.Conn) string { return "RSSI -51 dBm" }
	left, right := net.Pipe()
	defer left.Close()
	right.SetDeadline(time.Now().Add(5 * time.Second))
	const filename = "PRIVATE.RAF"
	data := make([]byte, 1536)
	copy(data, "FUJIFILMCCD-RAW ")
	cam = &camera{Conn: left, name: "X-E5", ids: []uint32{7}}
	done := make(chan error, 1)
	go func() {
		defer right.Close()
		done <- func() error {
			for j, op := range []uint16{0x1016, 0x9803, 0x9803, 0x1008, 0x1015, 0x101b, 0x101b, 0x101b, 0x1016} {
				q, e := frame(right)
				if e != nil {
					return e
				}
				if u16(q[6:]) != op {
					return fmt.Errorf("unexpected request %X", q)
				}
				tx := u32(q[8:])
				var b []byte
				result := uint16(0x2001)
				switch op {
				case 0x1016:
					if _, e = frame(right); e != nil {
						return e
					}
				case 0x9803:
					if j == 1 {
						b = words(uint32(len(data)))
					} else {
						result = 0x2009
					}
				case 0x1008:
					b = make([]byte, 53)
					le.PutUint32(b[8:], uint32(len(data)))
					b[52] = byte(len(filename) + 1)
					for _, c := range filename + "\x00" {
						b = le.AppendUint16(b, uint16(c))
					}
				case 0x1015:
					b = words(1024)
				case 0x101b:
					switch j {
					case 5:
						result = 0x2019
					case 6:
						b = data[:512]
					case 7:
						if u32(q[16:]) != 512 {
							return fmt.Errorf("wrong offset")
						}
						payload := packet(2, op, tx, data[512:])
						if _, e = right.Write(payload[:100]); e != nil {
							return e
						}
						time.Sleep(230 * time.Millisecond)
						if _, e = right.Write(payload[100:]); e != nil {
							return e
						}
					}
				}
				if b != nil {
					if _, e = right.Write(packet(2, op, tx, b)); e != nil {
						return e
					}
				}
				if _, e = right.Write(packet(3, result, tx, nil)); e != nil {
					return e
				}
			}
			return nil
		}()
	}()
	if _, e := action(request{Action: "import", Version: version}); e != nil {
		t.Fatal(e)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(folder, filename)); err != nil || !bytes.Equal(got, data) {
		t.Fatal("photo mismatch")
	}
	result, err := action(request{Action: "transferLog", Version: version})
	if err != nil {
		t.Fatal(err)
	}
	log := result.(string)
	t.Log(log)
	for _, needle := range []string{"1536/1536 B", "3 requests · 1 busy · 1 short", "1 gaps ≥200 ms", "RSSI -51 dBm", "verify/sync", "publish", "last photo · saved"} {
		if !strings.Contains(log, needle) {
			t.Fatal(needle)
		}
	}
	if strings.Contains(log, "PRIVATE") || strings.Contains(log, folder) || !strings.Contains(cam.summary()["details"].(string), log) {
		t.Fatal("diagnostic scope")
	}
	if _, err := action(request{Action: "transferLog", Version: version + 1}); err == nil {
		t.Fatal("stale transfer")
	}
}

func TestPhotoIdleDeadline(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	// Deliberately exceed one window while making progress.
	const idle = 250 * time.Millisecond
	r := idleReader{left, idle}
	go func() {
		for i := 0; i < 5; i++ {
			time.Sleep(80 * time.Millisecond)
			if _, err := right.Write([]byte{byte(i)}); err != nil {
				return
			}
		}
	}()
	b := make([]byte, 5)
	if _, err := io.ReadFull(r, b); err != nil || !bytes.Equal(b, []byte{0, 1, 2, 3, 4}) {
		t.Fatalf("%x: %v", b, err)
	}
	if _, err := r.Read(b); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("expected idle timeout, got %v", err)
	}
}

func TestImportDeadlineIsScoped(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	spy := &readDeadlineSpy{Conn: left}
	c := &camera{Conn: spy, meter: &importMeter{total: 4}}
	go func() {
		for _, code := range []uint16{0x101b, 0x1015} {
			q, e := frame(right)
			if e != nil {
				return
			}
			tx := u32(q[8:])
			right.Write(packet(2, code, tx, words(33)))
			right.Write(packet(3, 0x2001, tx, nil))
		}
	}()
	b, err := c.call(0x101b, nil, 1, 0, 4)
	if err != nil || len(b) != 4 || spy.count < 5 {
		t.Fatalf("photo %x, %v, resets %d", b, err, spy.count)
	}
	n := spy.count
	if _, err = c.get(0xd235); err != nil || spy.count != n {
		t.Fatalf("metadata deadline changed: %v", err)
	}
}

type readDeadlineSpy struct {
	net.Conn
	count int
}

func (s *readDeadlineSpy) SetReadDeadline(t time.Time) error {
	s.count++
	return s.Conn.SetReadDeadline(t)
}
