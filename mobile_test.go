//go:build mobiletest

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMobilePage(t *testing.T) {
	html := mobileHTML()
	for _, needle := range []string{"window.phoneSteps?.(n,detail,state)", "function phoneSteps(n,detail,state)", "phase(2,openError,'failed')",
		"r.Link==='Bluetooth connected'||r.CanStart?1:0", "phase(openError||done?2:1", appVersion + "</small>", "id=\"wifiMeter\"", "id=\"locationPrefs\"", "id=\"geoSwitch\"", "id=\"geoGear\"", "window.releaseGeoForGallery?.()", "Native.geo(", "geoAction", "startMeter(gallery)", "api('wifiSignal')", "Open Wi-Fi settings", "Native.openWifiSettings()", "Fast connect", "Prioritize transfer speed", "prepareCamera(androidSave())", "beginConnection(true,fast)", "option:fast?", "Native.request(", "nativeAction({action", "wireTile(tile,i)", "backupExport", "Import file", "Camera stats", "Release camera Wi-Fi", "default-src 'none'"} {
		if !strings.Contains(html, needle) {
			t.Fatal(needle)
		}
	}
	for _, needle := range []string{"await fetch(", "Prefer fast connect", "in Finder", "Your Mac", "macOS", "Shift-click to select"} {
		if strings.Contains(html, needle) {
			t.Fatal(needle)
		}
	}
	if path := os.Getenv("FRAMEPORT_TEST_HTML"); path != "" {
		if err := os.WriteFile(path, []byte(html), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMobileFeedback(t *testing.T) {
	html := mobileHTML()
	for _, hook := range []string{
		"if(one)feedback('tap')", "if(r.SetupFailed)setupFailed()", "if(run===session){setupFailed();phase(0,e.message,'failed')}",
		"enter(await api('connect'));feedback('success')", "setupFailed();available(true)",
		"if(j.Stage==='manual'&&!j.Busy)setupFailed()", "if(complete)feedback('success');else if(failed&&!cancel)",
		"if(running&&s.Completed)feedback('success')", "if(page!==Math.floor(i/size))feedback('tick')",
		"feedback('tick')\n if(shift&&g.anchor", "feedback(s.active?'on':'off')",
	} {
		if strings.Count(html, hook) != 1 {
			t.Errorf("missing or duplicate Android feedback hook %q", hook)
		}
	}
}

func TestAndroidSettings(t *testing.T) {
	html := mobileHTML()
	if strings.Contains(html, `for="geoSwitch"`) || !strings.Contains(html, `id="geoSwitch" aria-labelledby="geoSwitchTitle"`) {
		t.Fatal("Home location switch must have a non-clickable accessible name")
	}
	for _, obsolete := range []string{"geoDetect", "geoBg", "disableBackground", "Continue in background", "Auto-detect X-E5"} {
		if strings.Contains(html, obsolete) {
			t.Errorf("obsolete location option %s", obsolete)
		}
	}
	for _, id := range []string{"geoSwitchTitle", "settingsHome", "locationLink", "diagnosticLink", "folderLink", "geoLogs", "wakeDetails", "wallpaper", "haptics", "aboutApp"} {
		if strings.Count(html, `id="`+id+`"`) != 1 {
			t.Errorf("missing or duplicate settings control %s", id)
		}
	}
	for _, file := range []string{"android/AndroidManifest.xml", "android/src/Main.java", "android/location.html"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, removed := range []string{"LocationTile", "QS_TILE", "Quick Settings tile", "handleTile"} {
			if bytes.Contains(data, []byte(removed)) {
				t.Errorf("unexpected %s in %s", removed, file)
			}
		}
	}
}

func postDevice(t *testing.T, r deviceReply) {
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	mobileRPC(3, data)
}
func TestMobileGalleryLaunch(t *testing.T) {
	for _, mode := range []string{"quickscan", "fastscan"} {
		t.Run(mode, func(t *testing.T) { runMobileGalleryLaunch(t, mode) })
	}
}
func runMobileGalleryLaunch(t *testing.T, mode string) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	l := &phoneLink{ctx: ctx, id: sequence.Add(1), cancel: cancel, controls: make(chan string, 1), apUpdates: make(chan []byte, 2)}
	l.trace.started = time.Now()
	phoneBLE.Store(l)
	defer func() { cancel(); phoneBLE.Store(nil); update(radio{}); launchMode.Store(0) }()
	fast := mode == "fastscan"
	if !fast {
		l.controls <- "autowifi"
	}
	opened, returned := false, false
	done := make(chan error, 1)
	go func() { done <- l.run(mode) }()
	didRAW, launched := false, false
	for {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			radioLock.Lock()
			s := status
			radioLock.Unlock()
			if returned != fast || !launched || s.Network != "FUJIFILM-X-E5" || !s.RAW.Confirmed || s.Key != "sample12" {
				t.Fatal(s)
			}
			return
		case q := <-outbox:
			r := deviceReply{ID: q.ID}
			if q.Session != l.id {
				t.Fatal(q)
			}
			switch q.Op {
			case "prepareWifi":
				if !fast || opened || didRAW {
					t.Fatal("unexpected settings handoff")
				}
				opened = true
			case "wifiReturn":
				if !opened || !launched || !didRAW {
					t.Fatal("background setup did not complete")
				}
				radioLock.Lock()
				premature := status.Network != "" || status.CanStart
				radioLock.Unlock()
				if premature {
					t.Fatal("join exposed before return")
				}
				returned = true
			case "connect":
				if (q.Key == "fast") != fast {
					t.Fatal("unexpected fast connect flag")
				}
				r.Props = map[string]uint{client: 8, identity: 10, appInfo: 8, ssid: 2, pass: 2, ap: 18, transfer: 18, rafSetting: 8, launch: 8}
				r.Key = settingsService
			case "read":
				switch q.Key {
				case identity:
					r.Data = words(1234)
				case ssid:
					r.Data = []byte("FUJIFILM-X-E5\x00")
				case pass:
					r.Data = []byte("sample12")
				case ap:
					r.Data = shortValue(0x8000)
				}
			case "write":
				switch q.Key {
				case identity:
					if u32(q.Data) != 0x200004d2 {
						t.Fatal("pairing reply")
					}
				case rafSetting:
					didRAW = bytes.Equal(q.Data, []byte{1})
				case launch:
					if !didRAW || !bytes.Equal(q.Data, []byte{3, 0}) {
						t.Fatal("Wi-Fi before RAW")
					}
					launched = true
					postDevice(t, deviceReply{Session: l.id, Key: ap, Data: shortValue(0x8001)})
				}
			case "galleryReady":
				continue
			case "subscribe", "findQuick":
			default:
				t.Fatal(q)
			}
			postDevice(t, r)
		}
	}
}

func TestMobileSettingsNotifications(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	job := newJob()
	l := &phoneLink{ctx: ctx, cancel: cancel, id: sequence.Add(1), job: job, props: map[string]uint{"2A26": 2, backupRequest: 8, backupState: 32, restoreState: 32, restoreRequest: 8, fileBlock: 10, fileState: 16, fileIndex: 8, fileInfo: 10, blockSize: 8, fileResult: 8}}
	phoneBLE.Store(l)
	defer func() { cancel(); phoneBLE.Store(nil) }()
	dev := fileCamera{data: bytes.Repeat([]byte{42}, 361), separateChecksum: true}
	fake := newJob()
	dev.bind(&fake.wire)
	go l.settings()
	done := make(chan error, 1)
	go func() {
		select {
		case <-job.ready:
		case <-ctx.Done():
			return
		}
		data, err := job.wire.receive()
		if err == nil {
			err = job.wire.finish()
		}
		if err == nil {
			err = job.wire.transmit(data)
		}
		done <- err
	}()
	for {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			if dev.finished != 2 || !bytes.Equal(dev.data, dev.uploaded) {
				t.Fatal("round trip")
			}
			return
		case q := <-outbox:
			if q.Key == "2A26" {
				postDevice(t, deviceReply{ID: q.ID, Data: []byte("01.12")})
				continue
			}
			fake.wire.send(fileEvent{kind: q.Op, key: q.Key, data: q.Data})
			for len(fake.wire.events) > 0 {
				e := <-fake.wire.events
				if e.kind == "state" {
					postDevice(t, deviceReply{Session: l.id - 1, Key: e.key, Data: []byte{0, 0}})
					postDevice(t, deviceReply{Session: l.id, Key: e.key, Data: e.data})
				} else {
					postDevice(t, deviceReply{ID: q.ID, Data: e.data})
				}
			}
		}
	}
}

