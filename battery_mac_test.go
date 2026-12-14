//go:build darwin || batterytest

package main

import (
	"bytes"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestBatteryMacBLE(t *testing.T) {
	j := newJob()
	j.extraReads = []string{lensFirmware, "2A19", lensSerial}
	props := map[string]uint{"2A19": 2, "2BED": 0x10, "2BEA": 2, "2BF0": 2, "PRIVATE": 2}
	j.planBattery(1, func(k string) uint { return props[k] })
	if !slices.Equal(j.extraReads, []string{"2A19", "2BEA", "2BF0", lensFirmware, lensSerial}) {
		t.Fatal(j.extraReads)
	}
	r := &cameraReport{Device: map[string]string{}, private: reportDetails{Bluetooth: map[string]string{}}}
	if err := r.parseVital([]byte(`{"body_serial_number":"secret","battery_age":{"body":25,"grip":4294967295},"battery_end_detection":2,"battery_voltage":"secret","battery_temperature":23.5,"battery_serial":12345678,"cmos_temp_performance":37}`)); err != nil {
		t.Fatal(err)
	}
	j.batteryReading(r, "vital", nil, nil)
	j.wire.send = func(e fileEvent) {
		if e.kind != "read" {
			t.Fatal("unexpected write")
		}
		switch e.key {
		case "2A19":
			e.data = []byte{80}
		case "2BEA":
			e.data = []byte{1, 70}
		case "2BF0":
			e.err = errOptionalRead
		case lensFirmware, lensSerial:
			e.data = []byte("secret")
		default:
			t.Fatal(e.key)
		}
		j.wire.events <- e
	}
	j.readAdditionalStats(r)
	for _, s := range []string{"battery_age_body=25", "battery_end_detection=2", "battery_temperature=23.5", "80%", "0146", "read failed", "2BED=0x10"} {
		if !strings.Contains(r.batteryLog, s) {
			t.Fatal(s, r.batteryLog)
		}
	}
	for _, s := range []string{"12345678", "secret", "cmos_temp", "grip", "serial"} {
		if strings.Contains(r.batteryLog, s) {
			t.Fatal("leak", s)
		}
	}
	empty := newJob()
	empty.planBattery(0, func(string) uint { return 0 })
	empty.batteryReading(r, "vital", nil, nil)
	if len(empty.extraReads) != 0 || !strings.Contains(r.batteryLog, "180F) · 0") {
		t.Fatal("empty service handling")
	}
}
func TestBatteryMacTransfer(t *testing.T) {
	j := newJob()
	j.planBattery(1, func(k string) uint {
		if k == "2A19" {
			return 2
		}
		return 0
	})
	c := fileCamera{separateChecksum: true, data: []byte(`{"total_shot_count":813,"battery_age":{"body":12},"serial":"SECRET"}`)}
	done := false
	bindVital(j, &c, func(e fileEvent) {
		if e.key == fileResult && u16(e.data) == 3 {
			done = true
		}
		if e.key == "2A19" && (!done || e.kind != "read") {
			t.Fatal("battery read before completion")
		}
	})
	config.Lock()
	oldJob, oldStatus, oldReport := config.job, config.status, config.lastReport
	config.job = j
	config.status = settingsStatus{Stats: true}
	config.Unlock()
	defer func() {
		config.Lock()
		config.job, config.status, config.lastReport = oldJob, oldStatus, oldReport
		config.Unlock()
	}()
	j.ready <- "01.12"
	if _, err := j.transfer("Stats", savedSettings{}); err != nil {
		t.Fatal(err)
	}
	s := configStatus()
	if !strings.Contains(s.Report.batteryLog, "86%") || !strings.Contains(s.Log, "battery_age_body=12") || strings.Contains(s.Log, "SECRET") {
		t.Fatal(s.Log)
	}
}
func ratioPacket(s string) []byte {
	b := []byte{byte(len(s) + 1)}
	for _, c := range s {
		b = le.AppendUint16(b, uint16(c))
	}
	return append(b, 0, 0)
}
func TestBatteryMacGallery(t *testing.T) {
	for _, s := range []string{"private", "3,4,secret", "1,2,3,4,5", "1,2,3,4\x00secret", "987654"} {
		if !strings.Contains(batteryValue(0xd36b, ratioPacket(s)), "omitted") {
			t.Fatal(s)
		}
	}
	for _, mode := range []string{"data", "rejected", "busy", "lost"} {
		t.Run(mode, func(t *testing.T) {
			client, server := net.Pipe()
			defer client.Close()
			c := &camera{Conn: client, name: "X-E5", ids: []uint32{17}}
			prior := cam
			cam = c
			defer func() { cam = prior }()
			if _, err := action(request{Action: "batteryTest", Version: version + 1}); err == nil {
				t.Fatal("stale session")
			}
			c.record(time.Now(), 0x1015, []uint32{0xd212}, nil, []byte{1, 0, 0x42, 0xd2, 8, 0, 0, 0}, nil)
			finished := make(chan struct{})
			go func() {
				defer close(finished)
				defer server.Close()
				server.SetDeadline(time.Now().Add(2 * time.Second))
				for i, p := range []uint32{0x5001, 0xd242, 0xd36a, 0xd36b, 0} {
					tx := uint32(i + 1)
					q, err := frame(server)
					if p == 0 {
						if err != nil || !bytes.Equal(q, packet(1, 0x902b, tx, nil)) {
							t.Errorf("missing list %x", q)
							return
						}
						server.Write(packet(3, 0x2005, tx, nil))
						return
					}
					if err != nil || !bytes.Equal(q, packet(1, 0x1015, tx, words(p))) {
						t.Errorf("unexpected command %x %v", q, err)
						return
					}
					switch mode {
					case "lost":
						return
					case "busy":
						server.Write(packet(3, 0x2019, tx, nil))
						return
					case "rejected":
						server.Write(packet(3, 0x200a, tx, nil))
					default:
						b := [][]byte{{3}, {10, 0}, {6, 0, 0, 0}, ratioPacket("78,0,0,0")}[i]
						server.Write(packet(2, 0x1015, tx, b))
						server.Write(packet(3, 0x2001, tx, nil))
					}
				}
			}()
			x, e := action(request{Action: "batteryTest", Version: version})
			<-finished
			if e != nil {
				t.Fatal(e)
			}
			r := x.(map[string]any)
			log := r["log"].(string)
			if !strings.Contains(log, "Event D242") || strings.Contains(log, "%") || r["offline"] != (mode == "lost") {
				t.Fatal(log)
			}
			switch mode {
			case "data":
				if r["received"] != 4 || !strings.Contains(log, "78,0,0,0") || !strings.Contains(log, "6, 0, 0, 0") {
					t.Fatal(log)
				}
			case "rejected":
				if strings.Count(log, "200A") != 4 {
					t.Fatal(log)
				}
			default:
				if c.tx != 1 {
					t.Fatal("continued after failure")
				}
			}
		})
	}
}
func TestBatteryMacPage(t *testing.T) {
	if !strings.Contains(page, `id="checkBattery"`) || !strings.Contains(page, "0.39.3</small>") || strings.Count(page, "api('batteryTest')") != 1 {
		t.Fatal("missing test panel")
	}
	if dst := os.Getenv("MAC_BATTERY_TEST_HTML"); dst != "" {
		if e := os.WriteFile(dst, []byte(settingsHTML(page)), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
