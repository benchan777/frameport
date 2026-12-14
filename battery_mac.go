//go:build darwin || batterytest

package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

//go:embed battery_mac.html
var batteryPanel string

//go:embed battery_mac.js
var batteryJS string

//go:embed battery_mac.css
var batteryCSS string

func init() {
	appVersion = "0.39.7"
	page = strings.Replace(page, "@media(max-width:965px)", "@media(max-width:1080px)", 1)
	page = strings.Replace(page, "</style>", batteryCSS+"</style>", 1)
	page = strings.Replace(page, `<label id="macTransfer">`, `<label><span><b>Show camera battery</b><small>Check the X-E5 battery before opening the gallery. Adds about 2 seconds. Applies on the next connection.</small></span><input type="checkbox" role="switch" class="toggle" id="cameraBattery" checked></label>
<label id="macTransfer">`, 1)
	newMonitor = func(fresh bool) batteryMonitor { return &macMonitor{fresh: fresh, current: "Session open"} }
	page = strings.Replace(page, `<button id="leave"`, batteryPanel+`<button id="leave"`, 1)
	page = strings.Replace(page, "</script>", "\n"+batteryJS+"\n</script>", 1)
	page = strings.Replace(page, "0.39</small>", appVersion+"</small>", 1)
}

// Only recognized Bluetooth SIG battery characteristics on service 180F.
// Do not request identifier strings, raw camera settings, or arbitrary UUIDs.
var basKeys = []struct{ key, label string }{
	{"2A19", "charge"}, {"2BED", "level status"}, {"2BEA", "health status"},
	{"2BF0", "energy status"}, {"2BEC", "battery information"}, {"2BEB", "health information"},
	{"2BE9", "critical status"}, {"2BEE", "time status"}, {"2A1A", "power state"}, {"2A1B", "level state"},
}

