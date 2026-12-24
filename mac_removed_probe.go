//go:build darwin || mactest

package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// In-memory only. The read-only comparison and ordinary gallery selections
// cannot set or replace this baseline. All access is serialized by lock.
type removedBaseline struct {
	session                    int
	peripheral, network, model string
	target, control            probePhoto
	remaining                  []uint32
}
type probePhoto struct {
	id, storage, size uint32
	name, stamp       string
}

var removedPlan *removedBaseline

func probeInventory(c *camera) ([]uint32, error) {
	b, e := c.get(0xd621)
	if e != nil {
		return nil, e
	}
	ids, e := decodeHandles(b)
	if e != nil || len(b) != 4+4*len(ids) {
		return nil, errors.New("incomplete camera index")
	}
	slices.Sort(ids)
	for i, id := range ids {
		if !ordinaryHandle(id) || (i > 0 && ids[i-1] == id) {
			return nil, errors.New("reserved or duplicate handle")
		}
	}
	return ids, nil
}

func probeIdentity(c *camera, id uint32) (probePhoto, error) {
	b, e := c.transaction(true, 0x1008, nil, id)
	name, size, e := metadata(b, e)
	if e != nil {
		return probePhoto{}, e
	}
	if name == "" || u16(b[51+2*int(b[52]):]) != 0 || u32(b) == 0 || u32(b) == 0xffffffff || size == 0 || size == 0xffffffff || captureTime(b) == "" {
		return probePhoto{}, errors.New("missing photo identity or storage metadata")
	}
	if cached := c.library[id].Name; cached != "" && cached != name {
		return probePhoto{}, errors.New("gallery photo changed")
	}
	return probePhoto{id, u32(b), size, name, captureTime(b)}, nil
}

func removedNetwork() string {
	radioLock.Lock()
	defer radioLock.Unlock()
	return status.Network
}

func macRemovedProbe(q request) (any, error) {
	lock.Lock()
	defer lock.Unlock()
	preparing := q.Action == "macPrepareRemoved"
	if preparing {
		removedPlan = nil
	}
	if cam == nil || version != q.Version || cam.lost || !cam.xe5() || cam.pending || cam.opening != 0 || cam.job != nil || lastProbeSession == version {
		return nil, errors.New("Open a fresh idle X-E5 gallery before testing.")
	}
	peripheral, network := rememberedCamera(), removedNetwork()
	if peripheral == "" || network == "" {
		return nil, errors.New("Use automatic Bluetooth and Wi-Fi connection for this diagnostic.")
	}
	activeScan.Store(&scanningConn{cam.Conn, version})
	defer activeScan.Store(nil)
	if preparing {
		if q.Index < 0 || q.Index >= len(cam.ids) {
			return nil, errors.New("Select one disposable photo.")
		}
		ids, e := probeInventory(cam)
		if e != nil {
			return nil, e
		}
		target := cam.ids[q.Index]
		pos, ok := slices.BinarySearch(ids, target)
		if !ok || len(ids) < 2 || !ordinaryHandle(target) {
			return nil, errors.New("Use at least two separate disposable photos.")
		}
		selected, e := probeIdentity(cam, target)
		if e != nil {
			return nil, e
		}
		remaining := slices.Delete(ids, pos, pos+1)
		control, e := probeIdentity(cam, remaining[0])
		if e != nil {
			return nil, e
		}
		if selected.storage != control.storage || selected.name == control.name {
			return nil, errors.New("Cannot verify distinct photos on one storage device.")
		}
		removedPlan = &removedBaseline{version, peripheral, network, cam.name, selected, control, remaining}
		return map[string]any{"token": version, "photo": fmt.Sprintf("%s · 0x%08X", selected.name, target)}, nil
	}
	p := removedPlan
	if q.Action != "macRunRemoved" || !q.Enabled || q.Option != "same-spare-disposable" || p == nil || q.Token != p.session || p.session >= version || p.peripheral != peripheral || p.network != network || p.model != cam.name {
		return nil, errors.New("Blocked. Prepare a sample, reconnect to the same camera and confirm the test.")
	}
	return runRemovedProbe(cam, p)
}

func runRemovedProbe(c *camera, p *removedBaseline) (string, error) {
	id := p.target.id
	if !ordinaryHandle(id) || id == p.control.id || c.current == id || c.direct == id || c.seen[id] || slices.Contains(c.ids, id) || slices.Contains(p.remaining, id) || !slices.Contains(c.ids, p.control.id) {
		return "Blocked. Handle reserved, present or reused, or control missing. No DeleteObject sent.", nil
	}
	var log strings.Builder
	fmt.Fprintf(&log, "Previously verified %s · 0x%08X · %d remaining expected\n", p.target.name, id, len(p.remaining))
	stop := func(e error) (string, error) {
		return "", fmt.Errorf("%sStopped before DeleteObject · %w", log.String(), e)
	}
	for i, delay := range []time.Duration{0, 500 * time.Millisecond, 1500 * time.Millisecond} {
		time.Sleep(delay)
		ids, e := probeInventory(c)
		if e != nil {
			return stop(e)
		}
		if !slices.Equal(ids, p.remaining) {
			return stop(errors.New("inventory differs from the expected single removal"))
		}
		control, e := probeIdentity(c, p.control.id)
		if e != nil {
			return stop(e)
		}
		if control != p.control {
			return stop(errors.New("control metadata changed"))
		}
		fmt.Fprintf(&log, "Round %d · inventory matched · control 0x%08X verified · ", i+1, control.id)
		_, e = c.transaction(true, 0x1008, nil, id)
		if e == nil {
			return stop(errors.New("target readable"))
		}
		if !errors.Is(e, rejected(0x2019)) {
			return stop(e)
		}
		log.WriteString("target 0x2019\n")
	}
	// Recheck immediately before sending. Never retry, even on a lost reply.
	ids, e := probeInventory(c)
	if e != nil {
		return stop(e)
	}
	if !slices.Equal(ids, p.remaining) || removedNetwork() != p.network || rememberedCamera() != p.peripheral {
		return stop(errors.New("inventory or camera changed"))
	}
	removedPlan = nil
	lastProbeSession = version
	_, e = c.transaction(true, 0x100b, nil, id, 0)
	var code rejected
	switch {
	case e == nil:
		log.WriteString("DeleteObject · 0x2001 unexpected success. Inspect the card.\n")
	case errors.As(e, &code):
		fmt.Fprintf(&log, "DeleteObject · 0x%04X\n", uint16(code))
	default:
		return "", fmt.Errorf("%sDeleteObject outcome unknown. Inventory unavailable. Inspect the card. %w", log.String(), e)
	}
	after, e := probeInventory(c)
	if e != nil {
		return "", fmt.Errorf("%sPost-test inventory unavailable. Inspect the card. %w", log.String(), e)
	}
	fmt.Fprintf(&log, "Gallery before %d · after %d · ", len(ids), len(after))
	if !slices.Equal(ids, after) {
		for _, id := range ids {
			if _, ok := slices.BinarySearch(after, id); !ok {
				fmt.Fprintf(&log, "missing 0x%08X ", id)
			}
		}
		for _, id := range after {
			if _, ok := slices.BinarySearch(ids, id); !ok {
				fmt.Fprintf(&log, "added 0x%08X ", id)
			}
		}
		c.lost = true
		c.Close()
		return "", fmt.Errorf("%s\nInventory changed. Stop and inspect the card. %w", log.String(), errSessionLost)
	}
	log.WriteString("same listed handles. Deletion of valid files remains unverified.")
	return log.String(), nil
}
