package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type lensSummary struct {
	Checked int
	Counts  map[string]int
}

// Read only the selected destination, on explicit request. Avoid subfolders,
// symlinks and non-regular files. Count files (RAW + JPEG can be two files).
func lensHistory(dir string) (lensSummary, error) {
	s := lensSummary{Counts: map[string]int{}}
	entries, e := os.ReadDir(dir)
	if os.IsNotExist(e) && dir == defaults {
		return s, nil
	}
	if e != nil {
		return s, e
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".jpg" && ext != ".jpeg" && ext != ".raf" {
			continue
		}
		s.Checked++
		file, err := os.Open(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		name := readLens(file, ext == ".raf")
		file.Close()
		if name != "" {
			s.Counts[name]++
		}
	}
	return s, nil
}

// RAF stores a JPEG preview at the big-endian offset in bytes 84..87.
// Only inspect JPEG metadata segments, never decode pixels.
func readLens(r io.ReaderAt, raf bool) string {
	var start int64
	if raf {
		var header [92]byte
		if _, err := r.ReadAt(header[:], 0); err != nil || string(header[:16]) != "FUJIFILMCCD-RAW " {
			return ""
		}
		start = int64(binary.BigEndian.Uint32(header[84:88]))
	}
	var marker [4]byte
	if _, err := r.ReadAt(marker[:2], start); err != nil || marker[0] != 255 || marker[1] != 216 {
		return ""
	}
	for pos := start + 2; pos < start+1<<20; {
		if _, err := r.ReadAt(marker[:], pos); err != nil || marker[0] != 255 || marker[1] == 0xda || marker[1] == 0xd9 {
			return ""
		}
		n := int(binary.BigEndian.Uint16(marker[2:]))
		if n < 2 {
			return ""
		}
		if marker[1] == 0xe1 && n >= 16 {
			b := make([]byte, n-2)
			if _, err := r.ReadAt(b, pos+4); err != nil {
				return ""
			}
			if bytes.HasPrefix(b, []byte("Exif\x00\x00")) {
				return tiffLens(b[6:])
			}
		}
		pos += int64(n + 2)
	}
	return ""
}

func tiffLens(b []byte) string {
	if len(b) < 8 {
		return ""
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return ""
	}
	if order.Uint16(b[2:]) != 42 {
		return ""
	}
	field := func(at int, tag, kind uint16) []byte {
		if at < 8 || at > len(b)-2 {
			return nil
		}
		count := int(order.Uint16(b[at:]))
		at += 2
		if count > (len(b)-at)/12 {
			return nil
		}
		for j := 0; j < count; j++ {
			v := b[at+12*j:][:12]
			if order.Uint16(v) != tag || order.Uint16(v[2:]) != kind {
				continue
			}
			n := int(order.Uint32(v[4:]))
			if kind == 4 && n == 1 {
				return v[8:]
			}
			if kind != 2 || n < 1 || n > 128 {
				return nil
			}
			if n <= 4 {
				return v[8 : 8+n]
			}
			i := int(order.Uint32(v[8:]))
			if i < 8 || i > len(b)-n {
				return nil
			}
			return b[i : i+n]
		}
		return nil
	}
	first := int(order.Uint32(b[4:]))
	model := strings.ToUpper(cleanLens(field(first, 0x0110, 2)))
	if model != "X-E5" && model != "FUJIFILM X-E5" {
		return ""
	}
	exif := field(first, 0x8769, 4)
	if len(exif) != 4 {
		return ""
	}
	return cleanLens(field(int(order.Uint32(exif)), 0xa434, 2))
}
