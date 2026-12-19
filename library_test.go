package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func libraryInfo(name, stamp string, size uint32) []byte {
	b := append(make([]byte, 52), ptpASCII(name)...)
	le.PutUint32(b[8:], size)
	return append(b, ptpASCII(stamp)...)
}
func TestLibraryHistoryAndPairing(t *testing.T) {
	old := preference
	defer func() { preference = old }()
	preference = filepath.Join(t.TempDir(), "prefs")
	c := camera{name: "X-E5", ids: []uint32{50, 51, 52, 53}}
	const stamp = "20261215T100012"
	for i, name := range []string{"DSCF0001.JPG", "DSCF0001.RAF", "DSCF0002.jpeg", "DSCF0003.MOV"} {
		c.identify(c.ids[i], name, libraryInfo(name, stamp, 4096))
	}
	m := c.library[51]
	if c.imported(m.key) || !c.recordCopy(m.key, m.Name, 4096, folderKey("test")) || !c.recordCopy(m.key, m.Name, 4096, folderKey("test")) {
		t.Fatal("record")
	}
	b, e := os.ReadFile(c.historyPath())
	if e != nil || bytes.Count(b, []byte("\n")) != 1 {
		t.Fatal("history contents")
	}
	other := camera{name: "X-E5"}
	if !other.imported(other.identify(4, m.Name, libraryInfo(m.Name, stamp, 4096)).key) {
		t.Fatal("handle changed")
	}
	for _, info := range [][]byte{nil, libraryInfo(m.Name, "20261216T100012", 4096), libraryInfo(m.Name, stamp, 123)} {
		if other.imported(other.identify(4, m.Name, info).key) {
			t.Fatal("false duplicate")
		}
	}
	for mode, n := range map[string]int{"All": 3, "RAW": 1, "JPEG": 2, "Prefer RAW": 2, "Pairs": 2} {
		v, e := c.catalogue(request{Option: mode})
		if e != nil {
			t.Fatal(e)
		}
		rows := v.(map[string]any)["rows"].([]libraryItem)
		if len(rows) != n {
			t.Fatal(mode, rows)
		}
		if mode == "Pairs" && (rows[0].Index != 1 || rows[0].Pair == nil || rows[0].Pair.Index != 0) {
			t.Fatal("partial pair")
		}
	}
	x := c.library[50]
	x.stamp = ""
	if len(project([]libraryItem{m, x}, "Pairs")) != 2 {
		t.Fatal("ambiguous pair")
	}
	if len(project([]libraryItem{m, m, c.library[50]}, "Pairs")) != 3 {
		t.Fatal("ambiguous group")
	}
	if _, e := c.catalogue(request{Indices: []int{999}}); e == nil {
		t.Fatal("stale selection")
	}
}
func TestDateDirectory(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 2; i++ {
		path, e := datedFolder(root, "2024-02-29")
		if e != nil || path != filepath.Join(root, "2024", "2024-02-29") {
			t.Fatal(path, e)
		}
	}
	for _, day := range []string{"2025-02-29", "../other", ""} {
		if _, e := datedFolder(root, day); e == nil {
			t.Fatal(day)
		}
	}
	if e := os.Symlink(t.TempDir(), filepath.Join(root, "2026")); e != nil {
		t.Fatal(e)
	}
	if _, e := datedFolder(root, "2026-01-01"); e == nil {
		t.Fatal("followed link")
	}
}
func TestPreviewReadsOnlyEmbeddedJPEG(t *testing.T) {
	for _, valid := range []bool{true, false} {
		t.Run(fmt.Sprint(valid), func(t *testing.T) {
			a, b := net.Pipe()
			defer a.Close()
			defer b.Close()
			b.SetDeadline(time.Now().Add(4 * time.Second))
			c := camera{Conn: a}
			jpeg := []byte{255, 216, 1, 2, 255, 217}
			h := make([]byte, 108)
			copy(h, "FUJIFILMCCD-RAW ")
			binary.BigEndian.PutUint32(h[84:], 1024)
			binary.BigEndian.PutUint32(h[88:], uint32(len(jpeg)))
			if !valid {
				binary.BigEndian.PutUint32(h[88:], 0xffffffff)
			}
			done := make(chan error, 1)
			go func() {
				defer b.Close()
				done <- func() error {
					ops := []uint16{0x1016, 0x1008, 0x101b}
					if valid {
						ops = append(ops, 0x101b)
					}
					for step, op := range append(ops, 0x1016) {
						q, e := frame(b)
						if e != nil {
							return e
						}
						if u16(q[6:]) != op {
							return fmt.Errorf("unexpected op %x", q)
						}
						var payload []byte
						switch op {
						case 0x1016:
							v, e := frame(b)
							if e != nil {
								return e
							}
							if u32(q[12:]) != 0xd226 || (step == 0 && u16(v[12:]) != 2) || (step != 0 && u16(v[12:]) != 0) {
								return fmt.Errorf("bad mode")
							}
						case 0x1008:
							payload = libraryInfo("A.RAF", "20261101T100000", 4096)
						case 0x101b:
							pos := uint32(0)
							payload = h
							if step == 3 {
								pos = 1024
								payload = jpeg
							}
							if u32(q[16:]) != pos || u32(q[20:]) != uint32(len(payload)) {
								return fmt.Errorf("bad range")
							}
						}
						tx := u32(q[8:])
						if payload != nil {
							if _, e = b.Write(packet(2, op, tx, payload)); e != nil {
								return e
							}
						}
						if _, e = b.Write(packet(3, 0x2001, tx, nil)); e != nil {
							return e
						}
					}
					return nil
				}()
			}()
			data, e := c.largePreview(1)
			if valid && (e != nil || !bytes.Equal(data, jpeg)) || !valid && (e == nil || !strings.Contains(e.Error(), "unavailable")) {
				t.Fatal(data, e)
			}
			if e := <-done; e != nil {
				t.Fatal(e)
			}
		})
	}
}
