package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
)

var le = binary.LittleEndian
var u32 = le.Uint32
var u16 = le.Uint16

const photoIdleTimeout = 30 * time.Second

// Each read, including a fragmented header or the final PTP reply, gets
// its own idle window. A large object may take much longer in total.
type idleReader struct {
	probe *pauseProbe
	net.Conn
	timeout time.Duration
}

func (r idleReader) Read(p []byte) (int, error) {
	if err := r.SetReadDeadline(time.Now().Add(r.timeout)); err != nil {
		return 0, err
	}
	if r.probe == nil {
		return r.Conn.Read(p)
	}
	start := time.Now()
	n, err := r.Conn.Read(p)
	r.probe.read = time.Since(start)
	return n, err
}

// Installed only on macOS. The monitor belongs to a single Wi-Fi session
// and observes status packets under the same lock as gallery requests.
type batteryMonitor interface {
	events([]byte)
	beforeViewer(*camera) error
	phase(string)
	reading() *batteryReading
	report() string
}

type batteryReading struct {
	Bars         int
	Time, Source string
	Sequence     int
}

var newMonitor func(bool) batteryMonitor

type camera struct {
	net.Conn
	scanState
	launch          uint32
	raw             rawTransfer
	tx              uint32
	name            string
	ids             []uint32
	meter           *importMeter
	job             *photoJob
	lastTransfer    string
	battery         batteryMonitor
	timing          *galleryTiming
	batteryDeadline time.Time
}

func words(xs ...uint32) (b []byte) {
	for _, x := range xs {
		b = le.AppendUint32(b, x)
	}
	return
}
func wide(b []byte) string {
	var s []uint16
	for len(b) >= 2 && u16(b) != 0 {
		s = append(s, u16(b))
		b = b[2:]
	}
	return string(utf16.Decode(s))
}

var errFrameLength = errors.New("invalid frame length")

func frame(r io.Reader) ([]byte, error) { return readPacket(r, nil, 0, 0, 0) }
func packet(kind, code uint16, tx uint32, b []byte) []byte {
	return append(words(uint32(len(b)+12), uint32(code)<<16|uint32(kind), tx), b...)
}

var errSessionLost = errors.New("connection lost")

type rejected uint16

