//go:build android || mobiletest

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	appInfo  = "8B5ECF55-FC6B-40D0-B4C1-76F64E5453C7"
	identity = "F557D96B-8284-4667-8793-B971C1DECA2A"
	client   = "85B9163E-62D1-49FF-A6F5-054B4630D4A1"
	pass     = "E809256A-915C-4967-92E8-53B7D4CAD213"
	launch   = "600655E6-3637-42F1-8FB2-44EFC5C63B13"
)

type phoneLink struct {
	wake          wakeSession
	toolHandshake bool
	registration  context.Context // owned by the connection worker only
	id            int64
	ctx           context.Context
	cancel        context.CancelFunc
	job           *settingsJob
	controls      chan string
	apUpdates     chan []byte
	props         map[string]uint
	service       string
	trace         bluetoothSetup
	lost          sync.Once
	awaiting      atomic.Bool
}

var phoneBLE atomic.Pointer[phoneLink]
var phoneGuard sync.Mutex

func mobileNotice(r deviceReply) {
	if phoneObservation(r) {
		return
	}
	if r.Key == "networkLost" {
		mobileNetwork.CompareAndSwap(r.Network, 0)
		return
	}
	l := phoneBLE.Load()
	if l == nil || l.id != r.Session {
		return
	}
	if r.Key == "handoff" && l.job == nil {
		wakeNote("Startup link · %s · searching for the same camera", r.Text)
		l.show(radio{Message: "Waiting for your X-E5 to reconnect…"})
		return
	}
	if r.Key == "signal" {
		if l.job == nil {
			setBLESignal(r.DBM)
		}
		return
	}
	if r.Key == "lost" {
		setBLESignal(0)
		l.lost.Do(func() {
			if l.job != nil {
				close(l.job.wire.lost)
			} else {
				radioLock.Lock()
				if phoneBLE.Load() == l {
					status.Link = "Bluetooth disconnected"
					if status.Network == "" {
						status.SetupFailed = true
						status.Message = "Bluetooth disconnected. Tap Stop and connect again."
						status.CanStart = false
						status.CanPair = false
					}
				}
				radioLock.Unlock()
			}
			l.cancel()
		})
		return
	}
	if l.job != nil {
		switch r.Key {
		case backupState:
			if !l.awaiting.Swap(false) {
				return
			}
		case fileState, restoreState, vitalState:
		default:
			return
		}
		select {
		case l.job.wire.events <- fileEvent{kind: "state", key: r.Key, data: r.Data}:
		default:
			l.job.fail(errors.New("too many Bluetooth updates"))
		}
	} else if r.Key == ap {
		select {
		case l.apUpdates <- r.Data:
		default:
		}
	}
}
func mobileBluetooth(cmd string) {
	if cmd == "settingsIO" || cmd == "appearance" {
		return
	}
	phoneGuard.Lock()
	defer phoneGuard.Unlock()
	switch cmd {
	case "disableDiagnostics":
		outbox <- deviceCall{Op: cmd}
		return
	case "pair", "startwifi", "autowifi", "alternate":
		if l := phoneBLE.Load(); l != nil && l.job == nil {
			select {
			case l.controls <- cmd:
			default:
			}
		}
		return
	}
	if l := phoneBLE.Swap(nil); l != nil {
		l.cancel()
		key := ""
		if cmd == "stop" && l.job == nil && !diagnosticsOff.Load() {
			key = "watch"
			wakeNote("Releasing Bluetooth without a power command")
		}
		outbox <- deviceCall{Session: l.id, Op: "close", Key: key}
	}
	setBLESignal(0)
	showOrigin("")
	if cmd == "settingsEnd" {
		return
	}
	update(radio{})
	launchMode.Store(0)
	if cmd == "stop" {
		mobileNetwork.Store(0)
		if preferences().Restore {
			outbox <- deviceCall{Op: "release"}
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	l := &phoneLink{id: sequence.Add(1), ctx: ctx, cancel: cancel, controls: make(chan string, 1), apUpdates: make(chan []byte, 12)}
	l.trace.started = time.Now()
	if cmd == "settingsConnect" {
		config.Lock()
		l.job = config.job
		config.Unlock()
		if l.job == nil {
			cancel()
			return
		}
	} else {
		outbox <- deviceCall{Op: "release"}
		mobileNetwork.Store(0)
	}
	if l.job == nil {
		beginWakeLog()
		wakeNote("Connect · %s", cmd)
	}
	phoneBLE.Store(l)
	go func() {
		if err := l.run(cmd); err != nil && l.ctx.Err() == nil {
			if l.job != nil {
				l.job.fail(err)
			} else {
				l.show(radio{SetupFailed: true, Message: err.Error() + " Tap Stop to retry."})
			}
		}
	}()
}
func (l *phoneLink) show(r radio) {
	phoneGuard.Lock()
	defer phoneGuard.Unlock()
	if phoneBLE.Load() == l && l.ctx.Err() == nil {
		update(r)
	}
}
func (l *phoneLink) note(s string) {
	if l.job != nil {
		l.job.log(s)
	} else {
		wakeNote("%s", s)
		l.trace.note(s)
		l.show(radio{Message: s})
	}
}
func (l *phoneLink) call(op, k string, data []byte, timeout time.Duration) (deviceReply, error) {
	ctx := l.ctx
	if l.registration != nil {
		ctx = l.registration
	}
	if err := ctx.Err(); err != nil {
		return deviceReply{}, err
	}
	call := deviceCall{Op: op, Session: l.id, Key: k, Data: data}
	if l.toolHandshake {
		call.Text = "toolRegistration"
	}
	return dispatch(ctx, timeout, call)
}
func (l *phoneLink) io(op, k string, data []byte) ([]byte, error) {
	if l.props[k] == 0 {
		return nil, fmt.Errorf("missing X-E5 service %.4s", k)
	}
	t := 20 * time.Second
	if k == client || k == identity {
		t = 60 * time.Second
	}
	log := l.job == nil && !diagnosticsOff.Load() && (k == client || k == identity || k == appInfo || k == "2A25")
	start := time.Now()
	if log {
		wakeNote("Registration · %s %.4s · begin", op, k)
	}
	r, e := l.call(op, k, data, t)
	if log {
		result := "ok"
		if e != nil {
			result = e.Error()
		}
		wakeNote("Registration · %s %.4s · %s · %d B · %d ms", op, k, result, len(data)+len(r.Data), time.Since(start).Milliseconds())
	}
	return r.Data, e
}
func (l *phoneLink) read(k string) ([]byte, error)  { return l.io("read", k, nil) }
func (l *phoneLink) write(k string, b []byte) error { _, e := l.io("write", k, b); return e }
func (l *phoneLink) run(mode string) error {
	j := l.job
	manual := mode == "scan"
	target := ""
	if j != nil {
		j.log("Frameport " + appVersion + " · Android")
		target = j.cameraID
	}
	l.note("Looking for X-E5 over Bluetooth…")
	method := "find"
	if !manual {
		method = "findQuick"
	}
	purpose := ""
	if j != nil {
		purpose = "tools"
	}
	if j == nil && !manual {
		purpose = "gallery"
	}
	r, err := dispatch(l.ctx, 90*time.Second, deviceCall{Session: l.id, Op: method, Key: target, Text: purpose, Diagnostics: j == nil && !diagnosticsOff.Load()})
	if err != nil {
		return err
	}
	if manual {
		l.show(radio{Message: "Found X-E5. Confirm only matching pairing codes.", CanPair: true})
		select {
		case <-l.ctx.Done():
			return l.ctx.Err()
		case <-l.controls:
		}
	}
	if r.Text == "normal" {
		r.Text = "no confirmed startup service"
	}
	if j == nil && r.Text != "" {
		setBLESignal(r.DBM)
		wakeNote("Discovery · %s · %s", r.Text, rssiText(r.DBM))
	}
	wakeCamera := !manual && (r.Text == "startup" || r.Text == "sleep")
	if wakeCamera {
		l.wake.sleeping = r.Text == "sleep"
		l.note(l.wake.wakingMessage())
		if j != nil {
			j.stage("Connecting", l.wake.wakingMessage())
		}
	} else {
		l.note("Connecting to X-E5…")
	}
	fast := mode == "fastscan" && j == nil
	key := ""
	if fast {
		key = "fast"
	}
	if err = l.registerCamera(key, wakeCamera, defaultWakePolicy); err != nil {
		return err
	}
	if j != nil {
		return l.settings()
	}
	if !manual {
		l.samplePower("wakeInitial")
	}
	if fast {
		// New pairings keep the code prompt in front until acknowledged.
		// Already bonded links can open Settings earlier, during GATT setup.
		if _, e := l.call("prepareWifi", "", nil, 5*time.Second); e != nil {
			return e
		}
		l.trace.note("Fast connect · Bluetooth active")
	}
	return l.gallery(manual, fast)
}

// Only a verified startup advertisement from the bonded target
// can enter this path. Stop cancels both the delay and any pending RPC.
type wakePolicy struct {
	fastSettle, settle, slowSettle, registration, backoff time.Duration
}

var defaultWakePolicy = wakePolicy{
	fastSettle: 300 * time.Millisecond, settle: 800 * time.Millisecond, slowSettle: 2 * time.Second,
	registration: 8 * time.Second, backoff: 1500 * time.Millisecond,
}

// The handoff advertisement is fresh only for the first registration link.
// Ble resets MTU to 23 on each link and updates it on successful negotiation.
func (p wakePolicy) registrationDelay(fresh bool, mtu int) time.Duration {
	if mtu <= 23 {
		return p.slowSettle
	}
	if fresh {
		return p.fastSettle
	}
	return p.settle
}

var errWakeIdentity = errors.New("wake connection changed camera")

func (l *phoneLink) registrationNote(format string, args ...any) {
	if l.job != nil {
		l.job.log(fmt.Sprintf(format, args...))
		return
	}
	wakeNote(format, args...)
}

func (l *phoneLink) registerCamera(key string, wake bool, p wakePolicy) error {
	if !wake {
		return l.registerOnce(key, false, false, p)
	}
	// Only a confirmed standby advertisement from the bonded gallery
	// camera reaches this path. Run the wake phase once per user action.
	// Allow the entire 6.5 s link and 8 s scan plus Android callback latency.
	boot, err := l.call("wakeBoot", "", nil, 18*time.Second)
	if err != nil {
		if l.ctx.Err() != nil {
			return l.ctx.Err()
		}
		if _, resetErr := l.call("wakeReset", "", nil, 3*time.Second); resetErr != nil {
			return resetErr
		}
		l.registrationNote("Wake handoff unavailable · %v · direct fallback", err)
	} else if boot.Text == "normal advertisement" {
		l.registrationNote("Wake handoff · fresh normal advertisement from paired X-E5")
	} else {
		l.registrationNote("Wake handoff · %s · direct fallback", boot.Text)
	}
	fresh := err == nil && boot.Text == "normal advertisement"
	l.note("Reconnecting to your X-E5 after wake…")
	// Camera tools share one reconnect budget with stats readiness. settingsEnd
	// retires the link before the settings job starts a new session.
	if l.job != nil {
		l.job.stage("Connecting", "Reconnecting to your X-E5 after wake…")
		return l.registerOnce(key, true, fresh, p)
	}
	const tries = 3
	for n := 1; n <= tries; n++ {
		if err := l.ctx.Err(); err != nil {
			return err
		}
		l.registrationNote("Wake attempt %d of %d · same paired X-E5", n, tries)
		err := l.registerOnce(key, true, fresh && n == 1, p)
		if err == nil {
			return nil
		}
		if l.ctx.Err() != nil {
			return l.ctx.Err()
		}
		l.registrationNote("Wake attempt %d ended · %v", n, err)
		if errors.Is(err, errWakeIdentity) || strings.Contains(err.Error(), "no longer paired") {
			return err
		}
		// A timed-out GATT operation cannot be safely reused. Close that link
		// before retrying, including when the last attempt has failed.
		if _, resetErr := l.call("wakeReset", "", nil, 3*time.Second); resetErr != nil {
			return resetErr
		}
		if n == tries {
			return fmt.Errorf("X-E5 wake failed after %d attempts · %w", tries, err)
		}
		l.note(fmt.Sprintf("Reconnecting to your X-E5… Attempt %d of %d", n+1, tries))
		if !pauseJoin(l.ctx, time.Duration(n)*p.backoff) {
			return l.ctx.Err()
		}
	}
	return nil
}
func (l *phoneLink) registerOnce(key string, wake, fresh bool, p wakePolicy) error {
	j := l.job
	timeout := 85 * time.Second
	if wake {
		timeout = 16 * time.Second
	}
	r, err := l.call("connect", key, nil, timeout)
	if err != nil {
		return err
	}
	if j == nil {
		if wake && (r.Path != "startup" || r.Text == "" || (l.wake.target != "" && l.wake.target != r.Text)) {
			return errWakeIdentity
		}
		l.wake.requested = r.Path == "startup"
		l.wake.direct = r.Path == "direct" || r.Path == "recovered"
		l.wake.recovered = r.Path == "recovered"
		if l.wake.direct || l.wake.requested {
			l.wake.target = r.Text
		}
		l.wake.galleryConnected(r.Text)
		if !wake {
			l.wake.classify("connected", 0)
		}
		l.registrationNote("Gallery connected · path %s · startup handoff %t", r.Path, l.wake.resumed)
	}
	l.props = r.Props
	l.service = r.Key
	if r.MTU > 0 {
		if !diagnosticsOff.Load() {
			l.note(fmt.Sprintf("Bluetooth MTU %d · %d characteristics", r.MTU, len(r.Props)))
		}
		if j != nil && !j.stats && r.MTU < 133 && configStatus().Name != "" {
			j.log("Small Bluetooth packet size · restore writes are limited by this link")
		}
	}
	if j != nil && !j.matchCamera(r.Text) {
		return errors.New("different X-E5 on reconnect")
	}
	if wake {
		settle := p.registrationDelay(fresh, r.MTU)
		l.registrationNote("Registration delay · %d ms · fresh broadcast %t · MTU %d", settle.Milliseconds(), fresh, r.MTU)
		if r.MTU <= 23 {
			l.registrationNote("Default MTU · allowing extra startup time")
		}
		l.note("Waiting for your X-E5 to finish waking…")
		if !pauseJoin(l.ctx, settle) {
			return l.ctx.Err()
		}
		ctx, cancel := context.WithTimeout(l.ctx, p.registration)
		l.registration = ctx
		defer func() { cancel(); l.registration = nil }()
	} else {
		l.note("Bluetooth connected · confirm only matching codes")
	}
	l.toolHandshake = j != nil
	e := l.handshake()
	l.toolHandshake = false
	if e != nil {
		if j != nil && r.Text != "" && (r.Path == "direct" || r.Path == "startup" || r.Path == "recovered") && strings.HasPrefix(e.Error(), "GATT 133 on ") {
			j.log("Registration · " + e.Error())
			return errToolRegistration
		}
		return e
	}

	if wake {
		if _, err := l.call("wakeRegistered", "", nil, 2*time.Second); err != nil {
			return err
		}
		l.wake.classify("connected", 0)
		l.registrationNote("Wake registration complete · same camera confirmed")
	}
	return nil
}
func (l *phoneLink) handshake() error {
	if e := l.write(client, deviceName()); e != nil && !strings.Contains(e.Error(), "GATT 3 ") {
		return e
	}
	for i := 0; i < maxReads; i++ {
		b, e := l.read(identity)
		if e != nil && !strings.Contains(e.Error(), "GATT 14 ") {
			return e
		}
		reply := pairingReply(b)
		if reply == nil {
			ctx := l.ctx
			if l.registration != nil {
				ctx = l.registration
			}
			if !pauseJoin(ctx, time.Second) {
				return ctx.Err()
			}
			continue
		}
		if e = l.write(identity, reply); e != nil {
			return e
		}
		if l.props["2A25"]&2 != 0 {
			if _, e := l.read("2A25"); (l.registration != nil && errors.Is(e, context.DeadlineExceeded)) || (l.toolHandshake && e != nil && strings.HasPrefix(e.Error(), "GATT 133 on ")) {
				return e
			}
		}
		if e = l.write(client, deviceName()); e != nil {
			return e
		}
		if l.props[appInfo]&8 != 0 {
			if e = l.write(appInfo, []byte{0x80, 1, 1}); e != nil && (l.job != nil || (l.registration != nil && errors.Is(e, context.DeadlineExceeded))) {
				return e
			}
		}
		l.note("Camera identifier acknowledged")
		return nil
	}
	return errors.New("X-E5 pairing timed out")
}
func (l *phoneLink) settings() error {
	j := l.job
	w := &j.wire
	b, err := l.read("2A26")
	if err != nil {
		return err
	}
	fw := cleanLens(b)
	if len(fw) < 1 || len(fw) > 32 || strings.Trim(fw, "0123456789.") != "" {
		return errors.New("unreadable firmware version")
	}
	props := func(k string) uint { return l.props[k] }
	j.log("X-E5 firmware " + fw)
	if j.stats {
		j.canReadLens = props(lensProduct)&2 != 0
		j.extraReads = readableStats(props, true)
		w.setupValues = map[string][]byte{}
	}
	if j.stats && !w.reconnected {
		w.setup, w.deferredSubscriptions = statsSetup(props)
	} else {
		w.setup = settingsSetup(props)
	}
	w.probeAfter = 10 * time.Second
	j.ready <- fw
	for {
		select {
		case <-l.ctx.Done():
			return l.ctx.Err()
		case op := <-j.ops:
			if op.kind == "probe" {
				if !l.awaiting.Load() || props(backupState)&2 == 0 {
					continue
				}
				b, e := l.read(backupState)
				if e == nil {
					mobileNotice(deviceReply{Session: l.id, Key: backupState, Data: b})
				}
				continue
			}
			if op.key == backupRequest {
				l.awaiting.Store(true)
			}
			op.data, op.err = l.io(op.kind, op.key, op.data)
			if op.err != nil && j.stats && op.kind == "read" && strings.Contains(op.err.Error(), "GATT ") {
				op.err = fmt.Errorf("%w · %v", errOptionalRead, op.err)
			}
			select {
			case w.events <- op:
			case <-l.ctx.Done():
				return l.ctx.Err()
			}
		}
	}
}
func (l *phoneLink) subscribe(keys []string) error {
	for _, k := range keys {
		if l.props[k]&0x30 == 0 {
			continue
		}
		if _, e := l.io("subscribe", k, nil); e != nil && k == ap && l.props[k]&2 == 0 {
			return e
		}
	}
	return nil
}
func (l *phoneLink) gallery(manual, fast bool) error {
	b, e := l.read(ssid)
	if e != nil {
		return e
	}
	name := strings.TrimRight(string(b), "\x00")
	if name == "" {
		return errors.New("no camera network name")
	}
	var password string
	if l.props[pass] != 0 {
		b, e = l.read(pass)
		if e != nil {
			return e
		}
		password = strings.TrimRight(string(b), "\x00")
	}
	keys := subscriptions()
	if !manual {
		keys = keys[:2]
	}
	if e = l.subscribe(keys); e != nil {
		return e
	}
	if l.props[transfer]&2 != 0 {
		_, _ = l.read(transfer)
	}
	var wifi wifiState
	readAP := func() {
		if l.props[ap]&2 != 0 {
			if b, e := l.read(ap); e == nil {
				wifi.parse(b)
			}
		}
		for {
			select {
			case d := <-l.apUpdates:
				wifi.parse(d)
			default:
				return
			}
		}
	}
	readAP()
	var raw rawTransfer
	if payload := raw.begin(l.service, uint64(l.props[rafSetting]), wifi.ready()); payload != nil {
		if e = l.write(rafSetting, payload); e != nil {
			raw.finish(false, e.Error())
		} else {
			raw.finish(l.props[rafSetting]&8 != 0, "")
		}
	}
	l.trace.note("Bluetooth setup complete")
	var startup wifiStartup
	r := radio{Link: "Bluetooth connected", RAW: raw}
	ready := func() error {
		l.trace.note("Camera reports Wi-Fi ready")
		if fast {
			r.CanStart = false
			r.Message = "Camera ready. Return to Frameport to join camera Wi-Fi."
			l.show(r)
			result, err := l.call("wifiReturn", "", nil, 2*time.Minute)
			if err != nil {
				return err
			}
			l.trace.note("Fast connect · " + result.Text)
		}
		startup.record(wifi)
		l.trace.note("Ready to join camera Wi-Fi")
		r.CanStart = false
		r.Message = "Camera Wi-Fi is ready."
		r.Network = name
		r.Key = password
		r.StartHistory = startup.history
		r.BluetoothHistory = l.trace.history
		l.show(r)
		if !manual && (l.wake.initialZero || !diagnosticsOff.Load() || l.wake.origin == "") {
			l.samplePower("ready")
		}
		if l.ctx.Err() == nil {
			outbox <- deviceCall{Op: "galleryReady", Session: l.id}
		}
		return nil
	}
	if wifi.ready() {
		return ready()
	}
	r.CanStart = !fast
	r.Message = "Ready to start camera Wi-Fi."
	if fast {
		r.Message = "Starting camera Wi-Fi over Bluetooth…"
	}
	l.show(r)
	extended := manual
	autoPending := fast
	for {
		var cmd string
		// The activity may be paused in Android Settings. Drive the
		// initial Wi-Fi launch here, with the normal retry and RAW checks.
		if autoPending {
			cmd = "autowifi"
			autoPending = false
		} else {
			select {
			case <-l.ctx.Done():
				return l.ctx.Err()
			case d := <-l.apUpdates:
				wifi.parse(d)
				if wifi.ready() {
					return ready()
				}
				continue
			case cmd = <-l.controls:
			}
		}
		startup = wifiStartup{automatic: cmd == "autowifi"}
		code := byte(3)
		if cmd == "alternate" {
			code = 4
		}
		r.CanStart = false
		r.SetupFailed = false
		for {
			startup.sent()
			l.trace.note(fmt.Sprintf("Wi-Fi request #%d sent", startup.attempt))
			r.Message = startup.label()
			l.show(r)
			if e = l.write(launch, []byte{code, 0}); e != nil {
				return e
			}
			l.trace.note(fmt.Sprintf("Wi-Fi request #%d acknowledged", startup.attempt))
			launchMode.Store(uint32(code))
			tick := time.NewTicker(time.Second)
			for startup.ticks < wifiStatusLimit && !wifi.ready() {
				select {
				case <-l.ctx.Done():
					tick.Stop()
					return l.ctx.Err()
				case d := <-l.apUpdates:
					wifi.parse(d)
				case <-tick.C:
					startup.ticks++
					readAP()
				}
				if startup.retryDue(wifi) {
					break
				}
			}
			tick.Stop()
			if wifi.ready() {
				return ready()
			}
			startup.record(wifi)
			if !startup.retryDue(wifi) {
				break
			}
			if !extended {
				_ = l.subscribe(subscriptions()[2:])
				extended = true
				readAP()
				if wifi.ready() {
					return ready()
				}
				if !wifi.valid || wifi.state != 0x8000 {
					break
				}
			}
		}
		r.CanStart = true
		r.SetupFailed = true
		r.Message = wifi.label() + ". Try starting Wi-Fi again."
		l.show(r)
	}
}
