//go:build darwin || batterytest

package main

import (
	"bytes"
	"net"
	"strings"
	"testing"
	"time"
)

func TestBatteryReadingLifecycle(t *testing.T) {
	m := newMonitor(true).(*macMonitor)
	for _, v := range []uint32{0, 1, 4, 5, 12, 255, 0xffffffff} {
		m.events(words(0xd2420001, v))
	}
	if m.last != nil {
		t.Fatal("unsupported level displayed")
	}
	for i, bars := range []int{1, 1, 2, 3, 4, 5} {
		m.events(words(0xd2420001, uint32(i+6)))
		old := m.last
		if old == nil || old.Bars != bars || old.Time == "" || old.Sequence != i+1 {
			t.Fatal(old)
		}
		m.events([]byte{0, 0})
		m.events(words(0xd2420001, 0))
		if m.last != old {
			t.Fatal("empty status changed the snapshot")
		}
	}
}

// Exercise the public connection path with a simulated X-E5. The retry
// must open a different session without reissuing DF01=22 or reusing bars.
func TestBatteryAutomaticConnection(t *testing.T) {
	for _, scenario := range []string{"early four", "early five", "early declined", "early zero", "early short", "early lost", "other version", "ok", "lost", "timeout", "reset refused", "wrong epoch", "status rejected", "unknown version", "already on", "busy", "already reported"} {
		t.Run(scenario, func(t *testing.T) {
			old := dialCamera
			defer func() { dialCamera = old }()
			servers := make(chan net.Conn, 2)
			dialCamera = func(string, string, time.Duration) (net.Conn, error) {
				client, server := net.Pipe()
				server.SetDeadline(time.Now().Add(3 * time.Second))
				servers <- server
				return client, nil
			}
			scan := time.Now().Add(-time.Second)
			prev := galleryScan.Swap(&scan)
			defer galleryScan.Store(prev)
			token := 7
			if scenario == "wrong epoch" {
				token++
			}
			snap := radio{Epoch: 7, Network: "FUJIFILM-X-E5", RAW: rawTransfer{Confirmed: true, AlreadyOn: scenario == "already on"}}
			done := make(chan struct{})
			var c *camera
			var err error
			go func() { defer close(done); c, err = connectGallery("test", 3, snap, token) }()
			for attempt := 0; attempt < 2; attempt++ {
				var srv net.Conn
				select {
				case srv = <-servers:
				case <-done:
					t.Fatalf("stopped early %v", err)
				case <-time.After(4 * time.Second):
					t.Fatal("no connection")
				}
				defer srv.Close()
				if q, e := frame(srv); e != nil || len(q) != 82 {
					t.Fatal(e)
				}
				b := make([]byte, 82)
				copy(b, words(82, 2))
				copy(b[28:], ratioPacket("X-E5")[1:])
				srv.Write(b)
				tx := uint32(0)
				expect := func(op uint16, args, data, read []byte, reply uint16) {
					t.Helper()
					tx++
					q, e := frame(srv)
					if e != nil || !bytes.Equal(q, packet(1, op, tx, args)) {
						t.Fatalf("request %d · expected %X %X got %x %v", tx, op, args, q, e)
					}
					if data != nil {
						d, e := frame(srv)
						if e != nil || !bytes.Equal(d, packet(2, op, tx, data)) {
							t.Fatalf("wrong mode %x", d)
						}
					}
					if reply == 0 {
						srv.Close()
						return
					}
					if read != nil {
						srv.Write(packet(2, op, tx, read))
					}
					srv.Write(packet(3, reply, tx, nil))
				}
				set := func(p uint32, v byte, rc uint16) { t.Helper(); expect(0x1016, words(p), []byte{v, 0}, nil, rc) }
				get := func(p uint32, b []byte) { t.Helper(); expect(0x1015, words(p), nil, b, 0x2001) }
				expect(0x1002, words(1), nil, nil, 0x2001)
				initial := words(0xdf000001, 6)
				if scenario == "already reported" {
					initial[0] = 2
					initial = append(initial, 0x42, 0xd2, 10, 0, 0, 0)
				}
				get(0xd212, initial)
				if attempt == 0 && scenario != "wrong epoch" && scenario != "already on" && scenario != "already reported" {
					if scenario == "busy" {
						set(0xdf01, 22, 0x2019)
					} else {
						set(0xdf01, 22, 0x2001)
						if scenario == "unknown version" {
							get(0xdf2a, words(50))
						} else {
							v := uint32(3)
							if scenario == "other version" {
								v = 2
							}
							get(0xdf2a, words(v))
							switch scenario {
							case "early four", "reset refused":
								get(0xd212, words(0xd2420001, 10))
							case "early five":
								get(0xd212, words(0xd2420001, 11))
							case "early declined":
								expect(0x1015, words(0xd212), nil, nil, 0x2005)
							case "early lost":
								expect(0x1015, words(0xd212), nil, nil, 0)
								continue
							case "early zero":
								get(0xd212, words(0xd2420001, 0))
							case "early short":
								get(0xd212, []byte{1, 0, 0x42, 0xd2, 11, 0, 0})
							case "other version": // Unchanged version 2 sequence.
							default:
								get(0xd212, []byte{0, 0})
							}
							if scenario != "early four" && scenario != "early five" && scenario != "reset refused" {
								expect(0x1016, words(0xdf2a), words(v), nil, 0x2001)
								if scenario == "timeout" {
									if q, e := frame(srv); e != nil || !bytes.Equal(q, packet(1, 0x1015, tx+1, words(0xd212))) {
										t.Fatal("expected battery event request", e)
									}
									continue
								}
								if scenario == "lost" {
									expect(0x1015, words(0xd212), nil, nil, 0)
									continue
								}
								if scenario == "status rejected" {
									expect(0x1015, words(0xd212), nil, nil, 0x2005)
								} else {
									get(0xd212, words(0xd2420001, 11))
								}
							}
						}
						if scenario == "reset refused" {
							set(0xdf00, 6, 0x2005)
							expect(0x1003, nil, nil, nil, 0x2001)
							continue
						}
						set(0xdf00, 6, 0x2001)
					}
				}
				set(0xdf01, 20, 0x2001)
				get(0xdf28, words(3))
				expect(0x1016, words(0xdf28), words(3), nil, 0x2001)
				set(0xd226, 0, 0x2001)
				set(0xd227, 0, 0x2001)
				get(0xd244, []byte{0})
				get(0xd212, words(0xdf000001, 20))
				break
			}
			select {
			case <-done:
			case <-time.After(4 * time.Second):
				t.Fatal("did not reach viewer")
			}
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			report := c.summary()["details"].(string)
			if !strings.Contains(report, "Bluetooth scan to gallery ready") || !strings.Contains(report, "Viewer setup") {
				t.Fatal(report)
			}
			if (scenario == "early lost" || scenario == "lost" || scenario == "timeout" || scenario == "reset refused") != strings.Contains(report, "Gallery retried without battery check") {
				t.Fatal(report)
			}
			want := 0
			switch scenario {
			case "early four", "already reported":
				want = 4
			case "early five", "ok", "early zero", "early short", "early declined", "other version":
				want = 5
			}
			r := c.battery.reading()
			if (r == nil) != (want == 0) || r != nil && r.Bars != want {
				t.Fatal(report)
			}
			switch scenario {
			case "early four", "early five":
				if len(c.timing.requests) != 4 || strings.Contains(report, "set DF2A=") || !strings.Contains(report, "skipped DF2A confirmation") {
					t.Fatal(report)
				}
			case "ok", "early declined", "early zero", "early short":
				if len(c.timing.requests) != 6 || !strings.Contains(report, "using normal confirmation") || !strings.Contains(report, "set DF2A=3") {
					t.Fatal(report)
				}
			case "other version":
				if len(c.timing.requests) != 5 || strings.Contains(report, "Early battery read") {
					t.Fatal(report)
				}
			}
			if scenario == "early four" || scenario == "ok" {
				t.Log(report)
			}
		})
	}
}

func TestBatteryTimingExcludesApproval(t *testing.T) {
	t0 := time.Now()
	g := galleryTiming{
		scan: t0, start: t0.Add(180607318 * time.Microsecond),
		ready:   t0.Add(183029575 * time.Microsecond),
		list:    t0.Add(183728749 * time.Microsecond),
		preview: t0.Add(183859671 * time.Microsecond),
	}
	for _, line := range []string{"Gallery request to first grid thumbnail received · 3252.353 ms", "Bluetooth scan to first grid thumbnail received · 183859.671 ms", "Gallery request to first photo IDs · 3121.431 ms"} {
		if !strings.Contains(g.report(), line) {
			t.Fatal(g.report())
		}
	}
}