func (e rejected) Error() string { return fmt.Sprintf("camera response %04X", uint16(e)) }
func (c *camera) call(code uint16, data []byte, args ...uint32) (out []byte, err error) {
	if c.job != nil && c.job.stopped.Load() {
		// Allow only the two transfer-mode resets on an aligned session.
		reset := code == 0x1016 && len(args) == 1 && (args[0] == 0xd226 || args[0] == 0xd227) && len(data) == 2 && u16(data) == 0
		if !reset {
			return nil, errStopped
		}
	}
	if c.start.IsZero() {
		c.start = time.Now()
	}
	if c.lost {
		return nil, fmt.Errorf("%w · disconnect and reopen the gallery", errSessionLost)
	}
	t := time.Now()
	if code == 0x101b && len(args) == 3 && c.meter != nil && c.meter.trace != nil {
		d := c.meter.trace
		d.current = chunkTrace{start: t, offset: args[1]}
		defer func() { d.endChunk(args[1], args[2], err, time.Now()) }()
	}
	defer func() {
		c.record(t, code, args, data, out, err)
		var codeErr rejected
		if err != nil && !errors.As(err, &codeErr) {
			c.lost = true
			c.Close()
			err = fmt.Errorf("%w · %w", errSessionLost, err)
		}
		key := uint32(code)
		if code == 0x1015 && len(args) > 0 {
			key = args[0]
		}
		switch key {
		case 0xdf28, 0xd244, 0xd235, 0x9051, 0xd212, 0xd620, 0xd621, 0x9054, 0x9055, 0x9053, 0x9050, 0x9052, 0x1007, 0xd22b:
			c.observe(key, out, err)
		}
		if err != nil {
			err = fmt.Errorf("operation %04X %X: %w", code, args, err)
		}
	}()
	limit := 25 * time.Second
	if !c.batteryDeadline.IsZero() {
		limit = time.Until(c.batteryDeadline)
	}
	if code == 0x1003 {
		limit = 2 * time.Second
	}
	var reader io.Reader = c
	if code == 0x101b {
		limit = photoIdleTimeout
		var probe *pauseProbe
		if c.meter != nil && c.meter.trace != nil {
			probe = c.meter.trace.probe
		}
		reader = idleReader{probe, c.Conn, limit}
	}
	c.SetDeadline(time.Now().Add(limit))
	c.tx++
	if _, err = c.Write(packet(1, code, c.tx, words(args...))); err != nil {
		return
	}
	if data != nil {
		if _, err = c.Write(packet(2, code, c.tx, data)); err != nil {
			return
		}
	}
	for {
		var b []byte
		var e error
		if c.meter != nil && code == 0x101b && len(args) == 3 {
			b, e = readPacket(reader, c.meter, c.tx, args[1], args[2])
		} else {
			b, e = frame(reader)
		}
		if e != nil {
			return nil, e
		}
		if u32(b[8:]) != c.tx {
			return nil, errors.New("transaction out of sequence")
		}
		k, v := u16(b[4:]), u16(b[6:])
		if k == 2 && v == code && out == nil {
			out = b[12:]
			continue
		}
		if k != 3 {
			return nil, errors.New("invalid PTP response")
		}
		if v != 0x2001 {
			return nil, rejected(v)
		}
		return out, nil
	}
}
func (c *camera) get(p uint32) ([]byte, error) { return c.call(0x1015, nil, p) }
func (c *camera) set(p uint32, val uint16) error {
	_, e := c.retry(0x1016, le.AppendUint16(nil, val), p)
	return e
}
func (c *camera) openSession() error {
	c.SetDeadline(time.Now().Add(15 * time.Second))
	hello := make([]byte, 82)
	copy(hello, words(82, 1, 0x8f53e4f2, 0x5d48a5ad, 0xb7fb287, 0xd0ded5d3, 0))
	// MngPTP::Open serializes the host-order IPv4 number little endian.
	if a, ok := c.LocalAddr().(*net.TCPAddr); ok {
		if ip := a.IP.To4(); ip != nil {
			le.PutUint32(hello[24:], binary.BigEndian.Uint32(ip))
		}
	}
	for i, v := range "Frameport" {
		hello[28+i*2] = byte(v)
	}
	if _, e := c.Write(hello); e != nil {
		return e
	}
	b, e := frame(c)
	if e != nil {
		return e
	}
	if len(b) < 30 || u32(b[4:]) != 2 {
		return errors.New("connection declined. Start pairing again on the camera")
	}
	c.name = wide(b[28:])
	c.traceLine(fmt.Sprintf("Wi-Fi session accepted · Bluetooth launch %d", c.launch))
	if c.xe5() {
		c.traceLine(c.raw.summary())
	}
	time.Sleep(100 * time.Millisecond)
	if _, e = c.call(0x1002, nil, 1); e != nil {
		return e
	}
	for i := 0; ; i++ {
		b, e = c.get(0xd212)
		if e != nil {
			return e
		}
		if len(b) < 2 || int(u16(b))*6+2 > len(b) {
			return errors.New("invalid event list")
		}
		ready := false
		for j := 0; j < int(u16(b)); j++ {
			p := b[2+j*6:]
			if u16(p) == 0xdf00 && u32(p[2:]) > 0 {
				ready = true
			}
		}
		if ready {
			break
		}
		if i >= 200 {
			return errors.New("camera approval timed out")
		}
		time.Sleep(200 * time.Millisecond)
	}
	return nil
}

