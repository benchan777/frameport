package main

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Positions in a filtered view never replace camera indices. All requests,
// including cancellation, use the original stable index.
type libraryItem struct {
	Index      int
	Name, Day  string
	Saved      bool
	Pair       *libraryItem `json:",omitempty"`
	stamp, key string
	parent     uint32
}

func (c *camera) identify(id uint32, name string, info []byte) libraryItem {
	m := libraryItem{Name: name, stamp: captureTime(info)}
	if m.stamp != "" {
		m.Day = m.stamp[:4] + "-" + m.stamp[4:6] + "-" + m.stamp[6:8]
		m.parent = u32(info[38:])
		// Handles and transfer-mode sizes can change after reconnection.
		if n, size, e := metadata(info, nil); e == nil && n == name && size != 0 && size != 0xffffffff {
			m.key = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%s\x00%d", c.name, name, m.stamp, size))))
		}
	}
	if c.library == nil {
		c.library = make(map[uint32]libraryItem)
	}
	c.library[id] = m
	return m
}

func (c *camera) historyPath() string {
	if preference == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(preference), "imports-v1")
}
func (c *camera) imported(key string) bool {
	if key == "" {
		return false
	}
	if c.importHistory == nil {
		c.importHistory = map[string]bool{}
		data, _ := os.ReadFile(c.historyPath())
		for _, line := range strings.Fields(string(data)) {
			if len(line) == 64 {
				c.importHistory[line] = true
			}
		}
	}
	return c.importHistory[key]
}
func (c *camera) markSaved(key string) bool {
	if key == "" || c.historyPath() == "" {
		return false
	}
	if c.imported(key) {
		return true
	}
	path := c.historyPath()
	if os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return false
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if e != nil {
		return false
	}
	_, e = f.WriteString(key + "\n")
	if f.Close() != nil || e != nil {
		return false
	}
	c.importHistory[key] = true
	return true
}
func (c *camera) item(i int) (libraryItem, error) {
	if i < 0 || i >= len(c.ids) {
		return libraryItem{}, errors.New("gallery changed. Refresh and try again")
	}
	id := c.ids[i]
	m, ok := c.library[id]
	if !ok {
		name, e := c.previewName(id)
		if e != nil {
			return m, e
		}
		m = c.identify(id, name, c.lastInfo)
	}
	m.Index = i
	m.Saved = c.imported(m.key)
	return m, nil
}
func (m libraryItem) format() string {
	switch strings.ToLower(filepath.Ext(m.Name)) {
	case ".raf", ".dng":
		return "RAW"
	case ".jpg", ".jpeg":
		return "JPEG"
	}
	return ""
}
func (m libraryItem) groupKey() string {
	if m.stamp == "" {
		return ""
	}
	return fmt.Sprintf("%d/%s/%s", m.parent, m.stamp, strings.ToUpper(strings.TrimSuffix(m.Name, filepath.Ext(m.Name))))
}
func project(items []libraryItem, filter string) []libraryItem {
	result := []libraryItem{}
	raw, jpg := map[string]int{}, map[string]int{}
	for i, m := range items {
		key := m.groupKey()
		if key == "" {
			continue
		}
		target := raw
		if m.format() == "JPEG" {
			target = jpg
		} else if m.format() != "RAW" {
			continue
		}
		if _, ok := target[key]; ok {
			target[key] = -1
		} else {
			target[key] = i
		}
	}
	for _, m := range items {
		if !photo(m.Name) {
			continue
		}
		switch filter {
		case "RAW", "JPEG":
			if m.format() != filter {
				continue
			}
		case "Prefer RAW", "Pairs":
			k := m.groupKey()
			a, ok := raw[k]
			b, found := jpg[k]
			if ok && found && a >= 0 && b >= 0 {
				if m.format() == "JPEG" {
					continue
				}
				if filter == "Pairs" && m.format() == "RAW" {
					m.Pair = &items[b]
				}
			}
		}
		result = append(result, m)
	}
	return result
}

