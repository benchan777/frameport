//go:build darwin || mactest

package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Only used by the read-only diagnostic. Survives a reconnect, never a restart.
// A model name alone cannot prove the camera or card is unchanged.
type rememberedPhoto struct {
	cameraName, filename string
	id                   uint32
}

var handleSample rememberedPhoto // guarded by lock

func ordinaryHandle(id uint32) bool {
	return id != 0 && id != 0xffffffff && id != currentImage && id != probeHandle
}

// ids is sorted and unique. Avoid duplicating the optional remembered test.
func nearbyHandles(ids []uint32, remembered uint32) (gap, above uint32) {
	for i := 1; i < len(ids) && gap == 0; i++ {
		for id := ids[i-1] + 1; id < ids[i]; id++ {
			if ordinaryHandle(id) && id != remembered {
				gap = id
				break
			}
		}
	}
	if len(ids) > 0 {
		if id := ids[len(ids)-1] + 1; ordinaryHandle(id) && id != remembered {
			above = id
		}
	}
	return
}

func readPhotoMetadata(c *camera, id uint32) (string, error) {
	info, err := c.transaction(true, 0x1008, nil, id)
	name, _, err := metadata(info, err)
	if err != nil {
		return "", err
	}
	if name == "" || u16(info[51+2*int(info[52]):]) != 0 {
		return "", errors.New("invalid photo metadata")
	}
	return name, nil
}

// This path only reads the gallery index and ObjectInfo. It never calls the
// active probe, changes the gallery, or interprets a missing ID as a deletion.
func macHandleReads(session int, remember bool, index int) (string, error) {
	lock.Lock()
	defer lock.Unlock()
	if cam == nil || version != session || cam.lost || !cam.xe5() || cam.job != nil || cam.opening != 0 || cam.pending || len(cam.ids) == 0 {
		return "", errors.New("Open an idle X-E5 gallery first.")
	}
	activeScan.Store(&scanningConn{cam.Conn, version})
	defer activeScan.Store(nil)
	data, err := cam.get(0xd621)
	if err != nil {
		return "", fmt.Errorf("Gallery index · %w", err)
	}
	ids, err := decodeHandles(data)
	if err != nil || len(ids) == 0 || len(data) != 4+4*len(ids) {
		return "", errors.New("Empty or incomplete gallery index.")
	}
	listed := make(map[uint32]bool, len(ids))
	for _, id := range ids {
		if !ordinaryHandle(id) || listed[id] {
			return "", errors.New("Unexpected or duplicate handle in gallery index.")
		}
		listed[id] = true
	}
	if remember {
		if index < 0 || index >= len(cam.ids) || !listed[cam.ids[index]] {
			return "", errors.New("Select one current photo.")
		}
		id := cam.ids[index]
		name, e := readPhotoMetadata(cam, id)
		if e != nil {
			return "", fmt.Errorf("Cannot verify selection · %w", e)
		}
		if cached := cam.library[id].Name; cached != "" && cached != name {
			return "", errors.New("Selected photo changed. Refresh the gallery.")
		}
		handleSample = rememberedPhoto{cam.name, name, id}
		return fmt.Sprintf("Remembered %s · 0x%08X until quit. Keep the same camera and card.", name, id), nil
	}
	var control uint32
	for _, id := range cam.ids {
		if listed[id] && id != handleSample.id {
			control = id
			break
		}
	}
	if control == 0 && listed[handleSample.id] {
		control = handleSample.id
	}
	if control == 0 {
		return "", errors.New("No matching control photo. Refresh the gallery.")
	}
	slices.Sort(ids)
	var report strings.Builder
	fmt.Fprintf(&report, "Read-only GetObjectInfo comparison · %d listed handles\nNo DeleteObject command. Absence alone does not prove deletion.\n", len(ids))
	var previous uint32
	reason := "remember a photo first"
	switch {
	case handleSample.id == 0:
	case handleSample.cameraName != cam.name:
		reason = "camera name changed"
	case listed[handleSample.id]:
		reason = fmt.Sprintf("0x%08X still listed or reused", handleSample.id)
	default:
		previous = handleSample.id
	}
	gap, above := nearbyHandles(ids, previous)
	for _, test := range []struct {
		label string
		id    uint32
		skip  string
	}{
		{"Gap", gap, "no distinct usable gap"},
		{"Highest + 1", above, "reserved or already covered"},
		{"Previously verified", previous, reason},
	} {
		if test.id == 0 {
			fmt.Fprintf(&report, "\n%s · skipped (%s)\n", test.label, test.skip)
			continue
		}
		fmt.Fprintf(&report, "\n%s · 0x%08X\n", test.label, test.id)
		for _, id := range []uint32{control, test.id} {
			label := "Test"
			if id == control {
				label = "Control"
			}
			fmt.Fprintf(&report, "%s 0x%08X · ", label, id)
			name, e := readPhotoMetadata(cam, id)
			var code rejected
			if errors.As(e, &code) {
				desc := map[rejected]string{0x2019: "device busy", 0x2009: "invalid handle", 0x2005: "unsupported"}[code]
				if desc == "" {
					desc = "rejected"
				}
				fmt.Fprintf(&report, "0x%04X (%s)\n", uint16(code), desc)
				if id == control {
					report.WriteString("Test skipped · control unavailable.\n")
					break
				}
				continue
			}
			if e != nil {
				return "", fmt.Errorf("%s%w", report.String(), e)
			}
			if id == control {
				if cached := cam.library[id].Name; cached != "" && cached != name {
					return report.String() + "Control changed. Comparison stopped.", nil
				}
				report.WriteString("0x2001 (photo metadata verified)\n")
			} else {
				report.WriteString("0x2001 (readable despite absence from index)\n")
			}
		}
	}
	return report.String(), nil
}