func TestAndroidImportReleasesLockOnError(t *testing.T) {
	old := cam
	cam = nil
	defer func() { cam = old }()
	if _, err := phoneAction(request{Action: "import"}); err == nil {
		t.Fatal("expected disconnected import to fail")
	}
	for _, state := range []int64{1, 0} {
		select {
		case c := <-outbox:
			if c.Op != "wifiPerformance" || c.Session != state {
				t.Fatalf("expected performance state %d, got %s %d", state, c.Op, c.Session)
			}
		case <-time.After(time.Second):
			t.Fatal("missing performance request")
		}
	}
}

func TestMobileSavedJoin(t *testing.T) {
	old := mobileNetwork.Swap(0)
	defer mobileNetwork.Store(old)
	for _, ok := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		done := make(chan joinState, 1)
		var stages []string
		go func() {
			done <- mobileJoin(ctx, joinTarget{"camera", "password", "192.168.0.1"}, func(stage, msg string) { stages = append(stages, stage) })
		}()
		select {
		case <-ctx.Done():
			t.Fatal("no device call")
		case q := <-outbox:
			if q.Op != "join" || q.Host != "192.168.0.1" || q.Text != "camera" || q.Key != "password" {
				t.Fatal("missing join parameters")
			}
			r := deviceReply{ID: q.ID, Key: "saved", Text: "Android Save · already saved"}
			if ok {
				r.Network = 234
			} else {
				r.Error = "Select camera manually."
			}
			postDevice(t, r)
		}
		s := <-done
		cancel()
		if len(stages) != 2 || stages[1] != "Android Save · already saved" {
			t.Fatalf("missing Android diagnostics %v", stages)
		}
		if ok && (s.Stage != "joined" || mobileNetwork.Load() != 234) || !ok && (s.Stage != "manual" || mobileNetwork.Load() != 0) {
			t.Fatal(s)
		}
		if len(outbox) != 0 {
			t.Fatal("unexpected retry or release")
		}
	}
}

