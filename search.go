package main

import (
	"fmt"
	"strings"
	"unicode/utf16"
)

// PTP string with a one-byte count of UTF-16 units including the terminator.
func takeText(b []byte) (string, []byte, bool) {
	if len(b) == 0 {
		return "", nil, false
	}
	n := 1 + 2*int(b[0])
	if n > len(b) || n > 1 && u16(b[n-2:]) != 0 {
		return "", nil, false
	}
	return wide(b[1:n]), b[n:], true
}
func descriptors(b []byte) ([]string, bool) {
	if len(b) < 4 || u32(b) > 128 {
		return nil, false
	}
	n := int(u32(b))
	b = b[4:]
	for i := 0; i < n; i++ {
		if len(b) < 8 || u32(b) < 8 || int(u32(b)) > len(b) {
			return nil, false
		}
		r := b[4:u32(b)]
		b = b[u32(b):]
		if u16(r) != 0xd602 {
			continue
		}
		if len(r) < 5 || u16(r[2:]) != 0xffff {
			return nil, false
		}
		_, r, ok := takeText(r[5:])
		if !ok {
			return nil, false
		}
		_, r, ok = takeText(r)
		if !ok || len(r) < 3 || r[0] != 2 {
			return nil, false
		}
		count := int(u16(r[1:]))
		r = r[3:]
		var list []string
		for j := 0; j < count; j++ {
			name, tail, ok := takeText(r)
			if !ok {
				return nil, false
			}
			r = tail
			if name != "" {
				list = append(list, name)
			}
		}
		return list, true
	}
	return nil, false
}

// XApp's createFolderFilterSection groups by the last five characters.
// applyFilterConditions sends one comma-separated D602 search string.
func folderSearch(names []string) []byte {
	var filters []string
	seen := map[string]bool{}
	for _, name := range names {
		s := []rune(name)
		if len(s) > 5 {
			s = s[len(s)-5:]
		}
		if len(s) == 0 {
			return nil
		}
		for _, c := range s {
			if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_') {
				return nil
			}
		}
		f := "*" + string(s)
		if !seen[f] {
			filters = append(filters, f)
			seen[f] = true
		}
		if len(filters) > 36 {
			return nil
		}
	}
	if len(filters) == 0 {
		return nil
	}
	units := utf16.Encode([]rune(strings.Join(filters, ",") + "\x00"))
	b := words(1, uint32(7+2*len(units)))
	b = le.AppendUint16(b, 0xd602)
	b = append(b, byte(len(units)))
	for _, v := range units {
		b = le.AppendUint16(b, v)
	}
	return b
}
func dateTotal(b []byte) (uint32, bool) {
	if len(b) < 4 || u32(b) > 30000 {
		return 0, false
	}
	n := int(u32(b))
	b = b[4:]
	var total uint32
	for i := 0; i < n; i++ {
		if len(b) < 9 || u32(b) < 9 || int(u32(b)) > len(b) {
			return 0, false
		}
		_, tail, ok := takeText(b[4:u32(b)])
		if !ok || len(tail) < 4 || u32(tail) > 500000-total {
			return 0, false
		}
		total += u32(tail)
		b = b[u32(b):]
	}
	return total, true
}
func (c *camera) searchInfo(op uint16, b []byte) {
	switch op {
	case 0x9050:
		c.formatMask = stillFormats(b)
		c.traceLine(fmt.Sprintf("D604 · advertised still formats %04X", c.formatMask))
		names, ok := descriptors(b)
		if ok {
			c.search = folderSearch(names)
			c.traceLine(fmt.Sprintf("D602 · %d folders", len(names)))
		} else {
			c.traceLine("D602 · no readable folder descriptor")
		}
	case 0x9053:
		if n, ok := dateTotal(b); ok {
			c.dated = n
			c.groups = groupDates(b)
			c.traceLine(fmt.Sprintf("Date groups · %d items", n))
		}
	}
}

// Only log recognized, non-text search fields. Dates and folders stay private.
func (c *camera) describeSearch(b []byte) {
	if len(b) < 4 || u32(b) > 128 {
		return
	}
	n := int(u32(b))
	b = b[4:]
	for i := 0; i < n; i++ {
		if len(b) < 6 || u32(b) < 6 || int(u32(b)) > len(b) {
			return
		}
		r := b[4:u32(b)]
		b = b[u32(b):]
		id := u16(r)
		v := r[2:]
		switch id {
		case 0xd601, 0xd602:
			if len(v) > 0 {
				c.traceLine(fmt.Sprintf("Filter %04X · text set %t", id, v[0] > 1))
			}
		case 0xd603, 0xd604, 0xd605:
			if len(v) == 2 {
				c.traceLine(fmt.Sprintf("Filter %04X · %04X", id, u16(v)))
			}
			if len(v) == 4 {
				c.traceLine(fmt.Sprintf("Filter %04X · %08X", id, u32(v)))
			}
		}
	}
}
