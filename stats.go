package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// XApp 2.7.6(1) EquipmentDetailViewModel.getVitalFile uses request 2.
// Request 1 is a separate activity log and is never requested here.
const (
	vitalRequest = "2674F0B0-F909-4E73-8656-338E9C74457F"
	vitalState   = "2F6CB772-1D69-448E-8819-FE6B5C20B094"
	lensProduct  = "68887A7A-10A7-4A4A-AADD-6F9DB1ABAA0E"
)

var errStatsStopped = errors.New("Camera stats stopped.")
var errStatsNotReady = errors.New("The X-E5 reported that camera stats were unavailable. Try again when the camera is ready.")

// Bind an automatic second attempt to the peripheral that actually responded.
// Without an identifier, a first attempt is fine but automatic retry is disabled.
func (j *settingsJob) matchCamera(id string) bool {
	if j.cameraID == "" {
		j.cameraID = id
	}
	return id == j.cameraID
}

// XApp's XLogTransferState maps 0 to UnTransferable and 1 to Transferable.
// Only retry a rejected type-2 request before opening a file. Keep both
// subscriptions and accept late readiness, including during the lens read.
func (w *settingsWire) retryVitalRequest() error {
	if w.stop != nil {
		return w.retryProgressiveStats()
	}
	w.trace("Stats unavailable · waiting briefly for a ready indication")
	if err := w.waitForVitalReady(700 * time.Millisecond); err != errStatsNotReady {
		return err
	}
	select {
	case <-w.lost:
		return errStatsNotReady
	default:
	}
	// A silent retry must not consume the normal 22-second transfer timeout.
	old := w.timeout
	defer func() { w.timeout = old }()
	w.timeout = min(old, time.Second)
	if w.reconnected {
		w.trace("Request 2674 · retry on recovery Bluetooth link")
	} else {
		w.trace("Request 2674 · retry on existing Bluetooth link")
	}
	if err := w.write(vitalRequest, shortValue(2)); err != nil {
		w.trace("Stats retry was not acknowledged · " + err.Error())
		return errStatsNotReady
	}
	w.trace("2674 retry acknowledged · waiting for 2F6C")
	if w.reconnected {
		return w.waitForVitalReady(1500 * time.Millisecond)
	}
	return w.waitForVitalReady(time.Second)
}

func (w *settingsWire) retryProgressiveStats() error {
	old := w.timeout
	defer func() { w.timeout = old }()
	for i, delay := range []time.Duration{time.Second, 2 * time.Second, 3 * time.Second} {
		w.trace(fmt.Sprintf("Stats unavailable · waiting %s for readiness", delay))
		if i == 0 && w.recheckLens != nil {
			if err := w.recheckLens(); err != nil {
				return err
			}
		}
		if err := w.waitForVitalReady(delay); err != errStatsNotReady {
			return err
		}
		if i == 2 {
			break
		}
		select {
		case <-w.lost:
			return errors.New("Bluetooth disconnected while waiting for camera stats")
		default:
		}
		w.trace(fmt.Sprintf("Request 2674 · readiness retry %d of 2", i+1))
		w.timeout = min(old, 2*time.Second)
		err := w.write(vitalRequest, shortValue(2))
		w.timeout = old
		if err != nil {
			return fmt.Errorf("stats request retry: %w", err)
		}
	}
	return errStatsNotReady
}

func (w *settingsWire) waitForVitalReady(grace time.Duration) error {
	timer := time.NewTimer(grace)
	defer timer.Stop()
	for {
		var e fileEvent
		if len(w.pending) > 0 {
			e, w.pending = w.pending[0], w.pending[1:]
		} else {
			select {
			case <-w.stop:
				return errStatsStopped
			case <-timer.C:
				return errStatsNotReady
			case <-w.lost:
				if w.stop != nil {
					return errors.New("Bluetooth disconnected while waiting for camera stats")
				}
				return errStatsNotReady
			case e = <-w.events:
			}
		}
		if e.err != nil {
			return e.err
		}
		if e.kind != "state" || e.key != vitalState || len(e.data) != 2 {
			return errors.New("unexpected response while waiting for camera stats")
		}
		switch u16(e.data) {
		case 0:
			w.trace("2F6C · state 0 · still unavailable")
			continue
		case 1:
			w.trace("2F6C · state 1 · ready without another connection")
			return nil
		default:
			return fmt.Errorf("unexpected camera stats state %d", u16(e.data))
		}
	}
}