func TestImportAndDiagnosticControls(t *testing.T) {
	for name, body := range map[string]string{"Mac": settingsHTML(page), "Android": mobileHTML()} {
		t.Run(name, func(t *testing.T) {
			for _, control := range []string{`id="stopNow"`, `id="copyTransfer"`, `id="diag"`, `id="joinDebug"`, `id="backupDebug"`, `id="statsDetails"`, "api('stopImport'"} {
				if strings.Count(body, control) != 1 {
					t.Errorf("expected one %s", control)
				}
			}
			for _, removed := range []string{`id="cancel"`, "$('cancel')", "Stop after photo", "compareDiag", "copyComparison", "XApp diagnostics", "'compare'"} {
				if strings.Contains(body, removed) {
					t.Errorf("unexpected %s", removed)
				}
			}
		})
	}
}

func TestMobileSignalUsesCameraRoute(t *testing.T) {
	old := mobileNetwork.Swap(234)
	defer mobileNetwork.Store(old)
	s := &signalTarget{route: 234, version: 24}
	for _, changed := range []bool{false, true} {
		done := make(chan signalReading, 1)
		go func() { done <- mobileSignal(s) }()
		select {
		case q := <-outbox:
			if q.Op != "wifiSignal" || q.Network != 234 || q.Key != "" || q.Text != "" {
				t.Fatal("wrong signal target")
			}
			if changed {
				mobileNetwork.Store(456)
			}
			postDevice(t, deviceReply{ID: q.ID, DBM: -63, Text: "RSSI -63 dBm"})
		case <-time.After(2 * time.Second):
			t.Fatal("signal request missing")
		}
		got := <-done
		if changed && got.DBM != 0 || !changed && got.DBM != -63 {
			t.Fatal(got)
		}
	}
	if mobileSignal(s).DBM != 0 || len(outbox) != 0 {
		t.Fatal("sampled a different network")
	}
}

