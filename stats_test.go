package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Use the same block generator as settings but require the distinct Vital
// request, notification and acknowledgement sequence.
func bindVital(j *settingsJob, c *fileCamera, visit func(fileEvent)) {
	j.stats = true
	j.canReadLens = true
	c.bind(&j.wire)
	send := j.wire.send
	j.wire.send = func(e fileEvent) {
		visit(e)
		reply := func(b []byte) { e.data = b; j.wire.events <- e }
		switch e.key {
		case lensProduct:
			reply([]byte("XF23mmF2 R WR\x00"))
		case lensFirmware:
			reply([]byte("02.04"))
		case lensSerial:
			reply([]byte("private lens"))
		case "2A19":
			reply([]byte{86})
		case vitalRequest:
			j.wire.events <- fileEvent{kind: "state", key: vitalState, data: shortValue(1)}
			reply(nil)
		case fileResult:
			if u16(e.data) == 1 {
				j.wire.events <- fileEvent{kind: "state", key: fileState, data: []byte{4, 0, 255, 255}}
				reply(nil)
			} else {
				send(e)
			}
		default:
			send(e)
		}
	}
}
func TestCameraReport(t *testing.T) {
	defer func() { config.Lock(); config.lastReport = nil; config.Unlock() }()
	old := preference
	defer func() { preference = old }()
	preference = filepath.Join(t.TempDir(), "destination")
	for _, mode := range []string{"ok", "checksum", "invalid"} {
		j := newJob()
		j.cameraID = "1843CB20-998A-4CE3-AE81-000000000001"
		if mode != "ok" {
			j.cameraID = "1843CB20-998A-4CE3-AE81-000000000002"
		}
		c := fileCamera{mode: mode, separateChecksum: true, data: []byte(`{"body_serial_number":"private","total_shot_count":5027,"rear_curtain_shutter_count":4052,"electronic_shutter_count":"975","flash_count":0,"error_log":["private"]}`)}
		if mode == "invalid" {
			c.data = []byte(`{"body_serial_number":"private"}`)
		}
		var results []uint16
		requests := 0
		bindVital(j, &c, func(e fileEvent) {
			if e.kind != "write" {
				return
			}
			switch e.key {
			case vitalRequest:
				requests++
				if !bytes.Equal(e.data, []byte{2, 0}) {
					t.Fatal("unexpected request")
				}
			case fileResult:
				results = append(results, u16(e.data))
			case blockSize, fileIndex:
			default:
				t.Fatal("unexpected write", e.key)
			}
		})
		config.Lock()
		config.job = j
		config.status = settingsStatus{Busy: true, Stats: true}
		config.Unlock()
		j.ready <- "01.12"
		_, err := j.transfer("Stats", savedSettings{})
		s := configStatus()
		config.Lock()
		config.job = nil
		config.status = settingsStatus{}
		config.Unlock()
		if rememberedCamera() != "1843CB20-998A-4CE3-AE81-000000000001" || strings.Contains(s.Log, j.cameraID) {
			t.Fatal("invalid hint or identifier in diagnostics")
		}
		if requests != 1 {
			t.Fatal("stats request missing")
		}
		if mode != "ok" {
			if err == nil || s.Report != nil || len(results) != 0 {
				t.Fatal("invalid data accepted")
			}
			continue
		}
		if err != nil || len(results) != 2 || results[0] != 1 || results[1] != 3 || j.wire.active {
			t.Fatal("missing report completion", err, results)
		}
		if s.Report == nil || s.Report.Lens != "XF23mmF2 R WR" || s.Report.Counters["electronic_shutter_count"] != 975 || len(s.Report.Counters) != 4 {
			t.Fatal("incorrect report")
		}
		b, _ := json.Marshal(s)
		if strings.Contains(string(b), "private") {
			t.Fatal("raw metadata leaked")
		}
		if _, err := os.Stat(settingsDir()); !os.IsNotExist(err) {
			t.Fatal("stats created a backup")
		}
	}
}