// Bound each pass so Stop and disconnect can take the lock between requests.
func (c *camera) catalogue(q request) (any, error) {
	if len(q.Indices) > 0 {
		rows := []libraryItem{}
		for _, i := range q.Indices {
			m, e := c.item(i)
			if e != nil {
				return nil, e
			}
			if photo(m.Name) {
				rows = append(rows, m)
			}
		}
		return map[string]any{"rows": rows}, nil
	}
	if q.Index < 0 || q.Index > len(c.ids) {
		return nil, errors.New("refresh the gallery")
	}
	end := min(len(c.ids), q.Index+12)
	for i := q.Index; i < end; i++ {
		if _, e := c.item(i); e != nil {
			return nil, e
		}
	}
	out := map[string]any{"next": end, "count": len(c.ids)}
	if end == len(c.ids) {
		rows := make([]libraryItem, end)
		for i := range rows {
			m, e := c.item(i)
			if e != nil {
				return nil, e
			}
			rows[i] = m
		}
		out["rows"] = project(rows, q.Option)
	}
	return out, nil
}

func datedFolder(root, day string) (string, error) {
	if _, e := time.Parse("2006-01-02", day); e != nil {
		return "", e
	}
	if e := requireDir(root); e != nil {
		return "", e
	}
	for _, name := range []string{day[:4], day} {
		root = filepath.Join(root, name)
		if e := os.Mkdir(root, 0700); e != nil && !os.IsExist(e) {
			return "", e
		}
		if f, e := os.Lstat(root); e != nil || !f.IsDir() {
			return "", errors.New("date folder unavailable")
		}
	}
	return root, nil
}

// Read only the embedded JPEG range of an RAF. Never write a preview to
// the destination, and restore the same camera modes used by import.
func embeddedRange(header []byte, size uint32) (uint32, uint32, bool) {
	if len(header) < 108 || string(header[:16]) != "FUJIFILMCCD-RAW " {
		return 0, 0, false
	}
	pos, n := binary.BigEndian.Uint32(header[84:]), binary.BigEndian.Uint32(header[88:])
	return pos, n, pos >= 108 && pos < size && n >= 4 && n <= size-pos && n <= 16<<20
}
func (c *camera) largePreview(id uint32) (data []byte, err error) {
	if e := c.set(0xd226, 2); e != nil {
		return nil, e
	}
	defer func() {
		if e := c.set(0xd226, 0); e != nil {
			err = e
		}
	}()
	name, size, restore, e := c.originalInfo(id)
	if restore {
		defer func() {
			if e := c.set(0xd227, 0); e != nil {
				err = e
			}
		}()
	}
	if e != nil {
		return nil, e
	}
	tag := objectOrientation(c.lastInfo)
	limit := uint32(1 << 20)
	if c.xe5() {
		b, e := c.query(0x1015, 0xd235)
		if e != nil && !unavailable(e) {
			return nil, e
		}
		if len(b) == 4 {
			limit = min(limit, photoLimit(u32(b)))
		}
	}
	read := func(pos, n uint32) ([]byte, error) {
		result := make([]byte, 0, n)
		for n > 0 {
			want := min(n, limit)
			b, e := c.query(0x101b, id, pos, want)
			if e != nil {
				return nil, e
			}
			if len(b) == 0 || len(b) > int(want) {
				return nil, errors.New("unexpected preview length")
			}
			result = append(result, b...)
			pos += uint32(len(b))
			n -= uint32(len(b))
		}
		return result, nil
	}
	pos, n := uint32(0), size
	switch (libraryItem{Name: name}).format() {
	case "RAW":
		h, e := read(0, min(size, 108))
		if e != nil {
			return nil, e
		}
		var ok bool
		pos, n, ok = embeddedRange(h, size)
		if !ok {
			return nil, errors.New("embedded JPEG unavailable")
		}
	case "JPEG":
		if size > 32<<20 {
			return nil, errors.New("large JPEG exceeds preview limit")
		}
	default:
		return nil, errors.New("thumbnail only")
	}
	b, e := read(pos, n)
	if e != nil {
		return nil, e
	}
	if len(b) < 4 || b[0] != 255 || b[1] != 216 {
		return nil, errors.New("JPEG preview unavailable")
	}
	if orientation(b) < 2 && tag >= 2 {
		b = rotatePreview(b, tag)
	}
	return b, nil
}