func TestMobileJoinHistory(t *testing.T) {
	oldDriver, oldNet := joinDriver, mobileNetwork.Swap(0)
	start := time.Now()
	oldScan := galleryScan.Swap(&start)
	defer func() {
		joinDriver = oldDriver
		mobileNetwork.Store(oldNet)
		galleryScan.Store(oldScan)
		update(radio{})
	}()
	joinDriver = mobileJoin
	update(radio{Network: "Test-camera", Key: "fictional-key"})
	for _, success := range []bool{false, true} {
		if _, err := phoneAction(request{Action: "joinWiFi", Token: status.Epoch, IP: "192.168.0.1"}); err != nil {
			t.Fatal(err)
		}
		select {
		case q := <-outbox:
			if q.Op != "join" {
				t.Fatal(q.Op)
			}
			r := deviceReply{ID: q.ID, Key: "saved", Text: "Android Save · already saved"}
			if !success {
				r.Error = "Select camera manually."
			} else {
				r.Network = 234
				r.Text = "verified session"
			}
			postDevice(t, r)
		case <-time.After(2 * time.Second):
			t.Fatal("join not requested")
		}
		nativeJoin.Lock()
		nativeJoin.Unlock()
	}
	log := status.Join.Log
	for _, want := range []string{"Android Save", "Select camera manually.", "manual retry", "verified session", "since Bluetooth scan", "Wi-Fi total · joined"} {
		if !strings.Contains(log, want) {
			t.Fatal(log)
		}
	}
	if strings.Contains(log, "fictional-key") || strings.Contains(log, "Test-camera") {
		t.Fatal("logged credentials")
	}
}

func TestAndroidStandbyMeasurementWithoutDiagnostics(t *testing.T) {
	off := diagnosticsOff.Swap(true)
	defer diagnosticsOff.Store(off)
	mobileNotice(deviceReply{Key: "intervalBegin"})
	for i := 1; i <= 4; i++ {
		mobileNotice(deviceReply{Key: "intervalAd", Text: startupRED, DBM: -60, Elapsed: int64(i) * 500000000, Data: []byte{1, 0, 0, 0, 0, 0, 0}})
	}
	mobileNotice(deviceReply{Key: "intervalEnd", Text: "Measurement complete"})
	v := bleSnapshot(true)
	if v.Count != 4 || v.Running || !strings.Contains(v.Details, "Median 500.0 ms") || !strings.Contains(v.Details, "-60 dBm") {
		t.Fatal(v)
	}
}

func TestAndroidWakeSignalIsolation(t *testing.T) {
	l := &phoneLink{id: sequence.Add(1)}
	phoneBLE.Store(l)
	defer func() { phoneBLE.Store(nil); setBLESignal(0) }()
	mobileNotice(deviceReply{Session: l.id, Key: "signal", DBM: -53})
	mobileNotice(deviceReply{Session: l.id - 1, Key: "signal", DBM: -110})
	if bleSnapshot(false).DBM != -53 {
		t.Fatal("stale signal")
	}
}

