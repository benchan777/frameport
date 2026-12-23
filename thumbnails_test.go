package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func ptpASCII(s string) []byte {
	b := []byte{byte(len(s) + 1)}
	for _, c := range s {
		b = le.AppendUint16(b, uint16(c))
	}
	return append(b, 0, 0)
}
func TestShootingDates(t *testing.T) {
	b := words(3)
	for _, p := range []struct {
		s string
		n uint32
	}{{"20251101", 30}, {"20251103", 19}, {"20251102", 25}} {
		r := append(ptpASCII(p.s), words(p.n)...)
		b = append(b, words(uint32(len(r)+4))...)
		b = append(b, r...)
	}
	c := camera{ids: make([]uint32, 74)}
	c.searchInfo(0x9053, b)
	m := c.dateIndex()
	if len(m) != 3 || m["2025-11-02"] != 19 || m["2025-11-01"] != 44 {
		t.Fatal(m)
	}
	c.ids = c.ids[:70]
	if c.dateIndex() != nil || groupDates(b[:len(b)-1]) != nil {
		t.Fatal("accepted incomplete groups")
	}
}
func TestPreviewDiskCache(t *testing.T) {
	old, n := thumbDir, diskBytes
	defer func() { thumbDir = old; diskBytes = n }()
	thumbDir = t.TempDir()
	diskBytes = -1
	info := append(make([]byte, 52), ptpASCII("A.RAF")...)
	le.PutUint32(info[8:], 42000000)
	if thumbKey("X-E5", 1, info) != "" {
		t.Fatal("missing date")
	}
	info = append(info, ptpASCII("20251201T142300")...)
	k := thumbKey("X-E5", 1, info)
	raw := []byte{255, 216, 1, 2, 255, 217}
	saveThumb(k, raw)
	diskBytes = -1
	if !bytes.Equal(raw, readThumb(k)) {
		t.Fatal("cache miss")
	}
	info[8]++
	k2 := thumbKey("X-E5", 1, info)
	if k2 == k || readThumb(k2) != nil || k2 == thumbKey("X-E5", 2, info) {
		t.Fatal("unsafe match")
	}
	saveThumb(k2, raw)
	if got, err := action(request{Action: "thumbUsage"}); err != nil || got != int64(76) {
		t.Fatal(got, err)
	}
	file := filepath.Join(thumbDir, k)
	os.Chtimes(file, time.Unix(1, 0), time.Unix(1, 0))
	if size, e := trimThumbs(thumbDir, 38); size != 38 || e != nil || readThumb(k) != nil || readThumb(k2) == nil {
		t.Fatal(size, e)
	}
	os.WriteFile(filepath.Join(thumbDir, k2), make([]byte, 50), 0600)
	if readThumb(k2) != nil {
		t.Fatal("bad checksum")
	}
	orig := filepath.Join(thumbDir, "A.RAF")
	os.WriteFile(orig, raw, 0600)
	if _, e := action(request{Action: "clearThumbs"}); e != nil {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(orig); e != nil || !bytes.Equal(b, raw) {
		t.Fatal("removed original")
	}
	if got, err := action(request{Action: "thumbUsage"}); err != nil || got != int64(0) {
		t.Fatal(got, err)
	}
	if _, e := os.Stat(filepath.Join(thumbDir, k2)); !os.IsNotExist(e) {
		t.Fatal("cache not cleared")
	}
}
func TestOrientation(t *testing.T) {
	im := image.NewGray(image.Rect(0, 0, 32, 16))
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			im.SetGray(x, y, color.Gray{255})
		}
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, im, nil)
	raw := buf.Bytes()
	for _, tc := range []struct {
		o    byte
		x, y int
	}{{1, 3, 3}, {2, 28, 3}, {3, 28, 12}, {4, 3, 12}, {5, 3, 3}, {6, 12, 3}, {7, 12, 28}, {8, 3, 28}} {
		tag := []byte{255, 216, 255, 225, 0, 34, 'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 18, 1, 3, 0, 1, 0, 0, 0, tc.o, 0, 0, 0, 0, 0, 0, 0}
		b := append(tag, raw[2:]...)
		copyB := bytes.Clone(b)
		out := upright(b)
		img, err := jpeg.Decode(bytes.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		r, _, _, _ := img.At(tc.x, tc.y).RGBA()
		if r < 40000 || !bytes.Equal(out, upright(out)) || !bytes.Equal(b, copyB) || (img.Bounds().Dx() == 16) != (tc.o >= 5) {
			t.Fatal(tc)
		}
		for i := range tag {
			orientation(tag[:i])
		}
	}
	if !bytes.Equal(upright(raw), raw) {
		t.Fatal("changed untagged image")
	}
}
func TestFriendlyStatus(t *testing.T) {
	for i := uint16(0x8000); i <= 0x8003; i++ {
		w := wifiState{i, true}
		if strings.Contains(w.label(), "80") {
			t.Fatal(w.label())
		}
		s := wifiStartup{attempt: 1}
		s.record(w)
		if !strings.Contains(s.history, "800") {
			t.Fatal(s.history)
		}
	}
}

func TestFujiOrientation(t *testing.T) {
	b := append(make([]byte, 52), ptpASCII("DSCF4692.RAF")...)
	le.PutUint32(b[8:], 42000000)
	b = append(b, ptpASCII("20251225T123456")...)
	b = append(b, 0)
	for keyword, want := range map[string]int{"Orientation:6": 6, "Orientation: 8": 8, "Orientation:1": 1, "Orientation:90": 0, "": 0, "foo; Orientation:3": 3, "otherOrientation:6": 0} {
		info := append(bytes.Clone(b), ptpASCII(keyword)...)
		if objectOrientation(info) != want {
			t.Fatal(keyword)
		}
		if keyword == "Orientation:6" {
			if len(info) != 142 {
				t.Fatal(len(info))
			}
			for i := range info {
				if objectOrientation(info[:i]) != 0 {
					t.Fatal(i)
				}
			}
			h := sha256.New()
			h.Write([]byte("X-E5"))
			h.Write(words(42))
			h.Write(info)
			if thumbKey("X-E5", 42, info) == fmt.Sprintf("%x.fpview", h.Sum(nil)) {
				t.Fatal("reused old cache")
			}
		}
	}
}

func TestRefreshRequiresVerifiedThumbnailIdentity(t *testing.T) {
	var image []byte
	q := request{nativeImage: &image, ID: "original", Option: "validate"}
	if !q.reusesThumbnail("original") || q.reusesThumbnail("changed") {
		t.Fatal("metadata comparison")
	}
	if got := (previewRecord{key: "original"}).response(q, nil)["thumbnailKey"]; got != "original" {
		t.Fatal(got)
	}
	q.ID = ""
	if q.reusesThumbnail("") {
		t.Fatal("unverified preview reused")
	}
	q.ID = "original"
	q.Option = "preload"
	if q.reusesThumbnail("original") {
		t.Fatal("preload must return pixels")
	}
}