// The normal status response excludes identifiers, error text and unrecognized
// fields. The separate details action returns the last verified report on request.
type reportDetails struct {
	Vital     string
	Bluetooth map[string]string
}
type cameraReport struct {
	Firmware, Lens string
	ReadAt         time.Time
	Counters       map[string]uint64
	Dates          map[string]string
	Device         map[string]string
	Logging        map[string]string
	FieldCount     int
	private        reportDetails
}

var vitalCounters = []string{
	"total_shot_count", "front_curtain_shutter_count", "rear_curtain_shutter_count",
	"electronic_shutter_count", "shutter_exchange_count", "shutter_upper_limit_count",
	"lens_attachment_count", "flash_count", "start_count", "total_operation_second",
	"shooting_mode_operation_second", "evf_total_display_second", "dust_reduction_count",
	"usb_insertion_count", "ok_switch_count", "s1_switch_count", "zoom_drive_steps",
	"battery_end_detection", "cmos_temp_performance", "cmos_temp_function",
	"cmos_temp_unguaranteed", "variable_finder_switching", "command_dial_rotation",
	"command_dial_push", "gps_positioning_second", "temp_warning_count", "temp_warning_power_off_count",
}

func reading(v json.RawMessage) (uint64, bool) {
	n, err := strconv.ParseUint(strings.Trim(string(v), "\""), 10, 53)
	return n, err == nil && n != 0xffffffff
}
func (r *cameraReport) parseVital(data []byte) error {
	data = bytes.TrimSpace(bytes.TrimRight(data, "\x00"))
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return errors.New("the camera report was not readable JSON")
	}
	r.Counters = map[string]uint64{}
	for _, key := range vitalCounters {
		if n, ok := reading(fields[key]); ok {
			r.Counters[key] = n
		}
	}
	if len(r.Counters) == 0 {
		return fmt.Errorf("no recognized counters in the camera report (%d fields)", len(fields))
	}
	var age map[string]json.RawMessage
	if json.Unmarshal(fields["battery_age"], &age) == nil {
		for _, slot := range []string{"body", "body_L", "body_R", "grip", "grip_L", "grip_R"} {
			if n, ok := reading(age[slot]); ok && n <= 100 {
				r.Counters["battery_age_"+slot] = n
			}
		}
	}
	r.Dates = map[string]string{}
	for _, key := range []string{"cmos_cleaning_datetime", "sensor_dust_check_datetime"} {
		var date string
		if json.Unmarshal(fields[key], &date) != nil || len(date) < 8 || len(date) > 50 || strings.IndexFunc(date, func(c rune) bool { return !strings.ContainsRune("0123456789-+: /.TZ", c) }) >= 0 || strings.Trim(date, "0-+: /.TZ") == "" {
			continue
		}
		r.Dates[key] = date
	}
	// Keep all fields, even sentinels and nested values, with original number
	// precision. Limit extra indentation for unusual or deeply nested reports.
	r.FieldCount = len(fields)
	r.private.Vital = string(data)
	if len(data) < 65536 && bytes.Count(data, []byte("{"))+bytes.Count(data, []byte("[")) < 128 {
		var pretty bytes.Buffer
		if json.Indent(&pretty, data, "", "  ") == nil {
			r.private.Vital = pretty.String()
		}
	}
	return nil
}

