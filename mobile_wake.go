//go:build android || mobiletest

package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

var phoneIntervals struct {
	sync.Mutex
	run      *intervalRun
	evidence []string
}

// The main looper checks the bonded address before emitting an observation.
// Keep raw addresses out of the UI and restore the company ID omitted by ScanRecord.
func phoneObservation(r deviceReply) bool {
	switch r.Key {
	case "wakeDetail", "standbyDetail":
		wakeNote("%s", r.Text)
	case "finalPower":
		if !diagnosticsOff.Load() {
			_, label := remoteSwitch(r.Data)
			wakeNote("Disconnect · %s", label)
		}
	case "standbyAd":
		if !diagnosticsOff.Load() {
			label, _ := afterRelease(r.Text, append([]byte{0xd8, 4}, r.Data...), "paired", "paired")
			wakeNote("After release · %.4s · %s · %s · %.3f s since scan start", r.Text, rssiText(r.DBM), label, time.Duration(r.Elapsed).Seconds())
		}
	case "standbyEnd":
		wakeNote("%s", r.Text)
	case "intervalBegin", "intervalDetail", "intervalAd", "intervalEnd":
		phoneIntervals.Lock()
		defer phoneIntervals.Unlock()
		switch r.Key {
		case "intervalDetail":
			if phoneIntervals.run != nil && len(phoneIntervals.evidence) < 40 {
				phoneIntervals.evidence = append(phoneIntervals.evidence, r.Text)
			}
		case "intervalBegin":
			phoneIntervals.evidence = nil
			phoneIntervals.run = &intervalRun{start: time.Now()}
			bleUI.Lock()
			bleUI.Running = true
			bleUI.Result = "Listening for standby broadcasts…"
			bleUI.Details = ""
			bleUI.Count = 0
			bleUI.Unlock()
		case "intervalAd":
			if run := phoneIntervals.run; run != nil {
				run.add(run.start.Add(time.Duration(r.Elapsed)), r.Text, append([]byte{0xd8, 4}, r.Data...), "paired", "paired", r.DBM)
				bleUI.Lock()
				bleUI.Count = len(run.rows)
				bleUI.Unlock()
			}
		case "intervalEnd":
			why, summary, _ := strings.Cut(r.Text, "\n")
			intervalDone(phoneIntervals.run, why)
			bleUI.Lock()
			if bleUI.Details == "" {
				bleUI.Details = "Frameport " + appVersion + " · Android interval test\n" + why
			}
			if summary != "" {
				bleUI.Result += "\n" + summary
				bleUI.Details += "\n" + summary
			}
			if len(phoneIntervals.evidence) > 0 {
				bleUI.Details += "\nPaired records · first 40\n" + strings.Join(phoneIntervals.evidence, "\n")
			}
			bleUI.Unlock()
			phoneIntervals.evidence = nil
			phoneIntervals.run = nil
		}
	default:
		return false
	}
	return true
}

func phoneWakeAction(op string) (any, error) {
	switch op {
	case "wakeMeasure", "wakeCancel":
		if op == "wakeMeasure" && (configActive() || phoneBLE.Load() != nil || bleSnapshot(false).Running) {
			return nil, errors.New("Finish the current Bluetooth task first.")
		}
		if _, err := dispatch(context.Background(), 90*time.Second, deviceCall{Op: op}); err != nil {
			return nil, err
		}
	case "wakeSignal":
		if l := phoneBLE.Load(); l != nil && l.job == nil && l.ctx.Err() == nil {
			select {
			case outbox <- deviceCall{Op: op, Session: l.id}:
			default:
			}
		}
	}
	return bleSnapshot(op == "intervalReport"), nil
}

func (l *phoneLink) samplePower(phase string) {
	var b []byte
	if l.props[powerKey]&2 != 0 {
		var err error
		b, err = l.read(powerKey)
		if err != nil {
			wakeNote("%s · F90F read failed · %v", phase, err)
		}
	}
	if !diagnosticsOff.Load() {
		_, label := remoteSwitch(b)
		wakeNote("%s · %s · properties 0x%X", phase, label, l.props[powerKey])
	}
	if len(b) == 2 {
		l.wake.classify(phase, u16(b))
	}
	phoneGuard.Lock()
	defer phoneGuard.Unlock()
	if phoneBLE.Load() == l && l.ctx.Err() == nil {
		showOrigin(l.wake.origin)
	}
}
