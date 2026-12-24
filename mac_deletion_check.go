//go:build darwin || mactest

package main

import (
	"errors"
	"fmt"
	"strings"
)

// Temporary Mac diagnostic. Use only metadata reads on the existing gallery connection.
// The DeleteObject code is compared to data returned by the camera.
func macDeletionCheck(session, index int) (string, error) {
	lock.Lock()
	defer lock.Unlock()
	if cam == nil || session != version || cam.lost {
		return "", errors.New("Reconnect the Wi-Fi gallery to check support.")
	}
	activeScan.Store(&scanningConn{cam.Conn, version})
	defer activeScan.Store(nil)
	var report []string
	// A rejected operation leaves PTP aligned. A transport error ends the check.
	read := func(label string, op uint16, args ...uint32) ([]byte, error) {
		b, err := cam.call(op, nil, args...)
		var code rejected
		if errors.As(err, &code) {
			report = append(report, fmt.Sprintf("%s · inconclusive (reply 0x%04X)", label, uint16(code)))
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%s%s · %w", strings.Join(report, "\n")+"\n", label, err)
		}
		if len(b) == 0 {
			report = append(report, label+" · inconclusive (0 bytes)")
		}
		return b, nil
	}
	data, err := read("GetDeviceInfo", 0x1001)
	if err != nil {
		return "", err
	}
	if len(data) > 0 {
		report = append(report, deletionReport(data))
	}
	var sample uint32
	if index >= 0 && index < len(cam.ids) {
		b, err := read("GetObjectInfo", 0x1008, cam.ids[index])
		if err != nil {
			return "", err
		}
		if len(b) > 0 {
			if name, _, e := metadata(b, nil); e == nil {
				sample = u32(b)
				protection := u16(b[6:])
				state := "unknown"
				switch protection {
				case 0:
					state = "unprotected"
				case 1:
					state = "protected (read-only)"
				}
				report = append(report, fmt.Sprintf("%s · %s (0x%04X) · storage 0x%08X", name, state, protection, sample))
			} else {
				report = append(report, "Photo protection inconclusive (invalid metadata)")
			}
		}
	} else {
		report = append(report, "No photo available for protection check.")
	}
	ids, err := read("GetStorageIDs", 0x1004)
	if err != nil {
		return "", err
	}
	// Prefer the sampled photo's storage ID even if enumeration is unavailable.
	stores := []uint32{}
	add := func(id uint32) {
		if id == 0 || id == 0xffffffff {
			return
		}
		for _, existing := range stores {
			if existing == id {
				return
			}
		}
		stores = append(stores, id)
	}
	add(sample)
	if len(ids) >= 4 && u32(ids) <= 16 && len(ids) == 4+4*int(u32(ids)) {
		for i := 4; i < len(ids); i += 4 {
			add(u32(ids[i:]))
		}
	} else if len(ids) > 0 {
		report = append(report, "Invalid storage list.")
	}
	if len(stores) == 0 {
		report = append(report, "Storage access inconclusive (no usable storage ID).")
	}
	for _, id := range stores {
		label := fmt.Sprintf("Storage 0x%08X", id)
		b, err := read(label, 0x1005, id)
		if err != nil {
			return "", err
		}
		if len(b) > 0 {
			report = append(report, label+" · "+storageAccess(b))
		}
	}
	return strings.Join(report, "\n\n"), nil
}

func storageAccess(b []byte) string {
	// StorageType, FilesystemType, AccessCapability, capacity and free space.
	if len(b) < 26 {
		return fmt.Sprintf("inconclusive (%d bytes, incomplete StorageInfo)", len(b))
	}
	value := u16(b[4:])
	desc := "unknown"
	switch value {
	case 0:
		desc = "read/write"
	case 1:
		desc = "read-only"
	case 2:
		desc = "read-only with object deletion allowed"
	}
	return fmt.Sprintf("AccessCapability 0x%04X · %s", value, desc)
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
