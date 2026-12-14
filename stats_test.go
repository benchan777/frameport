package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	old := preference
	defer func() { preference = old }()
	preference = filepath.Join(t.TempDir(), "destination")
	for _, mode := range []string{"ok", "checksum", "invalid"} {
		j := newJob()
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

func sampleJPEG(order binary.ByteOrder) []byte {
	b := make([]byte, 82)
	copy(b, "II")
	if order == binary.BigEndian {
		copy(b, "MM")
	}
	put := order.PutUint16
	put32 := order.PutUint32
	put(b[2:], 42)
	put32(b[4:], 8)
	put(b[8:], 2)
	field := func(i int, tag, kind uint16, n, v uint32) {
		put(b[i:], tag)
		put(b[i+2:], kind)
		put32(b[i+4:], n)
		put32(b[i+8:], v)
	}
	field(10, 0x110, 2, 5, 38)
	field(22, 0x8769, 4, 1, 44)
	copy(b[38:], "X-E5")
	put(b[44:], 1)
	field(46, 0xa434, 2, 14, 62)
	copy(b[62:], "XF23mmF2 R WR")
	jpeg := []byte{255, 216, 255, 225, 0, byte(len(b) + 8), 'E', 'x', 'i', 'f', 0, 0}
	return append(jpeg, b...)
}
func TestLensHistory(t *testing.T) {
	dir := t.TempDir()
	jpg := sampleJPEG(binary.LittleEndian)
	raf := make([]byte, 512)
	copy(raf, "FUJIFILMCCD-RAW ")
	binary.BigEndian.PutUint32(raf[84:], 512)
	raf = append(raf, sampleJPEG(binary.BigEndian)...)
	for n, b := range map[string][]byte{"photo.jpg": jpg, "original.RAF": raf, "bad.raf": raf[:87], "other.jpeg": bytes.Replace(jpg, []byte("X-E5"), []byte("X-T5"), 1), "ignore.mov": jpg} {
		if err := os.WriteFile(filepath.Join(dir, n), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, e := lensHistory(dir)
	if e != nil || s.Checked != 4 || len(s.Counts) != 1 || s.Counts["XF23mmF2 R WR"] != 2 {
		t.Fatal(s, e)
	}
	for i := range jpg {
		if readLens(bytes.NewReader(jpg[:i]), false) != "" {
			t.Fatal("accepted truncated segment")
		}
	}
}
