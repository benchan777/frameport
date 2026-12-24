//go:build darwin || mactest

package main

import (
	"errors"
	"fmt"
	"strings"
)

// Temporary Mac diagnostic. Only GetDeviceInfo goes on the wire.
// The DeleteObject code is compared to data returned by the camera.
func macDeletionCheck(session int) (string, error) {
	lock.Lock()
	defer lock.Unlock()
	if cam == nil || session != version || cam.lost {
		return "", errors.New("Reconnect the Wi-Fi gallery to check support.")
	}
	activeScan.Store(&scanningConn{cam.Conn, version})
	defer activeScan.Store(nil)
	data, err := cam.call(0x1001, nil)
	if err != nil {
		var code rejected
		if errors.As(err, &code) {
			return fmt.Sprintf("Inconclusive. The camera rejected GetDeviceInfo (0x1001) with response 0x%04X.", uint16(code)), nil
		}
		return "", err
	}
	return deletionReport(data), nil
}

func deletionReport(data []byte) string {
	invalid := fmt.Sprintf("Inconclusive. GetDeviceInfo returned %d bytes without a usable PTP operations list.", len(data))
	// StandardVersion, VendorExtensionID, VendorExtensionVersion,
	// PTP string (length includes its UTF-16 terminator), FunctionalMode.
	if len(data) < 9 || u16(data) != 100 {
		return invalid
	}
	end := 9 + 2*int(data[8])
	if len(data) < end+6 || (data[8] != 0 && u16(data[end-2:]) != 0) {
		return invalid
	}
	count := u32(data[end+2:])
	ops := data[end+6:]
	if count == 0 || count > 65536 || int(count) > len(ops)/2 {
		return invalid
	}
	status := "DeleteObject (0x100B) is not advertised in this Wi-Fi session."
	var list strings.Builder
	for i := 0; i < int(count); i++ {
		op := u16(ops[2*i:])
		if op == 0x100B {
			status = "DeleteObject (0x100B) is advertised in this Wi-Fi session."
		}
		if op < 0x1000 || (op>>12 != 1 && op>>12 != 9) {
			return invalid
		}
		fmt.Fprintf(&list, "%04X ", op)
	}
	return fmt.Sprintf("%s\n\nGetDeviceInfo (0x1001) · %d operations\n%s", status, count, strings.TrimSpace(list.String()))
}
