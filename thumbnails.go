package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Accessed under the camera command lock, including Settings → Clear.
var thumbDir string
var measuredAt time.Time
var diskBytes int64 = -1

const thumbLimit = 128 << 20
const maxThumb = 2 << 20

func captureTime(info []byte) string {
	if len(info) < 53 {
		return ""
	}
	_, rest, ok := takeText(info[52:])
	if !ok {
		return ""
	}
	stamp, _, ok := takeText(rest)
	if !ok || len(stamp) < 15 {
		return ""
	}
	if _, err := time.Parse("20060102T150405", stamp[:15]); err != nil {
		return ""
	}
	return stamp
}

// Fujifilm stores e.g. "Orientation:6" in the PTP Keywords string,
// following Filename, CaptureDate and ModificationDate. Never inspect the
// filename for orientation or log the user-supplied keyword contents.
func objectOrientation(info []byte) int {
	if len(info) < 53 {
		return 0
	}
	rest := info[52:]
	for i := 0; i < 3; i++ {
		_, tail, ok := takeText(rest)
		if !ok {
			return 0
		}
		rest = tail
	}
	keywords, _, ok := takeText(rest)
	if !ok {
		return 0
	}
	for _, field := range strings.FieldsFunc(keywords, func(r rune) bool { return r == ';' || r == ',' || r == '\n' }) {
		k, v, found := strings.Cut(field, ":")
		if !found || !strings.EqualFold(strings.TrimSpace(k), "Orientation") {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) == 1 && v[0] >= '1' && v[0] <= '8' {
			return int(v[0] - '0')
		}
	}
	return 0
}

func thumbKey(camera string, id uint32, b []byte) string {
	// Hash the entire fresh ObjectInfo, including storage, filename, sizes,
	// dimensions, parent, capture and modification times, plus the handle.
	if captureTime(b) == "" || u32(b[8:]) == 0 || u32(b[8:]) == 0xffffffff || b[52] < 2 {
		return ""
	}
	h := sha256.New()
	// 0.40 already baked EXIF into cached images. Rebuild affected entries
	// from the camera rather than risk rotating a processed preview twice.
	if objectOrientation(b) > 1 {
		h.Write([]byte("object-rotation-v1:"))
	}
	h.Write([]byte(camera))
	h.Write(words(id))
	h.Write(b)
	return fmt.Sprintf("%x.fpview", h.Sum(nil))
}

func readThumb(key string) []byte { return readPreview(key, false) }

func readPreview(key string, coalesceTouches bool) []byte {
	if key == "" || thumbDir == "" {
		return nil
	}
	path := filepath.Join(thumbDir, key)
	f, e := os.Lstat(path)
	if e != nil || !f.Mode().IsRegular() || f.Size() <= 32 || f.Size() > maxThumb+32 {
		return nil
	}
	b, e := os.ReadFile(path)
	if e != nil || len(b) <= 32 {
		return nil
	}
	hash := sha256.Sum256(b[32:])
	if !bytes.Equal(hash[:], b[:32]) {
		return nil
	}
	now := time.Now()
	if !coalesceTouches || now.Sub(f.ModTime()) >= time.Hour {
		_ = os.Chtimes(path, now, now)
	}
	return b[32:]
}

func trimThumbs(dir string, limit int64) (int64, error) {
	entries, e := os.ReadDir(dir)
	if os.IsNotExist(e) {
		return 0, nil
	}
	if e != nil {
		return 0, e
	}
	var files []os.FileInfo
	var size int64
	for _, d := range entries {
		n := d.Name()
		if len(n) != 71 || !strings.HasSuffix(n, ".fpview") || strings.Trim(n[:64], "0123456789abcdef") != "" {
			continue
		}
		if f, e := d.Info(); e == nil && f.Mode().IsRegular() {
			size += f.Size()
			files = append(files, f)
		}
	}
	if limit < 0 || size <= limit && limit > 0 {
		return size, nil
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime().Before(files[j].ModTime()) })
	for _, f := range files {
		if size <= limit && limit > 0 {
			break
		}
		if e := os.Remove(filepath.Join(dir, f.Name())); e != nil {
			return size, e
		}
		size -= f.Size()
	}
	return size, nil
}

