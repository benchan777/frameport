package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Simulate the two independent CoreBluetooth callback streams, deliberately
// delivering some file notifications before the triggering operation completes.
type fileCamera struct {
	data, uploaded    []byte
	offset            int
	mode              string
	restore, finished int
}

func (c *fileCamera) bind(w *settingsWire) {
	w.timeout = 100 * time.Millisecond
	w.send = func(op fileEvent) {
		emit := func(k string, v byte) { w.events <- fileEvent{kind: "state", key: k, data: []byte{v, 0, 0, 0}} }
		reply := func(b []byte) { w.events <- fileEvent{kind: op.kind, key: op.key, data: b} }
		if op.kind == "subscribe" || op.kind == "unsubscribe" {
			reply(nil)
			return
		}
		switch op.key {
		case backupRequest, restoreRequest:
			k := backupState
			if op.key == restoreRequest {
				k = restoreState
				c.restore++
			}
			v := byte(1)
			if c.mode == "busy" {
				v = 0
			}
			w.events <- fileEvent{kind: "state", key: k, data: []byte{v, 0}}
		case fileIndex:
			if c.restore == 0 {
				emit(fileState, 1)
			}
		case fileBlock:
			if op.kind == "read" {
				if c.mode == "disconnect" {
					close(w.lost)
					return
				}
				if c.mode == "timeout" {
					return
				}
				off := c.offset
				end := min(off+120, len(c.data))
				b := make([]byte, 6)
				le.PutUint16(b, uint16(off/120))
				b = append(b, c.data[off:end]...)
				if end == len(c.data) {
					b[0] = 255
					b[1] = 255
					var s int
					for _, v := range c.data {
						s += int(v)
					}
					if c.mode == "checksum" {
						s++
					}
					b = append(b, byte(s), byte(s>>8))
					emit(fileState, 3)
				} else {
					emit(fileState, 2)
				}
				if c.mode == "sequence" {
					b[0] = 28
				}
				le.PutUint32(b[2:], uint32(len(b)-6))
				c.offset = end
				reply(b)
				return
			}
			if c.mode == "dropRestore" {
				close(w.lost)
				return
			}
			if c.mode == "early" {
				emit(fileState, 3)
				break
			}
			n := int(le.Uint32(op.data[2:]))
			if le.Uint16(op.data) == 65535 {
				n -= 2
				emit(fileState, 3)
			} else {
				emit(fileState, 2)
			}
			c.uploaded = append(c.uploaded, op.data[6:6+n]...)
		case fileInfo:
			if op.kind == "read" {
				b := make([]byte, 44)
				copy(b, "backup.dat")
				le.PutUint32(b[40:], uint32(len(c.data)))
				if c.mode == "size" {
					b[40]++
				}
				reply(b)
				return
			}
			if !bytes.HasPrefix(op.data, []byte("backup.dat\x00")) {
				panic("missing file header")
			}
			emit(fileState, 1)
		case fileResult:
			if bytes.Equal(op.data, []byte{3, 0}) {
				c.finished++
			}
		}
		reply(nil)
	}
}
func TestSettingsPackets(t *testing.T) {
	for _, n := range []int{1, 119, 120, 121, 240, 241, 64011} {
		j := newJob()
		c := fileCamera{data: bytes.Repeat([]byte{233}, n)}
		c.bind(&j.wire)
		data, e := j.wire.receive()
		if e != nil || !bytes.Equal(c.data, data) {
			t.Fatal(n, e)
		}
		if e = j.wire.finish(); e != nil {
			t.Fatal(e)
		}
		if e = j.wire.transmit(data); e != nil || c.finished != 2 || !bytes.Equal(c.uploaded, data) {
			t.Fatal(n, e)
		}
	}
	data := []byte{1, 2, 255}
	if !bytes.Equal(restoreBlock(data, 0, 258), []byte{255, 255, 5, 0, 0, 0, 1, 2, 255, 2, 1, 2, 1}) {
		t.Fatal("final block")
	}
	if b := restoreBlock(make([]byte, 121), 0, 0); len(b) != 128 || b[2] != 120 || u16(b) != 0 {
		t.Fatal("nonfinal block")
	}
}
func TestSettingsFailures(t *testing.T) {
	for _, mode := range []string{"checksum", "disconnect", "size", "timeout", "busy", "sequence", "early", "dropRestore"} {
		c := fileCamera{data: make([]byte, 241), mode: mode}
		j := newJob()
		c.bind(&j.wire)
		var e error
		if mode == "early" || mode == "dropRestore" {
			e = j.wire.transmit(c.data)
		} else {
			_, e = j.wire.receive()
		}
		if e == nil || c.finished > 0 {
			t.Fatal(mode, e)
		}
	}
}
func TestSettingsLibrary(t *testing.T) {
	old := preference
	defer func() { preference = old }()
	preference = filepath.Join(t.TempDir(), "destination")
	if err := saveSettings("Test", "1.20", []byte("settings payload")); err != nil {
		t.Fatal(err)
	}
	list, e := listBackups()
	if e != nil || len(list.Items) != 1 {
		t.Fatal(list, e)
	}
	id := list.Items[0].ID
	if _, err := loadBackup("../" + id); err == nil {
		t.Fatal("unsafe path")
	}
	path := filepath.Join(settingsDir(), id+".fpbackup")
	st, _ := os.Stat(path)
	if st.Mode().Perm()&0077 != 0 {
		t.Fatal("file permissions")
	}
	if _, err := settingsAction(request{Action: "backupRename", ID: id, Name: "Travel"}); err != nil {
		t.Fatal(err)
	}
	b, e := loadBackup(id)
	if b.Name != "Travel" || e != nil {
		t.Fatal(e)
	}
	b.Data[0]++
	bad, _ := json.Marshal(b)
	if e = os.WriteFile(path, bad, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = loadBackup(id); e == nil {
		t.Fatal("tampered file accepted")
	}
	list, e = listBackups()
	if e != nil || len(list.Items) > 0 || list.Unreadable != 1 {
		t.Fatal(list, e)
	}
}
func TestSettingsSafetyCopy(t *testing.T) {
	old := preference
	defer func() { preference = old }()
	for _, mode := range []string{"backupConfirm", "backupCancel", "mismatch", "checksum"} {
		preference = filepath.Join(t.TempDir(), "preference")
		j := newJob()
		c := fileCamera{data: []byte("current settings"), mode: mode}
		c.bind(&j.wire)
		config.Lock()
		config.status = settingsStatus{Busy: true}
		config.job = j
		config.Unlock()
		target := savedSettings{backupEntry: backupEntry{ID: "test", Firmware: "1.20"}, Data: []byte("previous settings")}
		fw := "1.20"
		if mode == "mismatch" {
			fw = "1.10"
		}
		j.ready <- fw
		out := make(chan error, 1)
		go func() { _, e := j.transfer("test", target); out <- e }()
		if mode == "backupConfirm" || mode == "backupCancel" {
			deadline := time.Now().Add(time.Second)
			for !configStatus().Confirm && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			s := configStatus()
			if !s.Confirm || c.restore != 0 {
				t.Fatal(mode, s)
			}
			list, e := listBackups()
			if e != nil || len(list.Items) != 1 {
				t.Fatal("no safety copy")
			}
			b, e := loadBackup(list.Items[0].ID)
			if e != nil || !bytes.Equal(b.Data, c.data) {
				t.Fatal("wrong safety copy")
			}
			if _, e = settingsAction(request{Action: mode, Ticket: "stale"}); e == nil {
				t.Fatal("stale ticket accepted")
			}
			if _, e = settingsAction(request{Action: mode, Ticket: s.Ticket}); e != nil {
				t.Fatal(e)
			}
		}
		if e := <-out; (e != nil) != (mode == "mismatch" || mode == "checksum") {
			t.Fatal(mode, e)
		}
		if mode == "backupConfirm" {
			if !bytes.Equal(c.uploaded, target.Data) {
				t.Fatal(mode)
			}
		} else if c.restore != 0 {
			t.Fatal("unconfirmed write", mode)
		}
		config.Lock()
		config.job = nil
		config.status = settingsStatus{}
		config.Unlock()
	}
}

func TestBackupListDuringPhotoTransfer(t *testing.T) {
	oldPreference, oldCamera := preference, cam
	defer func() { preference, cam = oldPreference, oldCamera }()
	preference = filepath.Join(t.TempDir(), "destination")
	if err := saveSettings("Travel", "1.20", []byte("camera settings")); err != nil {
		t.Fatal(err)
	}
	cam = &camera{}
	// An active photo download holds the camera lock for the whole file.
	lock.Lock()
	done := make(chan error, 1)
	go func() {
		result, err := action(request{Action: "backupList"})
		if err == nil && len(result.(backupLibrary).Items) != 1 {
			t.Error("missing saved backup")
		}
		done <- err
	}()
	select {
	case err := <-done:
		lock.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		lock.Unlock()
		<-done
		t.Fatal("library waited for the photo transfer")
	}
	items, err := listBackups()
	if err != nil || len(items.Items) != 1 {
		t.Fatal("expected one saved backup")
	}
	for _, op := range []string{"backupCreate", "backupPrepare"} {
		_, err := action(request{Action: op, ID: items.Items[0].ID, Name: "New"})
		if err == nil || err.Error() != "disconnect the photo session first" {
			t.Fatalf("%s during gallery session returned %v", op, err)
		}
	}
}

func TestSettingsConnectionSetup(t *testing.T) {
	// Only register characteristics that the device actually offers.
	caps := map[string]uint{ap: 0x12, transfer: 0x22, loggingSetting: 0x10, remoteBootSetting: 2, powerKey: 2, ssid: 0x12}
	w := &newJob().wire
	w.setup = settingsSetup(func(k string) uint { return caps[k] })
	w.timeout = time.Second
	got := []string{}
	w.send = func(op fileEvent) {
		got = append(got, op.kind+" "+op.key[:4])
		if op.kind == "read" {
			op.data = shortValue(0)
		}
		w.events <- op
	}
	if err := w.prepare(); err != nil {
		t.Fatal(err)
	}
	want := []string{"subscribe A68E", "subscribe BD17", "read BD17", "read A68E", "read F90F", "read 7170", "subscribe BF6D", "subscribe 7582"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestBackupReadiness(t *testing.T) {
	for _, mode := range []string{"normal", "missed", "silent", "declined", "disconnected", "failedSubscription"} {
		t.Run(mode, func(t *testing.T) {
			w := &newJob().wire
			w.probeAfter = time.Millisecond
			w.timeout = 150 * time.Millisecond
			var requests, probes, fileWrites int
			w.send = func(op fileEvent) {
				switch op.kind {
				case "subscribe":
					if mode == "failedSubscription" && op.key == backupState {
						op.err = errors.New("subscription rejected")
					}
					w.events <- op
				case "write":
					if op.key == backupRequest {
						if !bytes.Equal(op.data, []byte{1, 0}) {
							t.Fatal("bad request")
						}
						requests++
						w.events <- op
						if mode == "normal" {
							w.events <- fileEvent{kind: "state", key: backupState, data: shortValue(1)}
						}
					} else {
						if op.key != blockSize && op.key != fileIndex {
							t.Fatal(op.key)
						}
						fileWrites++
						w.events <- op
					}
				case "probe":
					probes++
					if op.key != backupState || requests != 1 {
						t.Fatal(op)
					}
					switch mode {
					case "missed":
						w.events <- fileEvent{kind: "state", key: backupState, data: shortValue(1)}
					case "declined":
						w.events <- fileEvent{kind: "state", key: backupState, data: shortValue(0)}
					case "disconnected":
						close(w.lost)
					}
				default:
					t.Fatal(op)
				}
			}
			err := w.begin(false)
			if mode == "failedSubscription" {
				if err == nil || requests+probes+fileWrites != 0 {
					t.Fatal("request after rejected subscription")
				}
				return
			}
			if requests != 1 || probes > 1 || (probes == 0) != (mode == "normal") {
				t.Fatal(requests, probes)
			}
			if mode == "normal" || mode == "missed" {
				if err != nil || fileWrites != 2 {
					t.Fatal(err, fileWrites)
				}
			} else if err == nil || fileWrites != 0 || w.active {
				t.Fatal("file transfer without approval")
			}
		})
	}
}