func TestExtendedStats(t *testing.T) {
	defer func() {
		config.Lock()
		config.job = nil
		config.status = settingsStatus{}
		config.lastReport = nil
		config.Unlock()
	}()
	j := newJob()
	c := fileCamera{separateChecksum: true, data: []byte(`{"body_serial_number":"private body","error_log":"private error","total_shot_count":871,"command_dial_push":0,"ok_switch_count":700,"gps_positioning_second":4294967295,"battery_age":{"body":12,"grip":255,"body_L":null},"cmos_cleaning_datetime":"2026-11-26","sensor_dust_check_datetime":"0000-00-00","extra":{"unrecognized":987654321123456789}}`)}
	caps := map[string]uint{lensFirmware: 2, "2A19": 2, lensSerial: 2, bodySerial: 8, resizeRate: 0x10, ssid: 2, "E809256A-915C-4967-92E8-53B7D4CAD213": 2}
	if slices.Contains(readableStats(func(k string) uint { return caps[k] }, false), "2A19") {
		t.Fatal("unexpected optional read on Mac")
	}
	j.extraReads = readableStats(func(k string) uint { return caps[k] }, true)
	if len(j.extraReads) != 3 {
		t.Fatal(j.extraReads)
	}
	j.wire.setupValues = map[string][]byte{loggingSetting: {1, 0, 1, 1, 0, 1, 1, 1, 0, 1, 1, 1, 0}, powerKey: {1, 2}, remoteBootSetting: {1, 0}}
	done := false
	bindVital(j, &c, func(e fileEvent) {
		if e.key == fileResult && u16(e.data) == 3 {
			done = true
		}
		for _, k := range j.extraReads {
			if e.key == k && (!done || e.kind != "read") {
				t.Fatal("optional read out of order")
			}
		}
	})
	config.Lock()
	config.job = j
	config.status = settingsStatus{Stats: true}
	config.Unlock()
	j.ready <- "01.12"
	if _, err := j.transfer("Stats", savedSettings{}); err != nil {
		t.Fatal(err)
	}
	s := configStatus()
	r := s.Report
	if r == nil || r.Device["Lens firmware"] != "02.04" || r.Device["Battery charge"] != "86%" || r.Device["Power switch"] != "On" || r.Logging["Shooting events"] != "On" || r.Device["Remote power-on"] != "On" {
		t.Fatal("device report incomplete")
	}
	if r.Counters["battery_age_body"] != 12 || len(r.Counters) != 4 || len(r.Dates) != 1 || r.FieldCount != 10 {
		t.Fatal(r.Counters, r.Dates, r.FieldCount)
	}
	ordinary, _ := json.Marshal(s)
	if bytes.Contains(ordinary, []byte("private")) || bytes.Contains(ordinary, []byte("unrecognized")) {
		t.Fatal("private value leaked")
	}
	if _, err := action(request{Action: "cameraReportDetails", ID: "stale"}); err == nil {
		t.Fatal("stale report returned")
	}
	full, err := action(request{Action: "cameraReportDetails", ID: r.ReadAt.Format(time.RFC3339Nano)})
	if err != nil {
		t.Fatal(err)
	}
	detail := full.(reportDetails)
	if !strings.Contains(detail.Vital, "987654321123456789") || !strings.Contains(detail.Vital, "private body") || detail.Bluetooth["Lens serial"] != "private lens" {
		t.Fatal("fields lost")
	}
}

func TestOptionalFailures(t *testing.T) {
	j := newJob()
	j.wire.timeout = 10 * time.Millisecond
	j.extraReads = []string{lensFirmware, resizeRate, bodySerial, "2A19"}
	n := 0
	j.wire.send = func(e fileEvent) {
		n++
		switch e.key {
		case lensFirmware:
			e.err = errors.Join(errOptionalRead, errors.New("request declined"))
		case resizeRate:
			e.data = shortValue(1)
		case bodySerial:
			return
		default:
			t.Fatal("read attempted after timeout")
		}
		j.wire.events <- e
	}
	r := &cameraReport{Device: map[string]string{}, private: reportDetails{Bluetooth: map[string]string{}}}
	j.readAdditionalStats(r)
	if n != 3 || r.Device["Transfer size"] != "S" || j.wire.timeout != 10*time.Millisecond {
		t.Fatal(n, r.Device)
	}
}

