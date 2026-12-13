package main

import (
	"bufio"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Only emit fixed labels, operation codes, whitelisted properties and counts.
// Neither input lines nor camera file handles are returned to the web view.
type comparisonRow struct {
	tx                   uint32
	op                   uint16
	prop                 uint32
	title, value, result string
}

func (r *comparisonRow) summary() string { return r.title + r.value + r.result }

func knownViewerProp(p uint32) bool {
	switch p {
	case 0xdf00, 0xdf01, 0xdf21, 0xdf22, 0xdf24, 0xdf25, 0xdf28, 0xd212, 0xd220, 0xd222, 0xd226, 0xd227, 0xd22b, 0xd22e, 0xd22f, 0xd235, 0xd244, 0xd400, 0xd401, 0xd52f, 0xd620, 0xd621, 0xdc04, 0xdc07, 0xd802:
		return true
	}
	return false
}
func commandRow(b []byte) comparisonRow {
	o := u16(b[6:])
	r := comparisonRow{op: o, tx: u32(b[8:]), title: fmt.Sprintf("%04X", o)}
	switch o {
	case 0x1015, 0x1016, 0x1014:
		if len(b) == 16 {
			r.prop = u32(b[12:])
		}
		if o == 0x1015 {
			r.title = "read"
		} else if o == 0x1016 {
			r.title = "set"
		} else {
			r.title = "describe"
		}
		if knownViewerProp(r.prop) {
			r.title += fmt.Sprintf(" %04X", r.prop)
		} else {
			r.title += " other property"
		}
	case 0x9054, 0x9055, 0x9056, 0x1008, 0x100a, 0x101b:
		if len(b) >= 16 && u32(b[12:]) == currentImage {
			r.title += " playback"
		}
	case 0x9803:
		if len(b) == 20 && knownViewerProp(u32(b[16:])) {
			r.title += fmt.Sprintf(" property %04X", u32(b[16:]))
		}
	case 0x9053:
		if len(b) == 20 && u32(b[12:]) == 0 && u32(b[16:]) == 30000 {
			r.title += " (0, 30000)"
		}
	}
	return r
}
func (r *comparisonRow) extra(b []byte) {
	if len(b) < 12 || r.tx != u32(b[8:]) {
		return
	}
	if u16(b[4:]) == 3 {
		if v := u16(b[6:]); v >= 0x2000 && v <= 0x2fff || v >= 0xa000 && v <= 0xafff {
			r.result = fmt.Sprintf(" → %04X", v)
		}
		return
	}
	if u16(b[4:]) != 2 || r.op != u16(b[6:]) {
		return
	}
	d := b[12:]
	switch r.prop {
	case 0xd620, 0xd621:
		if len(d) >= 4 && u32(d) <= 500000 {
			r.value = fmt.Sprintf(" · %d items", u32(d))
		}
	case 0xdf01, 0xdf28, 0xd226, 0xd227, 0xd244:
		var v uint32
		switch len(d) {
		case 1:
			v = uint32(d[0])
		case 2:
			v = uint32(u16(d))
		case 4:
			v = u32(d)
		default:
			return
		}
		if v <= 255 {
			r.value = fmt.Sprintf(" = %d (%d B)", v, len(d))
		}
	case 0xd22b:
		if len(d) == 4 {
			if u32(d) == 0 || u32(d) == 0xffffffff {
				r.value = " · no current ID"
			} else {
				r.value = " · current ID present"
			}
		}
	}
}

// CDebugLog::LOG_WRITE_DATA writes rows of 16 hexadecimal byte pairs,
// prefixed with a zero-padded decimal offset. Keep just the container header
// and the first few fields. Discard thumbnail data, names and image contents.
func logRow(line string) (int, []byte, bool) {
	a, z, ok := strings.Cut(strings.TrimSpace(line), " :")
	if !ok || len(a) < 4 || len(a) > 6 {
		return 0, nil, false
	}
	off, e := strconv.Atoi(a)
	if e != nil || off < 0 || off > 16 {
		return 0, nil, false
	}
	fields := strings.Fields(z)
	if len(fields) == 0 || len(fields) > 16 {
		return 0, nil, false
	}
	out := make([]byte, 0, len(fields))
	for _, v := range fields {
		if len(v) != 2 {
			return 0, nil, false
		}
		u, err := hex.DecodeString(v)
		if err != nil {
			return 0, nil, false
		}
		out = append(out, u[0])
	}
	return off, out, true
}

func appEvent(s string) string {
	// Keep only the method from recognized app tags. Arguments may include
	// identifying metadata even for operations that usually carry a number.
	for _, c := range []string{"ControlFFIR", "ImportImageModel", "CameraConnectModel", "ImportImageRepository", "CommRetry"} {
		if _, rest, ok := strings.Cut(s, "] "+c+": "); ok {
			m, body, has := strings.Cut(strings.TrimSpace(rest), ": ")
			if !has {
				return ""
			}
			switch m {
			case "SetHandleImages":
				return "handle added"
			case "GetHandleImageToInt":
				if strings.HasPrefix(body, "value ") {
					if n, e := strconv.Atoi(strings.TrimSpace(body[6:])); e == nil && n >= 0 && n <= 500000 {
						return fmt.Sprintf("handle count %d", n)
					}
				}
			case "getSpecifiedObjectCountGroupByDate", "getSpecifiedObjectCount", "getSpecifiedObjectHandles", "getCurrentObjectHandle", "getSearchModeDescAll", "setSearchModeAll", "getSearchModeAll", "Java_SDK_GetExtensionObjectInfo", "getExtensionThumb", "getExtensionObjectSize", "getExtensionPartialObject", "Open", "cameraOpen", "setCardErrorState", "doWithRetry", "initializeFirst", "getCurrentThumbnail", "getCardSlotStatus", "initialize", "getImageHandlesByDate", "readImageInformation", "readThumbnail", "resetCompressionMode", "readImageInfoAndThumbnail", "applyFilterConditions", "resetSearchModeAll", "setPartialObjectSize", "getCurrentThumbnailHandle", "getFiltersLoadThumbImg":
				switch {
				case strings.HasPrefix(body, "cached."):
					return m + " · cache"
				case strings.HasPrefix(body, "ReadImageInfo <"):
					return m + " · returned"
				case strings.HasPrefix(body, "Start"), strings.HasPrefix(body, "start"), strings.HasPrefix(body, "ReadImageInfo --"):
					return m + " · start"
				case strings.HasPrefix(body, "End"), strings.HasPrefix(body, "end"):
					return m + " · end"
				case strings.HasPrefix(body, "ret:"), strings.HasPrefix(body, "ErrorNumber"), strings.HasPrefix(body, "error"):
					return m + " · error"
				}
				return m
			}
		}
	}
	if strings.Contains(s, "DEBUG [") {
		for _, v := range []string{"Java_SDK_GetExtensionThumb Start", "Java_SDK_GetExtensionThumb End", "Java_SDK_GetExtensionPartialObject Start", "Java_SDK_ReadImage(", "Java_SDK_SetFunctionMode] mode", "SDK_GetDeviceModelInfo -- start", "Socket is Connected."} {
			if strings.Contains(s, v) {
				return strings.TrimSuffix(strings.ReplaceAll(v, "]", ""), "(")
			}
		}
	}
	return ""
}
func summarizeText(in io.Reader) (string, error) {
	scan := bufio.NewScanner(io.LimitReader(in, 64<<20))
	scan.Buffer(make([]byte, 16384), 2<<20)
	var native []comparisonRow
	var app []string
	var repeat []int
	var header []byte
	skip := false
	for scan.Scan() {
		if len(native) >= 151 {
			break
		}
		s := strings.TrimPrefix(scan.Text(), "\ufeff")
		if strings.Contains(s, "< Command >") {
			skip = false
			header = nil
			continue
		}
		if strings.Contains(s, "< Response >") || strings.Contains(s, "< Data (") {
			skip = false
			header = nil
			continue
		}
		if off, b, ok := logRow(s); ok {
			if off == 0 {
				header = nil
				if len(b) < 12 {
					skip = true
					continue
				}
				kind := u16(b[4:])
				n := u32(b)
				if n < 12 || kind < 1 || kind > 3 || kind == 1 && (n > 32 || n%4 != 0) {
					skip = true
					continue
				}
				header = b
				skip = false
			} else if skip || len(header) != off {
				continue
			} else {
				header = append(header, b...)
			}
			n := int(u32(header))
			if len(header) < min(n, 32) {
				continue
			}
			p := header[:min(n, 32)]
			if u16(p[4:]) == 1 {
				if o := u16(p[6:]); o >= 0x1000 && o < 0x2000 || o >= 0x9000 && o <= 0x9fff {
					native = append(native, commandRow(p))
				}
			} else if len(native) > 0 {
				native[len(native)-1].extra(p)
			}
			skip = true
			header = nil
			continue
		}
		if len(app) < 120 {
			if tag := appEvent(s); tag != "" {
				j := len(app) - 1
				if j >= 0 && app[j] == tag {
					repeat[j]++
				} else {
					app = append(app, tag)
					repeat = append(repeat, 1)
				}
			}
		}
	}
	if len(native) > 0 {
		lines := []string{"XApp · camera commands (first 150)"}
		for i, r := range native[:min(150, len(native))] {
			lines = append(lines, fmt.Sprintf("%03d  %s", i+1, r.summary()))
		}
		return strings.Join(lines, "\n"), nil
	}
	if len(app) > 0 {
		lines := []string{"XApp · app events only (first 120 groups)"}
		for i, tag := range app {
			if repeat[i] > 1 {
				tag += fmt.Sprintf(" ×%d", repeat[i])
			}
			lines = append(lines, fmt.Sprintf("%03d  %s", i+1, tag))
		}
		return strings.Join(lines, "\n"), nil
	}
	return "", errors.New("no gallery requests found. Choose FTLPTPIPLog.txt or the latest XApp_0000.txt from the same session")
}
