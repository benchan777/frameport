//go:build darwin || mactest

package main

import (
	"errors"
	"fmt"
	"slices"
)

// Never derive the target from a selection, an index, or a caller parameter.
const probeHandle uint32 = 0x6A4B5C3D

// Protected by the gallery lock, including across confirmation and request races.
var lastProbeSession = -1

func macInvalidHandleProbe(session int, confirmed bool) (string, error) {
	lock.Lock()
	defer lock.Unlock()
	if !confirmed || cam == nil || version != session || cam.lost || !cam.xe5() || cam.job != nil || len(cam.ids) == 0 || cam.opening != 0 || cam.pending {
		return "", errors.New("Probe blocked. Confirm in an idle, connected X-E5 gallery with a test card.")
	}
	if lastProbeSession == session {
		return "", errors.New("Already attempted in this session. No further command sent.")
	}
	const stopped = "Stopped before DeleteObject. "
	if probeHandle == 0 || probeHandle == 0xffffffff || probeHandle == currentImage || cam.current == probeHandle || cam.direct == probeHandle || cam.seen[probeHandle] || slices.Contains(cam.ids, probeHandle) {
		return stopped + "Reserved or known handle.", nil
	}
	activeScan.Store(&scanningConn{cam.Conn, version})
	defer activeScan.Store(nil)
	data, err := cam.get(0xd621)
	if err != nil {
		return "", fmt.Errorf("%sGallery index · %w", stopped, err)
	}
	ids, err := decodeHandles(data)
	if err != nil || len(ids) == 0 || len(data) != 4+4*len(ids) || slices.Contains(ids, probeHandle) || slices.Contains(ids, uint32(0)) || slices.Contains(ids, uint32(0xffffffff)) {
		return stopped + "Missing or invalid gallery index, or test handle in use.", nil
	}
	prefix := fmt.Sprintf("Test handle 0x%08X absent from gallery · %d entries\n", probeHandle, len(ids))
	_, err = cam.transaction(true, 0x1008, nil, probeHandle)
	if err == nil {
		return prefix + stopped + "GetObjectInfo succeeded.", nil
	}
	if !errors.Is(err, rejected(0x2009)) {
		return "", fmt.Errorf("%s%sGetObjectInfo · %w", prefix, stopped, err)
	}
	prefix += "GetObjectInfo · 0x2009 (invalid handle)\nDeleteObject · "
	// One attempt only, even if the response is lost. Format 0 is the PTP
	// unused format parameter for a single, non-wildcard handle.
	lastProbeSession = session
	_, err = cam.transaction(true, 0x100b, nil, probeHandle, 0)
	var code rejected
	if err == nil {
		return prefix + "0x2001 · Unexpected success. Stop and check the card. File effects unknown.", nil
	}
	if !errors.As(err, &code) {
		return "", fmt.Errorf("%soutcome unknown. Check the card. %w", prefix, err)
	}
	message := "Inconclusive response."
	switch code {
	case 0x2005:
		message = "Operation unsupported in this Wi-Fi session."
	case 0x2009:
		message = "Invalid handle. Consistent with handle validation, but does not establish deletion support."
	case 0x200f:
		message = "Access denied in this session."
	case 0x200d:
		message = "Object reported protected. Unexpected for an invalid handle."
	case 0x2019:
		message = "Camera busy. No retry."
	}
	return fmt.Sprintf("%s0x%04X · %s\nDeletion of a valid photo remains untested.", prefix, uint16(code), message), nil
}