// Replay the responses seen on firmware 01.12 and model same-link recovery.
// A declined request never starts a file. Reconnection must use fresh queues.
func TestStatsReadiness(t *testing.T) {
	for _, tc := range []struct {
		mode                  string
		connections, requests int
		success               bool
	}{
		{"registration", 2, 1, true}, {"ready", 1, 1, true}, {"lateReady", 1, 1, true}, {"sameLink", 1, 2, true},
		{"reconnect", 2, 3, true}, {"silent", 2, 3, true}, {"noAck", 2, 3, true},
		{"shortSilent", 2, 2, true}, {"lost", 2, 2, true}, {"stillUnavailable", 2, 4, false},
		{"silentThenDeclined", 2, 3, true}, {"silentThenLateReady", 2, 2, true},
		{"unknown", 1, 1, false}, {"badRetry", 1, 2, false}, {"checksum", 1, 1, false},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			old := bluetooth
			defer func() {
				bluetooth = old
				config.Lock()
				config.job = nil
				config.status = settingsStatus{}
				config.lastReport = nil
				config.Unlock()
			}()
			first := newJob()
			first.stats = true
			config.Lock()
			config.job = first
			config.status = settingsStatus{Stats: true, Busy: true}
			config.Unlock()
			connects, ends, files, requests, subscriptions := 0, 0, 0, 0, 0
			bluetooth = func(op string) {
				if op == "settingsEnd" {
					ends++
					return
				}
				if op != "settingsConnect" {
					t.Fatalf("unexpected command %s", op)
				}
				connects++
				config.Lock()
				j := config.job
				config.Unlock()
				if connects > tc.connections || !j.stats || ends != connects-1 {
					t.Fatal("unexpected reconnection")
				}
				if connects == 2 {
					if !j.wire.reconnected || j == first || j.wire.events == first.wire.events || j.matchCamera("unrelated-camera") || j.matchCamera("") {
						t.Fatal("unbound retry")
					}
					// A delayed response on the abandoned session cannot reach this job.
					first.wire.events <- fileEvent{err: errors.New("old response")}
				}
				if !j.matchCamera("test-peripheral") {
					t.Fatal("camera changed")
				}
				if tc.mode == "registration" && connects == 1 {
					j.fail(errToolRegistration)
					return
				}
				payload := []byte(`{"total_shot_count":523,"padding":"` + strings.Repeat("x", 6370) + `"}`)
				c := &fileCamera{separateChecksum: true, mode: tc.mode, data: payload}
				bindVital(j, c, func(e fileEvent) {
					if e.key == fileIndex {
						files++
					}
					if e.key == backupRequest || e.key == restoreRequest {
						t.Fatal("settings request sent")
					}
				})
				send := j.wire.send
				j.wire.send = func(e fileEvent) {
					if e.kind == "subscribe" && (e.key == fileState || e.key == vitalState) {
						subscriptions++
					}
					if e.key == fileResult && u16(e.data) == 1 {
						preview := configStatus().Report
						if preview == nil || preview.Counters["total_shot_count"] != 523 || preview.Device != nil || preview.private.Vital != "" {
							t.Fatal("missing or unsafe early counters")
						}
					}
					if e.key == vitalRequest {
						requests++
						if e.kind != "write" || !bytes.Equal(e.data, shortValue(2)) || files != 0 || subscriptions != 2*connects && !(tc.mode == "registration" && subscriptions == 2) {
							t.Fatal("unexpected stats repeat or subscriptions")
						}
					}
					// Firmware 01.12 trace: the first write is acknowledged
					// without a state, then the recovery link sends state 0.
					if e.key == vitalRequest && (tc.mode == "silentThenDeclined" || tc.mode == "silentThenLateReady") {
						j.wire.events <- e
						if connects == 2 {
							if requests == 2 {
								j.wire.events <- fileEvent{kind: "state", key: vitalState, data: shortValue(0)}
								if tc.mode == "silentThenDeclined" {
									return
								}
							}
							j.wire.events <- fileEvent{kind: "state", key: vitalState, data: shortValue(1)}
						}
						return
					}
					if e.key == vitalRequest && (tc.mode == "stillUnavailable" || connects == 1 && tc.mode != "ready" && tc.mode != "checksum" && !(tc.mode == "sameLink" && requests == 2)) {
						if tc.mode == "shortSilent" {
							j.wire.events <- e
							return
						}
						if requests == 2 {
							switch tc.mode {
							case "noAck":
								return
							case "silent":
								j.wire.events <- e
								return
							case "badRetry":
								j.wire.events <- e
								j.wire.events <- fileEvent{kind: "state", key: vitalState, data: []byte{1}}
								return
							}
						}
						state := uint16(0)
						if tc.mode == "unknown" {
							state = 8
						}
						j.wire.events <- fileEvent{kind: "state", key: vitalState, data: shortValue(state)}
						if tc.mode == "lost" {
							time.AfterFunc(10*time.Millisecond, func() { close(j.wire.lost) })
						}
						if tc.mode == "lateReady" {
							j.wire.events <- fileEvent{kind: "state", key: vitalState, data: shortValue(1)}
						}
						j.wire.events <- e
						return
					}
					send(e)
				}
				j.ready <- "01.12"
			}
			first.run("Camera stats", savedSettings{})
			s := configStatus()
			if s.Busy || s.Failed == tc.success || (s.Report != nil) != tc.success || connects != tc.connections || ends != connects || strings.Contains(s.Log, "test-peripheral") {
				t.Fatalf("attempts %d, ends %d, result %s", connects, ends, s.Message)
			}
			if tc.success && s.Report.Counters["total_shot_count"] != 523 {
				t.Fatal("report lost")
			}
			if requests != tc.requests || strings.Count(s.Log, "Request 2674") != tc.requests || (requests > 1 && tc.mode != "shortSilent" && !strings.Contains(s.Log, "2F6C · state 0")) {
				t.Fatalf("expected %d requests, got %d, log %s", tc.requests, requests, s.Log)
			}
			if tc.mode == "silentThenDeclined" && (!strings.Contains(s.Log, "retry on recovery") || !strings.Contains(s.Log, "No initial 2F6C response")) {
				t.Fatal(s.Log)
			}
			if tc.mode == "stillUnavailable" && !strings.Contains(s.Message, "after reconnecting") {
				t.Fatal(s.Message)
			}
			wantFiles := 0
			if tc.success || tc.mode == "checksum" {
				wantFiles = 1
			}
			if files != wantFiles {
				t.Fatalf("started %d files, expected %d", files, wantFiles)
			}
		})
	}
}

