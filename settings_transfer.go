package main

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// XApp 2.7.6(1) uses the BLE file service independently of the photo session.
const (
	backupRequest  = "F14E7A88-6F57-4872-A69B-B47EF3295C9B"
	backupState    = "11438C83-CFB0-4511-841B-759E0D2321C8"
	restoreRequest = "F1897EB9-A9AA-40F0-8CE6-2FA7915BC459"
	restoreState   = "4B3A413C-230F-42BC-B3ED-B1DB2EADEE82"
	fileInfo       = "C922AC69-9480-4348-8F4B-9EE29BC30D1D"
	fileBlock      = "AC0C799A-FA6C-4DF5-BBC5-BB95CCE7E6EA"
	blockSize      = "7F3400FE-17E7-4B80-8A0E-81B0343C1B49"
	fileState      = "2E27ED9F-5506-41CD-BA48-DAC06669AD95"
	fileIndex      = "051DD980-DF9D-4472-A2E1-35811DD24EE1"
	fileResult     = "68052E8A-FB91-404F-8847-0EB4BE24308C"
	segment        = 120
	maxSettings    = 4 << 20
)

type fileEvent struct {
	kind, key string
	data      []byte
	err       error
}
type settingsWire struct {
	// Android read-only stats jobs share cancellation across the two links.
	stop                  chan struct{}
	stopCleanup           bool
	recheckLens           func() error
	send                  func(fileEvent)
	events                chan fileEvent
	lost                  chan struct{}
	pending               []fileEvent
	progress              func(int, int)
	trace                 func(string)
	timeout               time.Duration
	active                bool
	reconnected           bool        // Final stats connection. A same-link retry is still allowed.
	deferredSubscriptions []fileEvent // Initial stats link only.
	setup                 []fileEvent
	setupValues           map[string][]byte
	probeAfter            time.Duration
}

const powerKey = "F90F7D3A-3B64-45C6-AB21-933900184837"

// BTCameraService.firstDiscoverCharacteristics, analyzeWriteDescriptor
// and secondDiscoverCharacteristics in XApp 2.7.6(1). The first four
// subscriptions precede the status reads. No Wi-Fi launch or settings writes.
func settingsSetup(props func(string) uint) []fileEvent {
	keys := subscriptions()
	var ops []fileEvent
	subscribe := func(group []string) {
		for _, k := range group {
			if props(k)&0x30 != 0 {
				ops = append(ops, fileEvent{kind: "subscribe", key: k})
			}
		}
	}
	subscribe(keys[:4])
	for _, k := range []string{transfer, ap, loggingSetting, powerKey, remoteBootSetting} {
		if props(k)&2 != 0 {
			ops = append(ops, fileEvent{kind: "read", key: k})
		}
	}
	subscribe(keys[4:])
	return ops
}

func (w *settingsWire) prepare() error {
	count := 0
	ops := w.setup
	for len(ops) > 0 {
		op := ops[0]
		ops = ops[1:]
		b, err := w.do(op.kind, op.key, nil)
		if err != nil {
			return fmt.Errorf("Bluetooth setup · %s %s · %w", op.kind, op.key[:4], err)
		}
		if op.kind == "read" && w.setupValues != nil {
			w.setupValues[op.key] = b
			// XApp PowerKeyStateValue.Invalid is zero. Only on a short
			// stats setup, use that signal to register the remaining updates
			// and read F90F once more. It isn't itself a transfer status.
			if op.key == powerKey && len(b) == 2 && u16(b) == 0 && len(w.deferredSubscriptions) > 0 {
				w.trace("Power status unknown · adding full subscriptions and rechecking F90F")
				ops = append(ops, w.deferredSubscriptions...)
				ops = append(ops, op)
				w.deferredSubscriptions = nil
			}
		}
		if op.kind == "subscribe" {
			count++
			w.trace("Subscribed · " + op.key[:4])
		} else if len(b) == 2 {
			w.trace(fmt.Sprintf("Status %s · 0x%04X", op.key[:4], u16(b)))
		} else {
			w.trace(fmt.Sprintf("Status %s · %d bytes", op.key[:4], len(b)))
		}
	}
	w.trace(fmt.Sprintf("Bluetooth setup complete · %d general subscriptions", count))
	return nil
}

func shortValue(n uint16) []byte { return le.AppendUint16(nil, n) }
func settingsSum(data []byte) (s uint16) {
	for _, v := range data {
		s += uint16(v)
	}
	return
}