func saveThumb(key string, b []byte) {
	if key == "" || thumbDir == "" || len(b) < 4 || len(b) > maxThumb || b[0] != 255 || b[1] != 216 {
		return
	}
	if os.MkdirAll(thumbDir, 0700) != nil {
		return
	}
	cost := int64(len(b) + 32)
	if diskBytes < 0 || diskBytes+cost > thumbLimit {
		size, e := trimThumbs(thumbDir, thumbLimit-(4<<20))
		if e != nil {
			return
		}
		diskBytes = size
	}
	sum := sha256.Sum256(b)
	f, e := os.CreateTemp(thumbDir, ".preview-")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	_, e = f.Write(sum[:])
	if e == nil {
		_, e = f.Write(b)
	}
	if f.Close() == nil && e == nil {
		if os.Rename(f.Name(), filepath.Join(thumbDir, key)) == nil {
			diskBytes += cost
		}
	}
}

// JPEG APP1 TIFF orientation. Respect explicit upright tags and accept
// an embedded preview IFD only if the main image supplies no orientation.
func orientation(b []byte) int {
	if len(b) < 4 || b[0] != 255 || b[1] != 216 {
		return 0
	}
	for b = b[2:]; len(b) >= 4 && b[0] == 255; {
		if b[1] == 218 || b[1] == 217 {
			return 0
		}
		n := int(binary.BigEndian.Uint16(b[2:])) + 2
		if n < 4 || n > len(b) {
			return 0
		}
		if b[1] == 225 && n >= 18 && string(b[4:10]) == "Exif\x00\x00" {
			t := b[10:n]
			var order binary.ByteOrder
			switch string(t[:2]) {
			case "II":
				order = binary.LittleEndian
			case "MM":
				order = binary.BigEndian
			default:
				return 0
			}
			if order.Uint16(t[2:]) != 42 {
				return 0
			}
			offset := int(order.Uint32(t[4:]))
			for depth := 0; depth < 2 && offset >= 8 && offset <= len(t)-2; depth++ {
				count := int(order.Uint16(t[offset:]))
				data := t[offset+2:]
				if count > len(data)/12 {
					return 0
				}
				for i := 0; i < count; i++ {
					if order.Uint16(data) == 0x112 && order.Uint16(data[2:]) == 3 && order.Uint32(data[4:]) == 1 {
						v := int(order.Uint16(data[8:]))
						if v >= 1 && v <= 8 {
							return v
						}
						return 0
					}
					data = data[12:]
				}
				if len(data) < 4 {
					break
				}
				offset = int(order.Uint32(data))
			}
		}
		b = b[n:]
	}
	return 0
}

// Only re-encode a rotated thumbnail. JPEG encoding drops the old tag,
// so WebKit and Android cannot apply a second rotation.
func upright(b []byte) []byte { return rotatePreview(b, orientation(b)) }
func rotatePreview(b []byte, o int) []byte {
	if o < 2 {
		return b
	}
	cfg, e := jpeg.DecodeConfig(bytes.NewReader(b))
	if e != nil || cfg.Width*cfg.Height > 4<<20 {
		return b
	}
	src, e := jpeg.Decode(bytes.NewReader(b))
	if e != nil {
		return b
	}
	w, h := cfg.Width, cfg.Height
	r := image.Rect(0, 0, w, h)
	if o >= 5 {
		r = image.Rect(0, 0, h, w)
	}
	dst := image.NewRGBA(r)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			X, Y := x, y
			switch o {
			case 2:
				X = w - 1 - x
			case 3:
				X, Y = w-1-x, h-1-y
			case 4:
				Y = h - 1 - y
			case 5:
				X, Y = y, x
			case 6:
				X, Y = h-1-y, x
			case 7:
				X, Y = h-1-y, w-1-x
			case 8:
				X, Y = y, w-1-x
			}
			dst.Set(X, Y, src.At(x, y))
		}
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 94}) != nil {
		return b
	}
	return buf.Bytes()
}