func (c *camera) setup() error {
	if err := c.openSession(); err != nil {
		return err
	}
	if c.xe5() && c.launch == 4 {
		for _, p := range []uint32{0xdf22, 0xdf25, 0xdf21, 0xdf24} {
			b, err := c.query(0x1015, p)
			if err != nil && !unavailable(err) {
				return err
			}
			if len(b) == 4 {
				c.traceLine(fmt.Sprintf("Viewer capability %04X · %08X", p, u32(b)))
			}
		}
	}
	if c.battery != nil {
		if err := c.battery.beforeViewer(c); err != nil {
			return fmt.Errorf("battery check interrupted · %w", err)
		}
		c.battery.phase("Opening gallery")
	}
	start := time.Now()
	err := c.viewer()
	if err == nil {
		if c.battery != nil {
			c.battery.phase("Browsing")
		}
		if c.timing != nil {
			c.timing.viewer = time.Since(start)
			c.timing.ready = time.Now()
		}
	}
	return err
}
func (c *camera) viewer() error {
	var e error
	var b []byte
	var reject rejected
	if e = c.set(0xdf01, 20); e != nil {
		return e
	}
	if !c.xe5() || c.launch == 4 {
		if _, e = c.get(0xd212); e != nil {
			return e
		}
	}
	b, e = c.query(0x1015, 0xdf28)
	if e != nil {
		return e
	}
	if len(b) != 4 {
		return errors.New("unknown gallery version")
	}
	if u32(b) > 3 && c.xe5() {
		return fmt.Errorf("camera requires gallery version %d. XApp 2.7.6 supports up to 3", u32(b))
	}
	if _, e = c.retry(0x1016, b, 0xdf28); e != nil {
		return e
	}
	for _, p := range []uint32{0xd226, 0xd227} {
		if e = c.set(p, 0); e != nil {
			return e
		}
	}
	if _, e = c.query(0x1015, 0xd244); e != nil && !errors.As(e, &reject) {
		return e
	}
	if c.xe5() {
		// DF00 can still be 6 at session open. Allow the asynchronous
		// viewer transition to complete before touching the gallery.
		for i := 0; i < 12 && c.details[0xdf00] != "20"; i++ {
			time.Sleep(200 * time.Millisecond)
			if _, e = c.query(0x1015, 0xd212); e != nil && !unavailable(e) {
				return e
			}
		}
		c.opening = 1
		c.stage = "Requesting the playback image"
		c.traceLine("Playback · requesting current image before listing photos")
		return nil
	}
	return c.gallery()
}

func (c *camera) info(id uint32) (string, uint32, error) {
	b, e := c.query(0x1008, id)
	return metadata(b, e)
}
func metadata(b []byte, e error) (string, uint32, error) {
	if e != nil {
		return "", 0, e
	}
	if len(b) < 53 || 53+2*int(b[52]) > len(b) {
		return "", 0, errors.New("invalid image metadata")
	}
	name := wide(b[53 : 53+2*int(b[52])])
	if strings.ContainsAny(name, "/\\:") || strings.HasPrefix(name, ".") || len(name) > 200 {
		return "", 0, errors.New("invalid filename")
	}
	return name, u32(b[8:]), nil
}

// Read the setting once per original. Previews and Android retain their
// existing limits. Never exceed the maximum returned by the camera.
func photoLimit(advertised uint32, small bool) uint32 {
	if advertised == 0 {
		return 1 << 20
	}
	if small {
		return min(advertised, 4_000_000)
	}
	return min(advertised, 0xbfffe0)
}

func (c *camera) download(w io.Writer, id, size uint32) error {
	return c.downloadOriginal(w, id, size, runtime.GOOS == "darwin" && preferences().SmallRequests)
}

func (c *camera) downloadOriginal(w io.Writer, id, size uint32, small bool) error {
	var d *transferTrace
	if c.meter != nil {
		d = c.meter.trace
	}
	chunk := uint32(1 << 20)
	if c.xe5() {
		b, e := c.query(0x1015, 0xd235)
		if e != nil && !unavailable(e) {
			return e
		}
		var advertised uint32
		if len(b) == 4 {
			advertised = u32(b)
		}
		chunk = photoLimit(advertised, small)
		if d != nil {
			d.advertised = advertised
			if runtime.GOOS == "darwin" {
				d.mode = "Camera limit (0.36)"
				if small {
					d.mode = "4 MB cap"
				}
			}
		}
	}
	if d != nil {
		d.window = chunk
		finish := d.monitor(c.Conn, c.meter)
		c.meter.loopStart.Store(&d.dataStart)
		defer finish()
	}
	for pos := uint32(0); pos < size; {
		n := min(size-pos, chunk)
		b, e := c.query(0x101b, id, pos, n)
		if e != nil {
			return e
		}
		if c.job != nil && c.job.stopped.Load() {
			return errStopped
		}
		if len(b) == 0 || len(b) > int(n) {
			return errors.New("unexpected image length")
		}
		start := time.Now()
		_, e = w.Write(b)
		if d != nil {
			d.writes += time.Since(start)
		}
		if e != nil {
			return e
		}
		pos += uint32(len(b))
	}
	return nil
}
