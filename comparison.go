package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// Keep raw diagnostics in the native process. Only return the summary.
func openComparison(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	f, e := os.Open(path)
	if e != nil {
		return "", errors.New("could not open that recording")
	}
	defer f.Close()
	fi, e := f.Stat()
	if e != nil || !fi.Mode().IsRegular() {
		return "", errors.New("choose an XApp text log or a classic PCAP file")
	}
	if strings.EqualFold(filepath.Ext(path), ".txt") {
		return summarizeText(f)
	}
	return summarizeRequests(f)
}

func outgoingCamera(b []byte, link uint32) (uint16, uint32, []byte) {
	be := binary.BigEndian
	off := 0
	switch link {
	case 101, 228:
	case 1:
		if len(b) < 14 || be.Uint16(b[12:]) != 0x0800 {
			return 0, 0, nil
		}
		off = 14
	case 113:
		off = 16
	default:
		return 0, 0, nil
	}
	if len(b) < off+40 {
		return 0, 0, nil
	}
	ip := b[off:]
	hl := int(ip[0]&15) * 4
	size := int(be.Uint16(ip[2:]))
	if ip[0]>>4 != 4 || ip[9] != 6 || hl < 20 || size < hl+20 || size > len(ip) || be.Uint16(ip[6:])&0x3fff != 0 || !net.IP(ip[16:20]).IsPrivate() {
		return 0, 0, nil
	}
	t := ip[hl:size]
	h := int(t[12]>>4) * 4
	if h < 20 || len(t) <= h || be.Uint16(t[2:]) != 55740 {
		return 0, 0, nil
	}
	return be.Uint16(t), be.Uint32(t[4:]), t[h:]
}

func summarizeRequests(in io.Reader) (string, error) {
	r := bufio.NewReader(io.LimitReader(in, 64<<20))
	hdr := make([]byte, 24)
	invalid := errors.New("choose a classic .pcap recording with full packets from the start of an XApp Wi-Fi session")
	if _, e := io.ReadFull(r, hdr); e != nil {
		return "", invalid
	}
	var order binary.ByteOrder = binary.LittleEndian
	switch u32(hdr) {
	case 0xa1b2c3d4, 0xa1b23c4d:
	case 0xd4c3b2a1, 0x4d3cb2a1:
		order = binary.BigEndian
	default:
		return "", invalid
	}
	link := order.Uint32(hdr[20:]) & 0xffff
	var client uint16
	var next, tx, property uint32
	var buf []byte
	var lines []string
	partial := false
	packetBuf := make([]byte, 65536+32)
	for records := 0; records < 250000 && len(lines) < 100; records++ {
		if _, e := io.ReadFull(r, hdr[:16]); e != nil {
			break
		}
		n := order.Uint32(hdr[8:])
		if n > uint32(len(packetBuf)) {
			return "", invalid
		}
		b := packetBuf[:n]
		if _, e := io.ReadFull(r, b); e != nil {
			break
		}
		port, seq, chunk := outgoingCamera(b, link)
		if len(chunk) == 0 {
			continue
		}
		if client == 0 {
			if len(chunk) < 8 || u32(chunk) != 82 || u32(chunk[4:]) != 1 {
				continue
			}
			client = port
			next = seq
		}
		if port != client {
			continue
		}
		delta := int32(next - seq)
		if delta < 0 {
			partial = true
			break
		}
		if int(delta) >= len(chunk) {
			continue
		}
		chunk = chunk[delta:]
		next += uint32(len(chunk))
		buf = append(buf, chunk...)
		for len(buf) >= 12 && len(lines) < 100 {
			length := u32(buf)
			if length < 12 || length > 65536 {
				return "", invalid
			}
			if int(length) > len(buf) {
				break
			}
			p := buf[:length]
			buf = buf[length:]
			kind, op := u16(p[4:]), u16(p[6:])
			if length == 82 && u32(p[4:]) == 1 {
				continue
			}
			if kind == 1 && len(p) <= 32 && len(p)%4 == 0 {
				tx = u32(p[8:])
				property = 0
				tag := fmt.Sprintf("%04X", op)
				if (op == 0x1015 || op == 0x1016) && len(p) == 16 {
					property = u32(p[12:])
					tag = fmt.Sprintf("%04X %04X", op, uint16(property))
				} else if op == 0x9803 && len(p) == 20 {
					tag += fmt.Sprintf(" property %04X", u16(p[16:]))
				} else if (op == 0x9054 || op == 0x9055) && len(p) == 16 && u32(p[12:]) == currentImage {
					tag += " playback"
				}
				lines = append(lines, fmt.Sprintf("%02d  %s", len(lines)+1, tag))
			} else if kind == 2 && op == 0x1016 && tx == u32(p[8:]) && len(lines) > 0 {
				switch property {
				case 0xdf01, 0xdf28, 0xd226, 0xd227, 0xd244:
					if len(p) == 14 {
						lines[len(lines)-1] += fmt.Sprintf(" = %d", u16(p[12:]))
					}
					if len(p) == 16 && u32(p[12:]) < 65536 {
						lines[len(lines)-1] += fmt.Sprintf(" = %d", u32(p[12:]))
					}
					if len(p) == 13 {
						lines[len(lines)-1] += fmt.Sprintf(" = %d", p[12])
					}
				}
				property = 0
			}
		}
	}
	if len(lines) == 0 {
		return "", errors.New("no complete camera requests found. The recording needs to include the start of gallery access over Wi-Fi")
	}
	if partial {
		lines = append(lines, "Stopped at a gap in the recording")
	}
	return "XApp · outgoing camera requests only (up to 100)\n" + strings.Join(lines, "\n"), nil
}