func (w *settingsWire) do(kind, key string, data []byte) ([]byte, error) {
	// Finish an outstanding GATT operation before issuing the file cancel.
	if !w.stopCleanup {
		select {
		case <-w.stop:
			return nil, errStatsStopped
		default:
		}
	}
	// CoreBluetooth can deliver a state notification before the write or read
	// callback that triggered it. Preserve its ordering without issuing a second I/O.
	select {
	case <-w.lost:
		return nil, errors.New("Bluetooth disconnected")
	default:
	}
	if kind == "state" {
		if len(w.pending) > 0 {
			e := w.pending[0]
			w.pending = w.pending[1:]
			if e.key != key {
				return nil, errors.New("unexpected camera state")
			}
			return e.data, e.err
		}
	} else {
		w.send(fileEvent{kind: kind, key: key, data: data})
	}
	timeout := w.timeout
	// If the streamlined setup gives no initial readiness notification,
	// reconnect with the original subscriptions before opening any file.
	quickReadiness := kind == "state" && key == vitalState && !w.reconnected && !w.active
	if w.stop != nil && kind == "state" && key == vitalState && w.reconnected {
		timeout = min(timeout, 6*time.Second)
	}
	if quickReadiness {
		timeout = min(timeout, 4*time.Second)
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var stopped <-chan struct{}
	if kind == "state" && !w.stopCleanup {
		stopped = w.stop
	}
	var probe <-chan time.Time
	if kind == "state" && key == backupState && w.probeAfter > 0 {
		t := time.NewTimer(w.probeAfter)
		defer t.Stop()
		probe = t.C
	}
	for {
		select {
		case <-w.lost:
			return nil, errors.New("Bluetooth disconnected")
		case <-stopped:
			return nil, errStatsStopped
		case <-probe:
			probe = nil
			w.send(fileEvent{kind: "probe", key: backupState})
		case <-timer.C:
			if quickReadiness {
				w.trace("No initial 2F6C response · falling back to full setup")
				return nil, errStatsNotReady
			}
			if kind == "state" && key == backupState {
				return nil, errors.New("F14E was acknowledged, but the camera did not report backup readiness on 1143. Keep the X-E5 awake, close camera menus and disconnect XApp before retrying")
			}
			return nil, fmt.Errorf("no response to %s on %s", kind, key[:4])
		case e := <-w.events:
			if e.err != nil {
				return nil, e.err
			}
			if e.kind == kind && e.key == key {
				return e.data, nil
			}
			if e.kind == "state" && kind == "state" {
				return nil, fmt.Errorf("expected %s notification, got %s", key[:4], e.key[:4])
			}
			if e.kind == "state" && len(w.pending) < 4 {
				w.pending = append(w.pending, e)
				continue
			}
			return nil, fmt.Errorf("unexpected %s on %s", e.kind, e.key[:4])
		}
	}
}
func (w *settingsWire) write(key string, b []byte) error { _, err := w.do("write", key, b); return err }
func (w *settingsWire) begin(restore bool) error {
	state, req := backupState, backupRequest
	if restore {
		state, req = restoreState, restoreRequest
	}
	return w.beginRequest(state, req, 1)
}
func (w *settingsWire) beginRequest(state, req string, kind uint16) error {
	w.trace("Subscribing to " + state[:4] + " and file updates")
	for _, k := range []string{fileState, state} {
		if _, err := w.do("subscribe", k, nil); err != nil {
			return err
		}
		w.trace("Subscribed · " + k[:4])
	}
	w.trace("Request " + req[:4])
	if err := w.write(req, shortValue(kind)); err != nil {
		return err
	}
	w.trace(req[:4] + " write acknowledged · waiting for " + state[:4])
	b, err := w.do("state", state, nil)
	if err != nil {
		return err
	}
	if len(b) != 2 {
		return fmt.Errorf("unexpected %s response length · %d bytes", state[:4], len(b))
	}
	w.trace(fmt.Sprintf("%s · state %d", state[:4], u16(b)))
	if state == vitalState && req == vitalRequest && kind == 2 {
		switch u16(b) {
		case 0:
			if err := w.retryVitalRequest(); err != nil {
				return err
			}
		case 1:
		default:
			return fmt.Errorf("unexpected camera stats state %d", u16(b))
		}
	} else if u16(b) != 1 {
		return errors.New("the X-E5 declined the request. Close camera menus and check the battery")
	}
	w.active = true
	w.trace("Camera ready · 120-byte blocks · file 0")
	if err = w.write(blockSize, words(segment)); err != nil {
		return err
	}
	return w.write(fileIndex, words(0))
}
func (w *settingsWire) state() (uint16, error) {
	b, err := w.do("state", fileState, nil)
	if err != nil {
		return 0, err
	}
	if len(b) < 4 {
		return 0, errors.New("incomplete transfer status")
	}
	if u16(b) == 0 {
		return 0, errors.New("the camera reported a transfer error")
	}
	if u16(b) != 2 {
		w.trace(fmt.Sprintf("File state %d · sequence %d", u16(b), u16(b[2:])))
	}
	return u16(b), nil
}

func (w *settingsWire) finish() error {
	w.active = false // Never follow an uncertain completion with another result.
	w.trace("Acknowledging file transfer")
	if err := w.write(fileResult, shortValue(3)); err != nil {
		return err
	}
	w.trace("Finish write acknowledged")
	return nil
}

// Only return bytes alongside an error for a completed, checksummed transfer
// whose file metadata could not be verified. Keep the header local for review.
type backupInfoError struct {
	reason string
	header []byte
}

func (e *backupInfoError) Error() string { return e.reason }

// RFC 1950 header, DEFLATE with up to a 32 KiB window.
func hasZlibHeader(data []byte) bool {
	return len(data) >= 2 && data[0]&15 == 8 && data[0]>>4 <= 7 && (int(data[0])*256+int(data[1]))%31 == 0
}

// C922 on X-E5 firmware 01.12 reports the expanded length. Read through
// EOF to verify Adler-32, without retaining the expanded settings. A
// bytes.Reader also lets us reject bytes following the single zlib stream.
func expandedSettingsSize(data []byte) (int, error) {
	src := bytes.NewReader(data)
	r, err := zlib.NewReader(src)
	if err != nil {
		return 0, errors.New("Invalid zlib header")
	}
	defer r.Close()
	n, err := io.Copy(io.Discard, io.LimitReader(r, maxSettings+1))
	switch {
	case n > maxSettings:
		return 0, errors.New("Expanded settings exceed the backup limit")
	case err != nil:
		return 0, errors.New("Compressed settings are incomplete or the zlib checksum failed")
	case n == 0:
		return 0, errors.New("Compressed settings are empty")
	case src.Len() != 0:
		return 0, errors.New("Unexpected data after compressed settings")
	}
	return int(n), nil
}

// XApp reads a NUL-terminated name and a little-endian size at byte 40.
// Never use a camera-supplied name as a path or print it in diagnostics.
func checkBackupInfo(info, data []byte, separateSum bool, trace func(string)) error {
	size := len(data)
	if len(info) < 44 {
		trace(fmt.Sprintf("C922 · header %d B · expected at least 44 B", len(info)))
		return &backupInfoError{"Incomplete camera file header", info}
	}
	field, _, _ := bytes.Cut(info[:40], []byte{0})
	end := len(field)
	for end > 0 && (field[end-1] == ' ' || field[end-1] == 0xff) {
		end--
	}
	name := string(field[:end])
	label := "backup.dat"
	validName := len(name) == len("backup.dat") && strings.EqualFold(name, "backup.dat")
	switch {
	case name == "":
		label = "empty"
	case !validName:
		label = fmt.Sprintf("unexpected (%d B)", len(name))
	case string(field) != "backup.dat":
		label = "backup.dat (normalized)"
	}
	declared := int(u32(info[40:44]))
	trace(fmt.Sprintf("C922 · header %d B · name %s · reported %d B · payload %d B · including checksum %d B", len(info), label, declared, size, size+2))
	if !validName {
		return &backupInfoError{"Unexpected camera filename", info}
	}
	switch {
	case hasZlibHeader(data):
		expanded, err := expandedSettingsSize(data)
		if err != nil {
			return &backupInfoError{err.Error(), info}
		}
		trace(fmt.Sprintf("zlib verified · compressed %d B · expanded %d B · C922 %d B", size, expanded, declared))
		if declared != expanded {
			return &backupInfoError{fmt.Sprintf("Camera reported %d bytes but settings expand to %d bytes", declared, expanded), info}
		}
	case declared == size:
		trace("File size matches the settings payload")
	case separateSum && declared == size+2:
		// Accept an exact wire count only for a distinct two-byte terminator.
		// The checksum itself is never part of the saved settings.
		trace("File size matches payload plus separate checksum")
	default:
		return &backupInfoError{fmt.Sprintf("Camera reported %d bytes for a %d-byte payload", declared, size), info}
	}
	return nil
}

// The final packet can hold just the checksum, or data followed by the checksum.
func (w *settingsWire) receive() (data []byte, err error) {
	if err = w.begin(false); err != nil {
		return nil, err
	}
	data, separateSum, err := w.receivePayload()
	if err != nil {
		return nil, err
	}
	info, e := w.do("read", fileInfo, nil)
	if e != nil {
		w.trace("C922 read failed · " + e.Error())
		return data, &backupInfoError{"Camera file details unavailable", nil}
	}
	if e = checkBackupInfo(info, data, separateSum, w.trace); e != nil {
		return data, e
	}
	return data, nil
}

// The settings and vital report requests share the BLE file transport.
func (w *settingsWire) receivePayload() (data []byte, separateSum bool, err error) {
	final := false
	var checksum uint16
	var seq, first int
	for {
		state, e := w.state()
		if e != nil {
			return nil, false, e
		}
		if state == 3 && final {
			break
		}
		if final || (state != 1 && state != 2) {
			return nil, false, fmt.Errorf("unexpected transfer state %d after %d blocks", state, seq)
		}
		b, e := w.do("read", fileBlock, nil)
		if e != nil {
			return nil, false, e
		}
		if len(b) < 6 {
			return nil, false, errors.New("short file block")
		}
		n := int(u32(b[2:]))
		final = u16(b) == 0xffff
		if seq == 0 && u16(b) == 1 {
			first = 1
		} // Accept either numbering base and enforce continuity.
		if n < 1 || (final && n < 2) || n > segment+2 || n > len(b)-6 || (!final && (n > segment || int(u16(b)) != seq+first)) {
			return nil, false, fmt.Errorf("invalid file block %d (sequence %d, size %d)", seq, u16(b), n)
		}
		part := b[6 : 6+n]
		if final {
			separateSum = n == 2
			checksum = u16(part[n-2:])
			part = part[:n-2]
		}
		if len(data)+len(part) > maxSettings {
			return nil, false, errors.New("file exceeds the transfer limit")
		}
		data = append(data, part...)
		// Bound the trace so the terminal status and header remain visible.
		if seq < 24 || seq%1000 == 0 || final {
			w.trace(fmt.Sprintf("Block %d · state %d · sequence %d · size %d · total %d B", seq, state, u16(b), n, len(data)))
		}
		seq++
		w.progress(len(data), 0)
	}
	if len(data) == 0 || checksum != settingsSum(data) {
		return nil, false, errors.New("file checksum failed")
	}
	w.trace(fmt.Sprintf("Checksum verified · %d B · separate checksum %t · reading C922", len(data), separateSum))
	return data, separateSum, nil
}

// XApp's PartialData serializer appends a two-byte field outside the declared
// length on every write. Only the final payload also carries the checksum inside.
func restoreBlock(data []byte, offset int, sum uint16) []byte {
	end := min(offset+segment, len(data))
	seq := uint16(offset / segment)
	n := end - offset
	tail := uint16(0)
	if end == len(data) {
		seq = 0xffff
		n += 2
		tail = sum
	}
	b := le.AppendUint32(shortValue(seq), uint32(n))
	b = append(b, data[offset:end]...)
	if seq == 0xffff {
		b = le.AppendUint16(b, tail)
	}
	return le.AppendUint16(b, tail)
}

func (w *settingsWire) transmit(data []byte) error {
	if len(data) == 0 || len(data) > maxSettings {
		return errors.New("invalid settings length")
	}
	if err := w.begin(true); err != nil {
		return err
	}
	info := make([]byte, 44)
	copy(info, "backup.dat")
	le.PutUint32(info[40:], uint32(len(data)))
	if err := w.write(fileInfo, info); err != nil {
		return err
	}
	state, err := w.state()
	if err != nil {
		return err
	}
	if state != 1 {
		return fmt.Errorf("camera did not start restore (state %d)", state)
	}
	sum := settingsSum(data)
	for offset := 0; offset < len(data); offset += segment {
		if offset%12000 == 0 || offset+segment >= len(data) {
			w.trace(fmt.Sprintf("Sending block %d of %d", offset/segment+1, (len(data)+segment-1)/segment))
		}
		if err = w.write(fileBlock, restoreBlock(data, offset, sum)); err != nil {
			return err
		}
		state, err = w.state()
		if err != nil {
			return err
		}
		end := min(offset+segment, len(data))
		if (end < len(data) && state != 2) || (end == len(data) && state != 3) {
			return fmt.Errorf("unexpected restore state %d after %d bytes", state, end)
		}
		w.progress(end, len(data))
	}
	return w.finish()
}