func TestAndroidZeroMatchIntervalLog(t *testing.T) {
	off := diagnosticsOff.Swap(true)
	defer diagnosticsOff.Store(off)
	mobileNotice(deviceReply{Key: "intervalBegin"})
	for i := 0; i < 44; i++ {
		mobileNotice(deviceReply{Key: "intervalDetail", Text: "no startup service"})
	}
	mobileNotice(deviceReply{Key: "intervalEnd", Text: "Measurement complete\nScan callbacks 54 · paired address 44"})
	v := bleSnapshot(true)
	if v.Running || v.Count != 0 || !strings.Contains(v.Details, "paired address 44") || strings.Count(v.Details, "no startup service") != 40 || !strings.Contains(v.Result, "Scan callbacks 54") {
		t.Fatal(v)
	}
	mobileNotice(deviceReply{Key: "intervalBegin"})
	mobileNotice(deviceReply{Key: "intervalEnd", Text: "Measurement complete\nScan callbacks 0"})
	if strings.Contains(intervalLog(), "no startup service") || !strings.Contains(intervalLog(), "Scan callbacks 0") {
		t.Fatal(intervalLog())
	}
}

func TestWakeRegistrationDelay(t *testing.T) {
	for _, tc := range []struct {
		fresh   bool
		mtu, ms int
	}{
		{true, 255, 300}, {false, 255, 800}, {true, 23, 2000}, {false, 23, 2000}, {true, 0, 2000},
	} {
		if got := defaultWakePolicy.registrationDelay(tc.fresh, tc.mtu); got != time.Duration(tc.ms)*time.Millisecond {
			t.Errorf("case %+v got %v", tc, got)
		}
	}
}

func TestWakeRecovery(t *testing.T) {
	for _, tc := range []string{"bootStop", "sleep", "recover", "stop", "exhaust", "small", "changed", "direct"} {
		t.Run(tc, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			l := &phoneLink{ctx: ctx, cancel: cancel, id: sequence.Add(1)}
			l.trace.started = time.Now()
			phoneBLE.Store(l)
			off := diagnosticsOff.Swap(false)
			beginWakeLog()
			defer func() { cancel(); phoneBLE.Store(nil); update(radio{}); diagnosticsOff.Store(off) }()
			p := wakePolicy{registration: 180 * time.Millisecond, backoff: time.Millisecond}
			done := make(chan error, 1)
			l.wake.sleeping = tc == "sleep"
			go func() { done <- l.registerCamera("fast", tc != "direct", p) }()
			boots := 0
			connects, resets, registered := 0, 0, 0
			timeout := time.After(3 * time.Second)
			for {
				select {
				case <-timeout:
					t.Fatal("recovery stalled")
				case err := <-done:
					log := wakeReport()
					if strings.Contains(log, "private-target") {
						t.Fatal("device identifier in log")
					}
					if (tc == "direct" && boots != 0) || (tc != "direct" && boots != 1) {
						t.Fatal(boots)
					}
					switch tc {
					case "bootStop":
						if err != context.Canceled || connects != 0 {
							t.Fatal(err, log)
						}
					case "sleep":
						if err != nil || connects != 2 || resets != 1 || registered != 1 || l.wake.origin != "sleep" || !strings.Contains(log, "GATT 133") {
							t.Fatal(err, log)
						}
					case "recover", "small":
						if err != nil || registered != 1 || l.wake.origin != "explicit" || !strings.Contains(log, "Registration · write 85B9") {
							t.Fatal(err, log)
						}
						if tc == "recover" && (connects != 3 || resets != 2 || !strings.Contains(log, "(147)") || !strings.Contains(log, "deadline exceeded")) {
							t.Fatal(log)
						}
						if tc == "small" && (connects != 1 || resets != 0) {
							t.Fatal(log)
						}
					case "stop":
						if err != context.Canceled || connects != 1 || resets != 1 {
							t.Fatal(err, log)
						}
					case "exhaust":
						if err == nil || connects != 3 || resets != 3 {
							t.Fatal(err, log)
						}
					case "changed":
						if err != errWakeIdentity || connects != 2 || registered != 0 {
							t.Fatal(err, log)
						}
					case "direct":
						if err == nil || connects != 1 || resets != 0 {
							t.Fatal(err, log)
						}
					}
					return
				case q := <-outbox:
					if q.Session != l.id {
						t.Fatal(q)
					}
					r := deviceReply{ID: q.ID}
					switch q.Op {
					case "wakeBoot":
						boots++
						if tc == "bootStop" {
							cancel()
							continue
						}
						r.Text = "normal advertisement"
						if tc == "recover" {
							r.Text = "no normal advertisement within 8 s"
						}
					case "connect":
						connects++
						if tc == "exhaust" || connects == 1 && tc != "small" && tc != "changed" && tc != "sleep" {
							r.Error = "Bluetooth disconnected (147)."
							break
						}
						r.Path = "startup"
						r.Text = "private-target"
						r.MTU = 23
						if connects == 3 || tc == "sleep" && connects == 2 {
							r.MTU = 255
						}
						if tc == "changed" && connects == 2 {
							r.Text = "other"
						}
						r.Props = map[string]uint{identity: 10, client: 8, appInfo: 8}
					case "write":
						if tc == "sleep" && connects == 1 {
							r.Error = "GATT 133 on 85B9"
						}
						if tc == "recover" && connects == 2 {
							continue
						}
						if tc == "changed" {
							r.Error = "lost link"
						}
					case "read":
						r.Data = words(1234)
					case "wakeReset":
						resets++
					case "wakeRegistered":
						registered++
					default:
						t.Fatal(q.Op)
					}
					postDevice(t, r)
					if q.Op == "wakeReset" && tc == "stop" {
						cancel()
					}
				}
			}
		})
	}
}

