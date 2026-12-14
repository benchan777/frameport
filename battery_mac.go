//go:build darwin || batterytest

package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

//go:embed battery_mac.html
var batteryPanel string

//go:embed battery_mac.js
var batteryJS string

func init() {
	appVersion = "0.39.4"
	testLive = macLiveTest
	page = strings.Replace(page, `<p style="margin-top:18px"><b>RAW photos</b>`, livePanel+`<p style="margin-top:18px"><b>RAW photos</b>`, 1)
	testBattery = macBatteryTest
	newMonitor = func(opt bool) batteryMonitor { return &macMonitor{opt: opt, current: "Session open"} }
	page = strings.Replace(page, "</script>", "\n"+batteryJS+"\n"+liveJS+"\n</script>", 1)
	page = strings.Replace(page, "0.39</small>", appVersion+"</small>", 1)
	page = strings.Replace(page, "<summary>Gallery diagnostics</summary>", "<summary>Gallery diagnostics</summary>"+batteryPanel, 1)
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

// In XApp's live view, 5001 and D242 select battery artwork. The SDK
// also uses D242 for movie sensitivity. Never infer percent from either.
// CheckBatteryInfo splits D36A into four bytes and D36B into decimal
// ratios. Check gallery mode independently and suppress arbitrary strings.
var batteryRatios = regexp.MustCompile(`^-?[0-9]{1,3}(,-?[0-9]{1,3}){0,3}$`)

func batteryValue(prop uint32, b []byte) string {
	if prop == 0xd36b {
		if len(b) >= 3 && len(b) <= 49 && len(b) == 1+2*int(b[0]) && u16(b[len(b)-2:]) == 0 {
			s := wide(b[1:])
			if 2*len(s)+3 == len(b) && batteryRatios.MatchString(s) {
				return "ratio fields (raw) " + s
			}
		}
		return "unexpected ratio format · contents omitted"
	}
	if prop == 0xd36a && len(b) == 4 {
		return fmt.Sprintf("status bytes (raw) %d, %d, %d, %d", b[0], b[1], b[2], b[3])
	}
	switch len(b) {
	case 1:
		return fmt.Sprintf("raw %d", b[0])
	case 2:
		return fmt.Sprintf("raw %d", u16(b))
	case 4:
		return fmt.Sprintf("raw %d", u32(b))
	}
	return "unexpected length · contents omitted"
}

// D212 is a change list, so an empty reply does not refresh a previous
// reading. Keep the source and original time even after entering playback.
type eventCounts struct {
	name                                           string
	polls, empty, shortD22F, invalid, hits, levels int
}

type macMonitor struct {
	opt                 bool
	current, last, note string
	counts              []eventCounts
	recent              []string
	checks              int
}

func (m *macMonitor) phase(name string) { m.current = name }
func (m *macMonitor) label() string     { return m.last }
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
		if level := iconLevel(k, v); level != "" {
			s.levels++
			line += " · XApp icon " + level
			// D242 has multiple meanings across camera profiles. A match
			// outside the remote session is a candidate until tested on hardware.
			source := "Possible battery level"
			if m.current == "Before gallery" {
				source = "Battery before gallery"
			}
			if strings.HasPrefix(m.current, "Remote") {
				source = "Battery"
			}
			m.last = fmt.Sprintf("%s · %s · %s", source, level, at)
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

// Opt-in experiment only, after opening the session and before viewer
// setup. Never run on a refresh, active gallery or reused Wi-Fi connection.
// XApp's remote-to-viewer transition restores DF00 to 6 before DF01=20.
func (m *macMonitor) beforeViewer(c *camera) error {
	if !m.opt {
		return nil
	}
	m.opt = false
	if !c.xe5() || c.launch != 3 || c.raw.AlreadyOn || !c.raw.Confirmed || c.details[0xdf00] != "6" || m.last != "" {
		m.note = "Optional remote check skipped · requires fresh gallery launch 3, RAW acknowledgement, DF00=6 and no existing level"
		return nil
	}
	m.phase("Before gallery")
	var log strings.Builder
	defer func() { m.note = strings.TrimSpace(log.String()); c.traceLine(m.note) }()
	step := ""
	err := remoteMode(c, &log, &step)
	if err != nil {
		if c.lost {
			return err
		}
		fmt.Fprintf(&log, "Before gallery · %s failed · %v\n", step, err)
		if step == "Set DF01=22" {
			return nil
		}
	} else {
		for i := 0; i < 3 && m.last == ""; i++ {
			if i > 0 {
				time.Sleep(180 * time.Millisecond)
			}
			if _, err = c.get(0xd212); err != nil {
				if c.lost {
					return err
				}
				fmt.Fprintln(&log, "Before gallery · status unavailable")
				break
			}
		}
	}
	if err = c.set(0xdf00, 6); err != nil {
		return err
	}
	fmt.Fprintln(&log, "Returned to DF00=6 · continuing to gallery")
	return nil
}

// This button takes a local snapshot. No Wi-Fi request, profile switch,
// gallery refresh or remote-only 902B command is sent while browsing.
func macBatteryTest(c *camera) any {
	config.Lock()
	prev := config.lastReport
	config.Unlock()
	m, ok := c.battery.(*macMonitor)
	if !ok {
		return map[string]any{"log": "No monitor in this session."}
	}
	var log strings.Builder
	m.checks++
	fmt.Fprintf(&log, "Frameport %s · X-E5 · battery check %d\n", appVersion, m.checks)
	if prev != nil && prev.batteryLog != "" {
		fmt.Fprintln(&log, "Last Bluetooth snapshot in this app session")
		fmt.Fprintln(&log, prev.batteryLog)
	}
	fmt.Fprintf(&log, "Wi-Fi gallery · %s · launch %d · last DF00 %s · %d items\n", time.Now().Format("15:04:05"), c.launch, c.details[0xdf00], len(c.ids))
	log.WriteString(m.report())
	result := "No battery level received during browsing."
	for _, s := range m.counts {
		if (s.name == "Browsing" || s.name == "Idle heartbeat") && s.levels > 0 {
			result = "Possible battery level received during browsing."
		}
	}
	fmt.Fprintln(&log, result)
	return map[string]any{"log": strings.TrimSpace(log.String()), "battery": m.label(), "result": result}
}
