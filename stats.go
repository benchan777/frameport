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

type cameraReport struct {
	Firmware, Lens string
	ReadAt         time.Time
	Counters       map[string]uint64
}

// Do not pass through serial numbers, raw error logs or unknown fields.
func parseVital(data []byte) (map[string]uint64, error) {
	data = bytes.TrimSpace(bytes.TrimRight(data, "\x00"))
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return nil, errors.New("the camera report was not readable JSON")
	}
	counts := make(map[string]uint64)
	for _, key := range []string{"total_shot_count", "front_curtain_shutter_count", "rear_curtain_shutter_count", "electronic_shutter_count", "lens_attachment_count", "flash_count", "start_count", "total_operation_second", "shooting_mode_operation_second", "evf_total_display_second", "dust_reduction_count", "usb_insertion_count", "shutter_exchange_count"} {
		value := fields[key]
		if len(value) == 0 {
			continue
		}
		s := strings.Trim(string(value), "\"")
		n, err := strconv.ParseUint(s, 10, 53)
		if err == nil && n != 0xffffffff {
			counts[key] = n
		}
	}
	if len(counts) == 0 {
		return nil, fmt.Errorf("no recognized counters in the camera report (%d fields)", len(fields))
	}
	return counts, nil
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
	report := &cameraReport{Firmware: fw}
	if j.canReadLens {
		b, e := w.do("read", lensProduct, nil)
		if e == nil {
			report.Lens = cleanLens(b)
		}
		w.trace(fmt.Sprintf("Mounted lens reported · %t", report.Lens != ""))
	}
	w.trace("Requesting X-E5 vital report · type 2")
	if err := w.beginRequest(vitalState, vitalRequest, 2); err != nil {
		return "", err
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
	report.Counters, err = parseVital(data)
	if err != nil {
		return "", err
	}
	report.ReadAt = time.Now()
	w.trace(fmt.Sprintf("Report verified · %d counters", len(report.Counters)))
	config.Lock()
	if config.job == j {
		config.status.Report = report
	}
	config.Unlock()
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
	return "Camera stats updated.", nil
}