func TestAndroidStatsReadiness(t *testing.T) {
	for _, mode := range []string{"lateReady", "noLens", "stopped", "disconnected", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			j := newJob()
			w := &j.wire
			w.stop = make(chan struct{})
			c := fileCamera{separateChecksum: true, data: []byte(`{"total_shot_count":871}`)}
			bindVital(j, &c, func(fileEvent) {})
			send := w.send
			reads, requests, files := 0, 0, 0
			state := func(n uint16) { w.events <- fileEvent{kind: "state", key: vitalState, data: shortValue(n)} }
			w.send = func(e fileEvent) {
				switch e.key {
				case lensProduct:
					reads++
					if reads == 2 {
						switch mode {
						case "lateReady":
							state(1)
							send(e)
							return
						case "stopped":
							close(w.stop)
						case "disconnected":
							close(w.lost)
						}
					}
					w.events <- e
					return
				case vitalRequest:
					requests++
					if files != 0 || u16(e.data) != 2 {
						t.Fatal("unexpected retry")
					}
					if mode == "noLens" && requests == 3 {
						state(1)
					} else {
						state(0)
					}
					w.events <- e
					return
				case fileIndex:
					files++
				}
				send(e)
			}
			_, err := j.readStats("01.12")
			if reads != 2 {
				t.Fatalf("lens reads %d", reads)
			}
			switch mode {
			case "lateReady", "noLens":
				if err != nil || files != 1 || (mode == "lateReady" && requests != 1) || (mode == "noLens" && requests != 3) {
					t.Fatal(err, files, requests)
				}
			case "stopped":
				if !errors.Is(err, errStatsStopped) || files != 0 {
					t.Fatal(err, files)
				}
			case "disconnected":
				if err == nil || !strings.Contains(err.Error(), "disconnected") || files != 0 {
					t.Fatal(err, files)
				}
			case "unavailable":
				if !errors.Is(err, errStatsNotReady) || requests != 3 || files != 0 {
					t.Fatal(err, requests, files)
				}
			}
		})
	}
}

func TestAndroidStatsStopDuringFile(t *testing.T) {
	j := newJob()
	j.wire.stop = make(chan struct{})
	c := fileCamera{separateChecksum: true, data: []byte(`{"total_shot_count":871}`)}
	cancels := 0
	bindVital(j, &c, func(e fileEvent) {
		if e.key == fileBlock {
			if ok, _ := settingsAction(request{Action: "backupStop"}); ok != true {
				t.Fatal("stop declined")
			}
		}
	})
	send := j.wire.send
	j.wire.send = func(e fileEvent) {
		if e.key == fileResult {
			if u16(e.data) != 2 {
				t.Fatal("unexpected success")
			}
			cancels++
			j.wire.events <- e
			return
		}
		send(e)
	}
	old := bluetooth
	defer func() {
		bluetooth = old
		config.Lock()
		config.job = nil
		config.status = settingsStatus{}
		config.Unlock()
	}()
	bluetooth = func(cmd string) {
		if cmd == "settingsConnect" {
			j.ready <- "01.12"
		}
	}
	config.Lock()
	config.job = j
	config.status = settingsStatus{Stats: true, Busy: true}
	config.Unlock()
	j.run("Stats", savedSettings{})
	s := configStatus()
	if cancels != 1 || s.Busy || s.Failed || !s.Stopped || s.Report != nil {
		t.Fatal(cancels, s)
	}
}