func (j *settingsJob) planBattery(services int, props func(string) uint) {
	var keys, inventory []string
	for _, item := range basKeys {
		flags := props(item.key)
		if flags == 0 {
			continue
		}
		inventory = append(inventory, fmt.Sprintf("%s=0x%02X", item.key, flags))
		if flags&2 != 0 {
			keys = append(keys, item.key)
		}
	}
	intro := fmt.Sprintf("BLE battery services (180F) · %d · readable %d", services, len(keys))
	if len(inventory) > 0 {
		intro += " · " + strings.Join(inventory, " ")
	}
	if services > 1 {
		intro += " · only one instance per characteristic sampled"
	}
	j.log(intro)
	// Keep the existing optional read time budget and avoid a second 2A19 read.
	for _, k := range j.extraReads {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	j.extraReads = keys
	j.batteryReading = func(r *cameraReport, k string, b []byte, err error) {
		if k == "vital" {
			vital := batteryFields(r)
			r.batteryLog = fmt.Sprintf("Camera stats · %s\n%s\n%s", r.ReadAt.Format("15:04:05"), intro, vital)
			j.log(vital)
			return
		}
		for _, item := range basKeys {
			if item.key != k {
				continue
			}
			line := fmt.Sprintf("BLE %s · %s · ", k, item.label)
			switch {
			case err != nil:
				line += "read failed"
			case len(b) == 0 || len(b) > 32:
				line += fmt.Sprintf("unexpected length %d", len(b))
			case k == "2A19" && len(b) == 1 && b[0] <= 100:
				line += fmt.Sprintf("%d%%", b[0])
			default:
				line += fmt.Sprintf("%X (%d B)", b, len(b))
			}
			r.batteryLog += "\n" + line
			j.log(line)
			return
		}
	}
}

// A fixed allowlist keeps unrelated vital fields, serials and free text
// out of both the stats log and the combined battery clipboard report.
func batteryFields(r *cameraReport) string {
	var fields map[string]json.RawMessage
	_ = json.Unmarshal([]byte(r.private.Vital), &fields)
	var lines []string
	for _, k := range []string{"battery_age_body", "battery_age_body_L", "battery_age_body_R", "battery_age_grip", "battery_age_grip_L", "battery_age_grip_R", "battery_end_detection"} {
		if v, ok := r.Counters[k]; ok {
			lines = append(lines, fmt.Sprintf("%s=%d", k, v))
		}
	}
	for _, k := range []string{"battery_level", "battery_ratio", "battery_percent", "battery_voltage", "battery_voltage_mv", "battery_temperature", "battery_temp", "battery_health", "battery_current", "battery_capacity", "battery_charge", "battery_charge_count", "battery_cycle_count", "charging_status", "charging_state", "usb_power_supply"} {
		if data, ok := fields[k]; ok {
			var n json.Number
			if len(data) <= 16 && json.Unmarshal(data, &n) == nil && n != "" {
				if v, e := n.Float64(); e == nil && v >= -100000 && v <= 100000 {
					lines = append(lines, k+"="+n.String()+" (raw)")
					continue
				}
			}
			lines = append(lines, k+" present, value omitted")
		}
	}
	if len(lines) == 0 {
		return "Vital report · no recognized battery readings"
	}
	return "Vital report · " + strings.Join(lines, " · ")
}

// D212 is a change list, so an empty reply does not refresh a previous
// reading. Keep the source and original time even after entering playback.
type eventCounts struct {
	name                                           string
	polls, empty, shortD22F, invalid, hits, levels int
}

type macMonitor struct {
	fresh         bool
	current, note string
	last          *batteryReading
	counts        []eventCounts
	recent        []string
}

func (m *macMonitor) phase(name string)        { m.current = name }
func (m *macMonitor) reading() *batteryReading { return m.last }
func (m *macMonitor) stats() *eventCounts {
	for i := range m.counts {
		if m.counts[i].name == m.current {
			return &m.counts[i]
		}
	}
	m.counts = append(m.counts, eventCounts{name: m.current})
	return &m.counts[len(m.counts)-1]
}
func (m *macMonitor) events(b []byte) {
	s := m.stats()
	s.polls++
	if len(b) == 7 && u16(b) == 1 && u16(b[2:]) == 0xd22f {
		s.shortD22F++
		return
	}
	if len(b) < 2 || len(b) != 2+6*int(u16(b)) {
		s.invalid++
		return
	}
	if len(b) == 2 {
		s.empty++
		return
	}
	for p := b[2:]; len(p) > 0; p = p[6:] {
		k, v := u16(p), u32(p[2:])
		switch k {
		case 0x5001, 0xd242, 0xd36a, 0xd36b:
		default:
			continue
		}
		s.hits++
		at := time.Now().Format("15:04:05")
		line := fmt.Sprintf("%s · %s · Event %04X", at, m.current, k)
		if k != 0xd36b {
			line += fmt.Sprintf(" = 0x%08X", v)
		}
		// The X-E5 five-bar artwork uses D242 values 6/7 through 11.
		// Do not convert other scales or the unsupported zero to percentages.
		if k == 0xd242 && v >= 6 && v <= 11 {
			bars := max(1, int(v)-6)
			s.levels++
			seq := 1
			if m.last != nil {
				seq = m.last.Sequence + 1
			}
			m.last = &batteryReading{Bars: bars, Time: at, Source: m.current, Sequence: seq}
			line += fmt.Sprintf(" · %d/5 bars", bars)
		}
		if len(m.recent) >= 24 {
			m.recent = m.recent[1:]
		}
		m.recent = append(m.recent, line)
	}
}
func (m *macMonitor) report() string {
	var b strings.Builder
	if m.note != "" {
		fmt.Fprintln(&b, m.note)
	}
	for _, s := range m.counts {
		fmt.Fprintf(&b, "%s · D212 polls %d · empty %d · short D22F %d · invalid %d · battery events %d · icon matches %d\n", s.name, s.polls, s.empty, s.shortD22F, s.invalid, s.hits, s.levels)
	}
	for _, line := range m.recent {
		fmt.Fprintln(&b, line)
	}
	return b.String()
}