func TestAndroidBluetoothDialogs(t *testing.T) {
	html := mobileHTML()
	// Check the Android bindings against the shared template, including the
	// existing cancellation boundary and ticketed restore confirmation.
	for _, binding := range []string{
		"renderDeviceTask('backup',s)", "renderDeviceTask('stats',s)",
		"setDeviceBusy('backup',on)", "setDeviceBusy('stats',on)",
		"$('cameraLogs').append($('backupDebug'),$('statsDetails'))",
		"$('statsStop').hidden=s.Stage!=='Connecting'",
		"$('backupStop').hidden=s.Stage!=='Connecting'",
		"await api(id,0,{ticket})",
	} {
		if !strings.Contains(html, binding) {
			t.Errorf("missing Android dialog binding %q", binding)
		}
	}
	for _, old := range []string{"$('backupAmount').textContent=s.Bytes", "$('backupNote').textContent=s.Message", "$('backupLog').textContent=s.Stats?"} {
		if strings.Contains(html, old) {
			t.Errorf("shared renderer overwrites Android task state: %s", old)
		}
	}
}

func TestPhoneAfterRelease(t *testing.T) {
	defer diagnosticsOff.Store(diagnosticsOff.Swap(false))
	beginWakeLog()
	for _, flag := range []byte{1, 0} {
		phoneObservation(deviceReply{Key: "standbyAd", Text: startupRED, Data: []byte{1, 0, 0, 0, 0, 0, flag}, Elapsed: 37824000000})
	}
	for _, want := range []string{"Sleep observed · physical switch ON", "Standby observed · physical switch OFF", "37.824 s since scan start"} {
		if !strings.Contains(wakeReport(), want) {
			t.Fatal(wakeReport())
		}
	}
}

func TestPhoneGallery(t *testing.T) {
	html := mobileHTML()
	for _, id := range []string{"photoBar", "selectionCount", "photoFolderName", "folderName", "photoBT", "photoWifi", "photoPages", "dateChip", "photoDock", "importSheet", "importPanel", "stopNow", "save", "select", "clear", "diag"} {
		if strings.Count(html, `id="`+id+`"`) != 1 {
			t.Errorf("missing or duplicate gallery control %s", id)
		}
	}
	for _, hook := range []string{"renderPhotoBar(pending)\n for(const tile", "return galleryBack()", "if(!busy)$('dismissImport').click()", "wireTile(tile,i)", "sheet.showModal()", "$('photoDock').append($('save'))"} {
		if !strings.Contains(html, hook) {
			t.Errorf("missing Android gallery behavior %s", hook)
		}
	}
}
