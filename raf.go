package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// XApp 2.7.6 BTCamera.analyzeWriteDescriptor / setChImageTransferSettingEX.
// This is a transfer capability on the camera settings service, separate
// from the D604 filter, image quality and the legacy HEIF setting.
const (
	settingsService = "4E941240-D01D-46B9-A5EA-67636806830B"
	rafSetting      = "98934B2C-756C-4632-AA2F-DCBA1BFEC824"
)

type rawTransfer struct {
	Status     string
	Confirmed  bool
	Pending    bool
	Diagnostic string
	AlreadyOn  bool
}

func (r *rawTransfer) begin(service string, props uint64, alreadyOn bool) []byte {
	*r = rawTransfer{AlreadyOn: alreadyOn}
	switch {
	case service != settingsService:
		r.Status = "Camera did not offer RAW transfer"
		r.Diagnostic = "setting unavailable"
	case props&12 == 0:
		r.Status = "Camera did not offer a writable RAW setting"
		r.Diagnostic = "setting read-only"
	default:
		r.Status = "Requesting RAW transfer…"
		r.Diagnostic = "01 pending"
		r.Pending = true
		return []byte{1}
	}
	return nil
}
func (r *rawTransfer) finish(ack bool, failure string) {
	if !r.Pending {
		return
	}
	r.Pending = false
	switch {
	case failure != "":
		r.Status = "RAW transfer unconfirmed · " + failure
		r.Diagnostic = "01 failed · " + failure
	case ack:
		r.Status = "RAW transfer acknowledged"
		r.Confirmed = true
		r.Diagnostic = "01 acknowledged"
	default:
		r.Status = "RAW request sent without acknowledgement"
		r.Diagnostic = "01 sent without response"
	}
	if r.AlreadyOn {
		r.Status += " · Wi-Fi was already on"
	}
}
func (r rawTransfer) summary() string {
	if r.Diagnostic == "" {
		return "RAW transfer · no Bluetooth request recorded in this session"
	}
	return fmt.Sprintf("RAW transfer · BLE 98934B2C · %s · Wi-Fi already on %t", r.Diagnostic, r.AlreadyOn)
}

// Check the RAF container before publishing a temporary download. A camera
// can report a preview-sized placeholder even when a file transfer succeeds.
func checkRAF(file *os.File, size uint32) error {
	var header [108]byte
	if _, err := file.ReadAt(header[:], 0); err != nil && err != io.EOF {
		return err
	}
	if size < 108 || string(header[:16]) != "FUJIFILMCCD-RAW " {
		return errors.New("the camera did not return a Fujifilm RAW file. No file was saved")
	}
	// The embedded preview, metadata and raw image ranges are big endian.
	for i := 84; i <= 100; i += 8 {
		pos := binary.BigEndian.Uint32(header[i:])
		n := binary.BigEndian.Uint32(header[i+4:])
		if n > 0 && (pos > size || n > size-pos) {
			return errors.New("the RAW file is shorter than its header specifies. No file was saved")
		}
	}
	return nil
}
