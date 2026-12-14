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
	m := newMonitor(false).(*macMonitor)
	c := &camera{name: "X-E5", launch: 3, ids: []uint32{17}, battery: m}
	prior := cam
	cam = c
	defer func() { cam = prior }()
	check := func() string {
		x, err := action(request{Action: "diagnostics", Version: version})
		if err != nil || c.tx != 0 {
			t.Fatal("log must not send commands", err, c.tx)
		}
		return x.(string)
	}
	record := func(b []byte) { c.record(time.Now(), 0x1015, []uint32{0xd212}, nil, b, nil) }
	record(words(0xdf000001, 6))
	m.phase("Opening gallery")
	record(words(0xd2420001, 0))
	m.phase("Browsing")
	record([]byte{1, 0, 0x2f, 0xd2, 1, 0, 0})
	record([]byte{0, 0})
	record([]byte{1, 0, 0x42, 0xd2, 11})
	record(append(words(0xd2420001, 11), 0))
	if s := check(); m.reading() != nil || !strings.Contains(s, "short D22F 1 · invalid 2") {
		t.Fatal(s)
	}
	list := make([]byte, 2+65*6)
	list[0] = 65
	copy(list[len(list)-6:], words(0xd242, 0))
	list[len(list)-4] = 11
	record(list)
	if s := check(); !strings.Contains(s, "Browsing · Event D242 = 0x0000000B") || m.last == nil || m.last.Bars != 5 || strings.Contains(s, "%") {
		t.Fatal(s)
	}
	for i := 0; i < 30; i++ {
		record(words(0xd2420001, 10))
	}
	if m.last == nil || m.last.Bars != 4 || len(m.recent) > 24 || newMonitor(false).reading() != nil {
		t.Fatal("stale reading")
	}
}
func TestGalleryBatterySetup(t *testing.T) {
	for _, mode := range []string{"normal", "snapshot", "declined", "no RAW", "lost", "no event"} {
		t.Run(mode, func(t *testing.T) {
			client, srv := net.Pipe()
			defer client.Close()
			defer srv.Close()
			srv.SetDeadline(time.Now().Add(4 * time.Second))
			c := &camera{Conn: client, launch: 3, raw: rawTransfer{Confirmed: mode != "no RAW"}, timing: &galleryTiming{start: time.Now()}, battery: newMonitor(mode != "normal")}
			done := make(chan error, 1)
			go func() { done <- c.setup() }()
			if q, e := frame(srv); e != nil || len(q) != 82 {
				t.Fatal(e)
			}
			b := make([]byte, 82)
			copy(b, words(82, 2))
			copy(b[28:], ratioPacket("X-E5")[1:])
			srv.Write(b)
			tx := uint32(0)
			expect := func(op uint16, arg uint32, write, read []byte, rc uint16) {
				t.Helper()
				tx++
				q, e := frame(srv)
				if e != nil || !bytes.Equal(q, packet(1, op, tx, words(arg))) {
					t.Fatalf("request %d · expected %X %X got %x %v", tx, op, arg, q, e)
				}
				if write != nil {
					data, e := frame(srv)
					if e != nil || !bytes.Equal(data, packet(2, op, tx, write)) {
						t.Fatal("bad write")
					}
				}
				if rc == 0 {
					srv.Close()
					return
				}
				if read != nil {
					srv.Write(packet(2, op, tx, read))
				}
				srv.Write(packet(3, rc, tx, nil))
			}
			expect(0x1002, 1, nil, nil, 0x2001)
			expect(0x1015, 0xd212, nil, words(0xdf000001, 6), 0x2001)
			switch mode {
			case "declined":
				expect(0x1016, 0xdf01, []byte{22, 0}, nil, 0x2005)
			case "snapshot", "lost", "no event":
				expect(0x1016, 0xdf01, []byte{22, 0}, nil, 0x2001)
				expect(0x1015, 0xdf2a, nil, words(3), 0x2001)
				expect(0x1015, 0xd212, nil, []byte{0, 0}, 0x2001)
				expect(0x1016, 0xdf2a, words(3), nil, 0x2001)
				if mode == "lost" {
					expect(0x1015, 0xd212, nil, nil, 0)
					if e := <-done; e == nil || !strings.Contains(e.Error(), "battery check interrupted") {
						t.Fatal(e)
					}
					return
				}
				if mode == "snapshot" {
					expect(0x1015, 0xd212, nil, words(0xd2420001, 11), 0x2001)
				} else {
					for i := 0; i < 3; i++ {
						expect(0x1015, 0xd212, nil, []byte{0, 0}, 0x2001)
					}
				}
				expect(0x1016, 0xdf00, []byte{6, 0}, nil, 0x2001)
			}
			expect(0x1016, 0xdf01, []byte{20, 0}, nil, 0x2001)
			expect(0x1015, 0xdf28, nil, words(3), 0x2001)
			expect(0x1016, 0xdf28, words(3), nil, 0x2001)
			for _, p := range []uint32{0xd226, 0xd227} {
				expect(0x1016, p, []byte{0, 0}, nil, 0x2001)
			}
			expect(0x1015, 0xd244, nil, []byte{0}, 0x2001)
			expect(0x1015, 0xd212, nil, words(0xdf000001, 20), 0x2001)
			if e := <-done; e != nil {
				t.Fatal(e)
			}
			if r := c.battery.reading(); (r != nil) != (mode == "snapshot") || r != nil && (r.Bars != 5 || r.Source != "Before gallery") {
				t.Fatal(r)
			}
			if mode == "snapshot" && (!strings.Contains(c.timing.report(), "6 requests") || c.timing.battery <= 0 || c.timing.ready.IsZero()) {
				t.Fatal(c.timing.report())
			}
			if mode == "no event" && (c.timing.battery < 360*time.Millisecond || len(c.timing.requests) != 8) {
				t.Fatal(c.timing.report())
			}
			if !c.batteryDeadline.IsZero() {
				t.Fatal("battery timeout still active")
			}
			m := c.battery.(*macMonitor)
			if m.current != "Browsing" || c.details[0xdf00] != "20" {
				t.Fatal(m.report())
			}
			c.ids = []uint32{17}
			old := cam
			cam = c
			defer func() { cam = old }()
			go func() { _, e := action(request{Action: "keepAlive", Version: version}); done <- e }()
			expect(0x1015, 0xd212, nil, words(0xd2420001, 10), 0x2001)
			if e := <-done; e != nil || !strings.Contains(m.report(), "Idle heartbeat · Event D242") || m.last == nil || m.last.Bars != 4 {
				t.Fatal(e, m.report())
			}
		})
	}
}
func TestBatteryMacPage(t *testing.T) {
	if !strings.Contains(page, `id="batteryGallery"`) || !strings.Contains(page, "0.39.6</small>") || strings.Contains(page, "liveProbe") || strings.Contains(page, "checkBattery") || strings.Contains(page, "beforeGallery") {
		t.Fatal("unexpected battery UI")
	}
	if dst := os.Getenv("MAC_BATTERY_TEST_HTML"); dst != "" {
		if e := os.WriteFile(dst, []byte(settingsHTML(page)), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
