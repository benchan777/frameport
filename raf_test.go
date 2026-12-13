package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBLETransfer(t *testing.T) {
	var r rawTransfer
	if len(r.begin("other", 8, false)) != 0 || len(r.begin(settingsService, 2, false)) != 0 {
		t.Fatal("wrong service or flags")
	}
	for _, props := range []uint64{4, 8, 12} {
		if !bytes.Equal(r.begin(settingsService, props, false), []byte{1}) || !r.Pending || r.Confirmed {
			t.Fatal(r)
		}
		r.finish(props&8 != 0, "")
		if r.Confirmed != (props&8 != 0) || r.Pending {
			t.Fatal(r)
		}
	}
	r.begin(settingsService, 8, true)
	r.finish(false, "timed out")
	r.finish(true, "")
	if r.Confirmed || !r.AlreadyOn || r.Pending || !strings.Contains(r.summary(), "timed out") {
		t.Fatal(r)
	}
	r.begin(settingsService, 8, false)
	update(radio{RAW: r})
	defer update(radio{})
	if _, err := action(request{Action: "connect", IP: "127.0.0.1"}); err == nil || !strings.Contains(err.Error(), "RAW transfer") {
		t.Fatal("no pending gate", err)
	}
}
func TestRAFOriginal(t *testing.T) {
	dir := t.TempDir()
	raw := make([]byte, 43000000)
	copy(raw, "FUJIFILMCCD-RAW ")
	binary.BigEndian.PutUint32(raw[84:], 512)
	binary.BigEndian.PutUint32(raw[88:], 240000)
	binary.BigEndian.PutUint32(raw[100:], 241000)
	binary.BigEndian.PutUint32(raw[104:], uint32(len(raw)-241000))
	write := func(b []byte) (string, error) {
		return save(dir, "IMG.RAF", uint32(len(b)), func(w io.Writer) error { _, e := w.Write(b); return e })
	}
	if _, e := write(raw[:100000]); e == nil {
		t.Fatal("short RAF")
	}
	if _, e := write([]byte{255, 216, 255, 217}); e == nil {
		t.Fatal("preview as RAW")
	}
	files, _ := os.ReadDir(dir)
	if len(files) > 0 {
		t.Fatal("unverified output")
	}
	name, e := write(raw)
	if e != nil || name != "IMG.RAF" {
		t.Fatal(name, e)
	}
	b, e := os.ReadFile(filepath.Join(dir, name))
	if e != nil || !bytes.Equal(b, raw) {
		t.Fatal("different original")
	}
}
