//go:build darwin || batterytest

package main

import (
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"
)

//go:embed live_mac.html
var livePanel string

//go:embed live_mac.js
var liveJS string

// XApp 2.7.6(1) uses these levels as drawable indices, not percentages.
// A hint is useful only for the live-view profile, never for the gallery.
func iconLevel(key uint16, v uint32) string {
	if key == 0x5001 && v >= 1 && v <= 3 {
		return fmt.Sprintf("%d/3 bars", v)
	}
	if key == 0xd242 {
		switch v {
		case 1, 2:
			return "1/3 bars"
		case 3, 4:
			return fmt.Sprintf("%d/3 bars", v-1)
		case 6, 7:
			return "1/5 bars"
		case 8, 9, 10, 11:
			return fmt.Sprintf("%d/5 bars", v-6)
		}
	}
	return ""
}

// Each entry includes its own length, property, data type, access byte,
// factory default, current value and form. Skip unrelated entries by size.
// Validate the complete table before reporting any values from it.
func batteryList(data []byte, remote bool) (bool, string) {
	const invalid = "invalid descriptor list · contents omitted"
	if len(data) < 4 {
		return false, invalid
	}
	n := u32(data)
	if n > 4096 {
		return false, invalid
	}
	b := data[4:]
	found := false
	lines := []string{}
	seen := map[uint16]bool{}
	for i := uint32(0); i < n; i++ {
		if len(b) < 9 {
			return false, invalid
		}
		size := u32(b)
		if size < 9 || size > uint32(len(b)) {
			return false, invalid
		}
		d := b[:size]
		b = b[size:]
		k, kind := u16(d[4:]), u16(d[6:])
		switch k {
		case 0x5001, 0xd242, 0xd36a, 0xd36b:
		default:
			continue
		}
		if seen[k] {
			return false, invalid
		}
		seen[k] = true
		line := fmt.Sprintf("%04X · type %04X · ", k, kind)
		if kind == 0xffff && k == 0xd36b && len(d) > 9 {
			pos := 10 + 2*int(d[9])
			if pos >= len(d) {
				return false, invalid
			}
			end := pos + 1 + 2*int(d[pos])
			if end >= len(d) {
				return false, invalid
			}
			value := batteryValue(uint32(k), d[pos:end])
			if strings.HasPrefix(value, "ratio fields") {
				found = true
			}
			lines = append(lines, line+value)
			continue
		}
		if kind < 1 || kind > 6 || k == 0xd36b {
			lines = append(lines, line+"value omitted")
			continue
		}
		width := 1 << ((kind - 1) / 2)
		if len(d) < 10+2*width {
			return false, invalid
		}
		current := d[9+width : 9+2*width]
		line += batteryValue(uint32(k), current)
		var val uint32
		for j, v := range current {
			val |= uint32(v) << (8 * j)
		}
		if hint := iconLevel(k, val); hint != "" {
			if remote {
				line += " · XApp icon " + hint
			}
			found = true
		}
		lines = append(lines, line)
	}
	if len(b) != 0 {
		return false, invalid
	}
	if len(lines) == 0 {
		lines = append(lines, "no battery properties listed")
	}
	return found, fmt.Sprintf("%d descriptors · %s", n, strings.Join(lines, "\n"))
}

func readLiveList(c *camera) (bool, string) {
	started := time.Now()
	b, e := c.query(0x902b)
	prefix := fmt.Sprintf("902B · %d ms · ", time.Since(started).Milliseconds())
	if e != nil {
		var rc rejected
		if errors.As(e, &rc) {
			return false, prefix + fmt.Sprintf("camera reply %04X", uint16(rc))
		}
		return false, prefix + "transport interrupted"
	}
	if len(b) == 0 {
		return false, prefix + "2001 · no data"
	}
	found, msg := batteryList(b, c.liveSession)
	return found, prefix + fmt.Sprintf("2001 · %d B · %s", len(b), msg)
}

// Follow LiveviewPresenter.setFunctionMode on a fresh remote session.
// Never send InitiateOpenCapture, request a video stream or touch the card.
func macLiveTest(c *camera) any {
	c.liveSession = true
	monitor := &macMonitor{current: "Remote session open"}
	c.battery = monitor
	var log strings.Builder
	fmt.Fprintf(&log, "Frameport %s · X-E5 · live-view battery test\nBluetooth launch %d · no capture\n", appVersion, c.launch)
	// Bound the entire test, including the initial access/approval loop.
	watchdog := time.AfterFunc(25*time.Second, func() { c.Close() })
	defer watchdog.Stop()
	opened := false
	found := false
	step := "Open remote session"
	check := func() error {
		if c.launch != 4 {
			return errors.New("remote launch required")
		}
		if e := c.openSession(); e != nil {
			return e
		}
		opened = true
		if !c.xe5() {
			return errors.New("camera identity mismatch")
		}
		fmt.Fprintf(&log, "Initial DF00 · %s\n", c.details[0xdf00])
		if c.details[0xdf00] != "6" {
			return errors.New("camera did not grant remote access")
		}
		// On a fresh connection DF00 is already 6. XApp also resets it
		// to 6 when switching from an existing viewer session.
		if e := remoteMode(c, &log, &step); e != nil {
			return e
		}
		monitor.phase("Remote after 902B")
		var detail string
		found, detail = readLiveList(c)
		fmt.Fprintln(&log, detail)
		if c.lost {
			return nil
		}
		step = "Read status events"
		if _, e := c.get(0xd212); e != nil {
			return e
		}
		fmt.Fprintf(&log, "Last DF00 · %s\n", c.details[0xdf00])
		return nil
	}
	if err := check(); err != nil {
		var rc rejected
		switch {
		case errors.As(err, &rc):
			fmt.Fprintf(&log, "%s · camera reply %04X\n", step, uint16(rc))
		case c.lost || !opened:
			fmt.Fprintln(&log, step+" · connection or approval interrupted")
		default:
			fmt.Fprintln(&log, step+" · "+err.Error())
		}
	}
	log.WriteString(monitor.report())
	found = found || monitor.label() != ""
	if opened && !c.lost {
		if _, e := c.call(0x1003, nil); e != nil {
			fmt.Fprintln(&log, "Session close not confirmed")
		} else {
			fmt.Fprintln(&log, "Remote session closed")
		}
	}
	return map[string]any{"log": strings.TrimSpace(log.String()), "found": found, "battery": monitor.label()}
}

func remoteMode(c *camera, log *strings.Builder, step *string) error {
	*step = "Set DF01=22"
	if e := c.set(0xdf01, 22); e != nil {
		return e
	}
	fmt.Fprintln(log, *step+" · accepted")
	*step = "Read DF2A"
	b, e := c.query(0x1015, 0xdf2a)
	if e != nil {
		return e
	}
	if len(b) != 4 {
		return fmt.Errorf("expected a 4-byte version, received %d B", len(b))
	}
	v := u32(b)
	fmt.Fprintf(log, "DF2A · remote version %d\n", v)
	if v < 1 || v > 4 {
		return errors.New("unsupported remote version")
	}
	*step = "Confirm DF2A"
	if _, e = c.retry(0x1016, b, 0xdf2a); e != nil {
		return e
	}
	fmt.Fprintln(log, "Remote version accepted")
	return nil
}