func cleanLens(b []byte) string {
	name, _, _ := bytes.Cut(b, []byte{0})
	s := strings.TrimSpace(string(name))
	if len(s) > 120 || strings.ContainsRune(s, unicode.ReplacementChar) || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return ""
	}
	return s
}

func (j *settingsJob) readStats(fw string) (string, error) {
	w := &j.wire
	j.stage("Reading camera stats", "Keep the camera on and close to your Mac.")
	report := &cameraReport{Firmware: fw, Device: map[string]string{}, private: reportDetails{Bluetooth: map[string]string{}}}
	for k, b := range w.setupValues {
		report.record(k, b)
	}
	if j.canReadLens {
		b, e := w.do("read", lensProduct, nil)
		if e == nil {
			report.Lens = cleanLens(b)
		}
		w.trace(fmt.Sprintf("Mounted lens reported · %t", report.Lens != ""))
	}
	if w.stop != nil {
		j.stage("Waiting for camera stats…", "Keep the X-E5 awake and exit camera menus.")
		if j.canReadLens && report.Lens == "" {
			w.recheckLens = func() error {
				b, err := w.do("read", lensProduct, nil)
				if errors.Is(err, errOptionalRead) {
					w.trace("Lens recheck unavailable")
					return nil
				}
				if err != nil {
					return err
				}
				report.Lens = cleanLens(b)
				w.trace(fmt.Sprintf("Lens recheck · mounted %t", report.Lens != ""))
				return nil
			}
		}
	}
	w.trace("Requesting X-E5 vital report · type 2")
	if err := w.beginRequest(vitalState, vitalRequest, 2); err != nil {
		return "", err
	}
	if w.stop != nil {
		j.stage("Reading camera stats", "Keep the X-E5 awake and nearby.")
	}
	data, _, err := w.receivePayload()
	if err != nil {
		return "", err
	}
	info, err := w.do("read", fileInfo, nil)
	if err != nil {
		return "", err
	}
	if len(info) < 44 {
		return "", errors.New("incomplete camera report header")
	}
	size := int(u32(info[40:44]))
	w.trace(fmt.Sprintf("C922 · report size %d B · received %d B", size, len(data)))
	if size > 0 && size < len(data) && len(bytes.Trim(data[size:], " \r\n\t\x00")) == 0 {
		data = data[:size]
	}
	err = report.parseVital(data)
	if err != nil {
		return "", err
	}
	if w.stop != nil {
		j.stage("Finishing camera stats", "Verifying the report and acknowledging receipt…")
		select {
		case <-w.stop:
			return "", errStatsStopped
		default:
		}
	}
	report.ReadAt = time.Now()
	w.trace(fmt.Sprintf("Report verified · %d counters", len(report.Counters)))
	// Counters are now immutable. Publish just these while acknowledgements
	// and optional reads are pending. Device and private maps still change.
	config.Lock()
	if config.job == j {
		config.status.Report = &cameraReport{Firmware: fw, ReadAt: report.ReadAt, Counters: report.Counters}
	}
	config.Unlock()
	// Publish the full snapshot even if the final acknowledgement fails.
	defer func() {
		config.Lock()
		if config.job == j {
			config.status.Report = report
			config.lastReport = report
		}
		config.Unlock()
	}()
	// XApp acknowledges a log file with Success, waits for processing (4),
	// then sends Finish. The backup workflow instead sends Finish immediately.
	if err = w.write(fileResult, shortValue(1)); err != nil {
		return "", err
	}
	state, err := w.state()
	if err != nil {
		return "", fmt.Errorf("stats received, final camera response unconfirmed · %w", err)
	}
	switch state {
	case 4:
		if err = w.finish(); err != nil {
			return "", err
		}
	case 5:
		w.active = false
	default:
		return "", fmt.Errorf("unexpected camera report completion state %d", state)
	}
	if rememberCamera(j.cameraID) {
		w.trace("X-E5 remembered for automatic connections")
	}
	j.readAdditionalStats(report)
	return "Camera stats updated.", nil
}
