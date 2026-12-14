//go:build darwin || batterytest

package main

import (
	"fmt"
	"strings"
	"time"
)

// Run once on a fresh RAW-enabled gallery connection. No streaming or
// capture commands, and no mode changes after the viewer opens. A missing
// reading or a camera refusal is nonfatal. Loss of framing or failure to
// leave remote mode requires a fresh session, handled by connectGallery.
func (m *macMonitor) beforeViewer(c *camera) error {
	if !m.fresh || !c.xe5() || c.launch != 3 || c.raw.AlreadyOn || !c.raw.Confirmed || c.details[0xdf00] != "6" || m.last != nil {
		m.note = fmt.Sprintf("Passive battery monitoring · fresh %t · RAW %t · Wi-Fi already on %t · DF00 %s · level present %t", m.fresh, c.raw.Confirmed, c.raw.AlreadyOn, c.details[0xdf00], m.last != nil)
		return nil
	}
	m.fresh = false
	m.phase("Before gallery")
	var log strings.Builder
	start := time.Now()
	c.batteryDeadline = start.Add(2500 * time.Millisecond)
	if c.timing != nil {
		c.timing.checked = true
	}
	defer func() {
		c.batteryDeadline = time.Time{}
		if c.timing != nil {
			c.timing.battery = time.Since(start)
		}
		m.note = strings.TrimSpace(log.String())
		c.traceLine(m.note)
	}()
	// A busy camera can go straight to playback. Do not hold up gallery
	// startup with retries of the optional negotiation.
	if _, err := c.call(0x1016, []byte{22, 0}, 0xdf01); err != nil {
		fmt.Fprintf(&log, "Remote mode unavailable · %v\n", err)
		if c.lost {
			return err
		}
		return nil
	}
	if err := readRemoteBattery(c, m); err != nil {
		fmt.Fprintf(&log, "No battery reading · %v\n", err)
		if c.lost {
			return err
		}
	} else if m.last == nil {
		fmt.Fprintln(&log, "No battery level in remote status replies")
	} else {
		fmt.Fprintf(&log, "Connection battery · %d/5 bars at %s\n", m.last.Bars, m.last.Time)
	}
	// Match XApp's return from remote mode. Normal viewer setup sets DF01=20.
	if err := c.set(0xdf00, 6); err != nil {
		return err
	}
	fmt.Fprintln(&log, "Returned to DF00=6")
	return nil
}

func readRemoteBattery(c *camera, m *macMonitor) error {
	b, err := c.get(0xdf2a)
	if err != nil {
		return err
	}
	if len(b) != 4 || u32(b) < 1 || u32(b) > 4 {
		return fmt.Errorf("unsupported remote version")
	}
	// A version read is cheap, while confirming version 3 took 1.54 s
	// on the X-E5. Ask for pending events once, with no delay or retry.
	// Skip confirmation only on a newly received, valid five-bar event.
	if u32(b) == 3 {
		previous := m.last
		_, earlyErr := c.get(0xd212)
		received := earlyErr == nil && m.last != nil && m.last != previous
		result := "no level · using normal confirmation"
		switch {
		case c.lost:
			result = "connection interrupted"
		case earlyErr != nil:
			result = "request declined · using normal confirmation"
		case received:
			result = "level received · skipped DF2A confirmation"
		}
		if c.timing != nil {
			c.timing.early = result
		}
		if c.lost {
			return earlyErr
		}
		if received {
			return nil
		}
	}
	if _, err = c.call(0x1016, b, 0xdf2a); err != nil {
		return err
	}
	for i := 0; i < 3 && m.last == nil; i++ {
		if i > 0 {
			if time.Until(c.batteryDeadline) < 700*time.Millisecond {
				break
			}
			time.Sleep(180 * time.Millisecond)
		}
		if _, err = c.get(0xd212); err != nil {
			return err
		}
	}
	return nil
}
