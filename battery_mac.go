//go:build darwin || batterytest

package main

import (
	_ "embed"
	"encoding/json"
	"errors"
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
	appVersion = "0.39.3"
	testLive = macLiveTest
	page = strings.Replace(page, `<p style="margin-top:18px"><b>RAW photos</b>`, livePanel+`<p style="margin-top:18px"><b>RAW photos</b>`, 1)
	testBattery = macBatteryTest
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

func macBatteryTest(c *camera) any {
	config.Lock()
	prev := config.lastReport
	config.Unlock()
	var log strings.Builder
	c.batteryChecks++
	fmt.Fprintf(&log, "Frameport %s · X-E5 · battery check %d\n", appVersion, c.batteryChecks)
	if prev != nil && prev.batteryLog != "" {
		fmt.Fprintln(&log, "Last Bluetooth snapshot in this app session")
		fmt.Fprintln(&log, prev.batteryLog)
	} else {
		fmt.Fprintln(&log, "No Bluetooth snapshot · run Camera stats first to include one")
	}
	fmt.Fprintf(&log, "Wi-Fi gallery · %s · mode %d\n", time.Now().Format("15:04:05"), c.launch)
	if c.batteryEvents != "" {
		log.WriteString(c.batteryEvents)
	}
	// Single pass under the gallery lock. No writes, retries, mode changes
	// or extra event polls. An unanswered PTP transaction ends the session.
	received := 0
	stopped := false
	for _, p := range []uint32{0x5001, 0xd242, 0xd36a, 0xd36b} {
		start := time.Now()
		b, err := c.get(p)
		var rc rejected
		var detail string
		stop := false
		switch {
		case err == nil:
			detail = fmt.Sprintf("2001 · %d B · %s", len(b), batteryValue(p, b))
			if len(b) > 0 {
				received++
			}
		case errors.As(err, &rc):
			detail = fmt.Sprintf("camera reply %04X", uint16(rc))
			stop = rc == 0x2019 || rc == 0x2003 || rc == 0x2005
		default:
			detail = "transport interrupted · reconnect before continuing"
			stop = true
		}
		line := fmt.Sprintf("Battery %04X · %s · %d ms", p, detail, time.Since(start).Milliseconds())
		fmt.Fprintln(&log, line)
		c.traceLine(line)
		if stop {
			stopped = true
			fmt.Fprintln(&log, "Check ended early")
			break
		}
	}
	if !stopped {
		found, summary := readLiveList(c)
		if found {
			received++
		}
		fmt.Fprintln(&log, summary)
	}
	return map[string]any{"log": strings.TrimSpace(log.String()), "offline": c.lost, "received": received}
}
