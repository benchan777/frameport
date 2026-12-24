//go:build darwin || mactest

package main

import (
	"errors"
	"fmt"
	"slices"
	"time"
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
	// Each round starts with a fresh index and a live metadata read. Never
	// carry a successful control or an invalid-handle reply across rounds.
	prefix := fmt.Sprintf("Test handle 0x%08X · GetObjectInfo comparison\n", probeHandle)
	var control uint32
	invalidConfirmed := false
	delays := [...]time.Duration{0, 500 * time.Millisecond, 1500 * time.Millisecond}
	for i, delay := range delays {
		if delay > 0 {
			time.Sleep(delay)
		}
		prefix += fmt.Sprintf("Attempt %d/%d · wait %s\n", i+1, len(delays), delay)
		data, err := cam.get(0xd621)
		if err != nil {
			return "", fmt.Errorf("%s%sGallery index · %w", prefix, stopped, err)
		}
		ids, err := decodeHandles(data)
		if err != nil || len(ids) == 0 || len(data) != 4+4*len(ids) || slices.Contains(ids, probeHandle) || slices.Contains(ids, uint32(0)) || slices.Contains(ids, uint32(0xffffffff)) {
			return prefix + stopped + "Missing or invalid gallery index, or test handle in use.", nil
		}
		if i == 0 {
			for _, id := range ids {
				if id != currentImage && slices.Contains(cam.ids, id) {
					control = id
					break
				}
			}
		}
		if control == 0 || !slices.Contains(ids, control) {
			return prefix + stopped + "No matching control photo in the current gallery.", nil
		}
		prefix += fmt.Sprintf("Test handle absent · %d entries\nControl 0x%08X · ", len(ids), control)
		info, err := cam.transaction(true, 0x1008, nil, control)
		if err == nil {
			name, _, parseErr := metadata(info, nil)
			if parseErr != nil || name == "" || u16(info[51+2*int(info[52]):]) != 0 || (cam.library[control].Name != "" && cam.library[control].Name != name) {
				return prefix + stopped + "Invalid or changed control metadata.", nil
			}
			prefix += "0x2001 (photo metadata verified)\nTest · "
			_, err = cam.transaction(true, 0x1008, nil, probeHandle)
			if err == nil {
				return prefix + stopped + "GetObjectInfo succeeded.", nil
			}
			if errors.Is(err, rejected(0x2009)) {
				invalidConfirmed = true
				prefix += "0x2009 (invalid handle)\nDeleteObject · "
				break
			}
		}
		if !errors.Is(err, rejected(0x2019)) {
			return "", fmt.Errorf("%s%sGetObjectInfo · %w", prefix, stopped, err)
		}
		prefix += "0x2019 (device busy)\n"
		if i == len(delays)-1 {
			return prefix + stopped + "Metadata retry limit reached.", nil
		}
	}
	if !invalidConfirmed {
		return prefix + stopped + "Invalid handle unconfirmed.", nil
	}
	// One attempt only, even if the response is lost. Format 0 is the PTP
	// unused format parameter for a single, non-wildcard handle.
	lastProbeSession = session
	_, err := cam.transaction(true, 0x100b, nil, probeHandle, 0)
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
