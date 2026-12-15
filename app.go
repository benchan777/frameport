package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var appVersion = "0.44.0"
var bleAction func(string) (any, error)
var galleryWakeLog, intervalLog func() string
var stopGalleryRadio func()

// Shared monotonic baseline for all attempts in a connection session.
var galleryScan atomic.Pointer[time.Time]

//go:embed index.html
var page string
var folder string
var cam *camera
var launchMode atomic.Uint32
var lock sync.Mutex
var version int

type scanningConn struct {
	link       net.Conn
	generation int
}

var activeScan atomic.Pointer[scanningConn]

type radio struct {
	Epoch                          int
	Join                           joinState
	RAW                            rawTransfer
	Message, Network, Key, Link    string
	CanStart, CanPair              bool
	SetupFailed                    bool `json:",omitempty"`
	StartHistory, BluetoothHistory string
	Launch                         uint32
}

var status radio
var radioLock sync.Mutex
var bluetooth = func(string) {}

// Android binds the camera socket to a local-only Wi-Fi network and
// publishes verified files through the system document provider.
var dialCamera = net.DialTimeout
var publishPhoto func(string, string) (string, error)

func photo(n string) bool {
	switch strings.ToLower(filepath.Ext(n)) {
	case ".jpg", ".jpeg", ".heif", ".hif", ".heic", ".raf", ".dng", ".tif", ".tiff", ".png":
		return true
	}
	return false
}
func save(dir, name string, size uint32, write func(io.Writer) error) (string, error) {
	return saveTracked(dir, name, size, write, nil)
}
func saveTracked(dir, name string, size uint32, write func(io.Writer) error, d *transferTrace) (string, error) {
	if !photo(name) || filepath.Base(name) != name || strings.HasPrefix(name, ".") || size == 0 || size > 1<<30 {
		return "", errors.New("unsupported photo or size")
	}
	if e := requireDir(dir); e != nil {
		return "", e
	}
	f, e := os.CreateTemp(dir, ".frameport-")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = write(f); e != nil {
		return "", e
	}
	verify := time.Now()
	defer func() {
		if d != nil && !verify.IsZero() {
			d.verify = time.Since(verify)
		}
	}()
	info, e := f.Stat()
	if e != nil {
		return "", e
	}
	if info.Size() != int64(size) {
		return "", errors.New("incomplete photo")
	}
	if strings.EqualFold(filepath.Ext(name), ".raf") {
		if e = checkRAF(f, size); e != nil {
			return "", e
		}
	}
	if e = f.Sync(); e != nil {
		return "", e
	}
	if e = f.Close(); e != nil {
		return "", e
	}
	if d != nil {
		d.verify = time.Since(verify)
		verify = time.Time{}
		if d.job != nil && !d.job.seal() {
			return "", errStopped
		}
		start := time.Now()
		defer func() { d.publish = time.Since(start) }()
	}
	if publishPhoto != nil {
		return publishPhoto(f.Name(), name)
	}
	ext := filepath.Ext(name)
	for i := 0; i < 10000; i++ {
		target := name
		if i > 0 {
			target = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext)
		}
		dst := filepath.Join(dir, target)
		e = os.Link(f.Name(), dst)
		if e != nil && !os.IsExist(e) {
			e = copyNew(f.Name(), dst)
		}
		if !os.IsExist(e) {
			return target, e
		}
	}
	return "", errors.New("too many copies")
}

type request struct {
	cameraRoute           int64 // Set by Android after it selects the camera network.
	ID, Name, Ticket      string
	Option                string
	Enabled               bool
	Action, IP, Theme     string
	Index, Version, Token int
	Count, Done           int
	Stopped               bool
}

var desktopAction func(request) (any, error)
var archiveDiagnostics func(*camera)

func disconnect() {
	activeSignal.Store(nil)
	if cam != nil {
		if archiveDiagnostics != nil && !diagnosticsOff.Load() {
			archiveDiagnostics(cam)
		}
		cam.call(0x1003, nil)
		cam.Close()
		cam = nil
	}
}

func action(q request) (any, error) {
	if desktopAction != nil && strings.HasPrefix(q.Action, "mac") {
		return desktopAction(q)
	}
	if diagnosticsOff.Load() {
		switch q.Action {
		case "wakeReport", "copyWake", "transferLog", "copyTransfer", "copyDiagnostics", "diagnostics":
			return "", nil
		}
	}
	if bleAction != nil {
		switch q.Action {
		case "wakeSignal", "wakeMeasure", "wakeCancel", "intervalReport", "intervalStatus":
			return bleAction(q.Action)
		}
	}
	if (q.Action == "wakeReport" || q.Action == "copyWake" || q.Action == "copyInterval") && galleryWakeLog != nil {
		var s string
		if q.Action == "copyInterval" {
			s = intervalLog()
		} else {
			s = galleryWakeLog()
		}
		if q.Action == "wakeReport" {
			return s, nil
		}
		cmd := exec.Command("/usr/bin/pbcopy")
		cmd.Stdin = strings.NewReader(s)
		return true, cmd.Run()
	}
	if q.Action == "wifiSignal" && sampleSignal != nil {
		return currentSignal(q.Version), nil
	}
	if q.Action == "stopImport" {
		return stopPhoto(q), nil
	}
	if q.Action == "cameraReportDetails" {
		config.Lock()
		report := config.lastReport
		config.Unlock()
		if report == nil || q.ID != report.ReadAt.Format(time.RFC3339Nano) {
			return nil, errors.New("Refresh camera stats to see the current report.")
		}
		return report.private, nil
	}
	if q.Action == "cameraStats" || strings.HasPrefix(q.Action, "backup") {
		return settingsAction(q)
	}
	if configActive() {
		switch q.Action {
		case "scan", "stop", "pair", "connect", "startwifi", "alternate", "autowifi", "joinWiFi":
			return nil, errors.New("finish the Bluetooth transfer first")
		}
	}
	switch q.Action {
	case "option":
		err := setOption(q.Option, q.Enabled)
		if err == nil && q.Option == "diagnosticLogging" && !q.Enabled && bleAction != nil {
			bluetooth("disableDiagnostics")
		}
		return true, err
	case "manualReady":
		radioLock.Lock()
		snap := status
		radioLock.Unlock()
		if q.Token != snap.Epoch || snap.Join.Busy || snap.Network == "" || !preferences().Gallery {
			return false, nil
		}
		return manualReady(snap.Network, q.IP), nil
	case "manualWiFi":
		stopJoin()
		return true, nil
	case "joinWiFi":
		return startJoin(q)
	case "importProgress":
		return progressSnapshot(q), nil
	case "appearance":
		return true, changeAppearance(q.Theme)
	case "radio":
		radioLock.Lock()
		defer radioLock.Unlock()
		s := status
		s.Launch = launchMode.Load()
		return s, nil
	case "scan", "pair", "stop", "startwifi", "alternate", "autowifi":
		if q.Action == "stop" || q.Action == "scan" {
			stopJoin()
		}
		switch q.Action {
		case "scan":
			start := time.Now()
			galleryScan.Store(&start)
			if prepareWiFi != nil {
				prepareWiFi()
			}
		case "stop":
			galleryScan.Store(nil)
		}
		if q.Action == "stop" && stopGalleryRadio != nil {
			stopGalleryRadio()
		} else if q.Action == "scan" && q.Enabled && q.Option == "fast" {
			bluetooth("fastscan")
		} else if q.Action == "scan" && q.Enabled {
			bluetooth("quickscan")
		} else {
			bluetooth(q.Action)
		}
		if q.Action == "stop" {
			return finishWiFi(), nil
		}
		return true, nil
	}
	if q.Action == "disconnect" {
		if s := activeScan.Load(); s != nil && s.generation == q.Version {
			// Allow the active command a moment to finish cleanly.
			timer := time.AfterFunc(700*time.Millisecond, func() {
				if activeScan.Load() == s {
					s.link.Close()
				}
			})
			defer timer.Stop()
		}
	}
	lock.Lock()
	defer lock.Unlock()
	switch q.Action {
	case "thumbUsage":
		if thumbDir == "" {
			return nil, errors.New("Preview cache unavailable")
		}
		size, err := trimThumbs(thumbDir, -1)
		if err != nil {
			return nil, errors.New("Cannot measure preview cache")
		}
		diskBytes = size
		return size, nil
	case "clearThumbs":
		if thumbDir == "" {
			return nil, errors.New("Preview cache unavailable")
		}
		if _, err := trimThumbs(thumbDir, 0); err != nil {
			return nil, errors.New("Couldn’t clear all cached thumbnails.")
		}
		diskBytes = -1
		return true, nil
	case "destination":
		return folder, nil
	case "choose":
		bluetooth("choose")
		if e := remember(<-picked); e != nil {
			return nil, e
		}
		return folder, nil
	case "show":
		if e := requireDir(folder); e != nil {
			return nil, e
		}
		return true, exec.Command("/usr/bin/open", folder).Run()
	}
	switch q.Action {
	case "disconnect":
		if q.Version == version {
			disconnect()
		}
		return true, nil
	case "connect":
		radioLock.Lock()
		snap := status
		radioLock.Unlock()
		mode := launchMode.Load()
		if snap.Join.Busy {
			return nil, errors.New("waiting for the Wi-Fi connection")
		}
		if snap.RAW.Pending {
			return nil, errors.New("waiting for the camera to acknowledge RAW transfer")
		}
		ip := net.ParseIP(q.IP)
		if ip.To4() == nil || !ip.IsPrivate() {
			return nil, errors.New("enter the camera’s private IPv4 address")
		}
		disconnect()
		timing := &galleryTiming{start: time.Now()}
		if start := galleryScan.Load(); start != nil {
			timing.scan = *start
		}
		conn, e := dialCamera("tcp", ip.String()+":55740", 6*time.Second)
		if e != nil {
			return nil, errors.New("camera unavailable. Join the camera Wi-Fi, allow Local Network access and retry")
		}
		c := &camera{Conn: conn, launch: mode, raw: snap.RAW, timing: timing}
		if e = c.setup(); e != nil {
			conn.Close()
			return nil, e
		}
		if snap.BluetoothHistory != "" {
			c.traceLine("Bluetooth setup" + snap.BluetoothHistory)
		}
		if snap.StartHistory != "" {
			c.traceLine("Camera Wi-Fi starts" + snap.StartHistory)
		}
		if snap.Join.Log != "" {
			c.traceLine(snap.Join.Log)
		}
		cam = c
		version++
		if sampleSignal != nil && c.xe5() {
			if addr, ok := conn.LocalAddr().(*net.TCPAddr); ok && addr.IP.To4() != nil {
				activeSignal.Store(&signalTarget{version: version, local: addr.IP, ssid: snap.Network, route: q.cameraRoute})
			}
		}
		return c.summary(), nil
	case "batchEnd":
		if cam != nil && version == q.Version && q.Done >= 0 && q.Done <= q.Count {
			state := "complete"
			if q.Done < q.Count {
				if q.Stopped {
					state = "stopped by user"
				} else {
					state = "interrupted"
				}
			}
			cam.traceLine(fmt.Sprintf("Import batch · %s · %d of %d saved", state, q.Done, q.Count))
		}
		return true, nil
	case "keepAlive":
		if cam == nil || version != q.Version {
			return nil, errors.New("reconnect to the camera")
		}
		if !cam.xe5() || len(cam.ids) == 0 {
			return false, nil
		}
		activeScan.Store(&scanningConn{cam.Conn, version})
		defer activeScan.Store(nil)
		_, err := cam.get(0xd212)
		var rejectedCode rejected
		if errors.As(err, &rejectedCode) {
			return false, nil
		}
		return err == nil, err
	case "transferLog", "copyTransfer", "copyDiagnostics", "diagnostics", "scanGallery", "refreshGallery", "clearFilter":
		if cam == nil || version != q.Version {
			return nil, errors.New("reconnect to the camera")
		}
		if q.Action == "transferLog" {
			return cam.lastTransfer, nil
		}
		if q.Action == "copyDiagnostics" || q.Action == "copyTransfer" {
			log := cam.lastTransfer
			if q.Action == "copyDiagnostics" {
				log = cam.summary()["details"].(string)
			}
			cmd := exec.Command("/usr/bin/pbcopy")
			cmd.Stdin = strings.NewReader(log)
			cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
			return map[string]any{"ok": cmd.Run() == nil, "log": log}, nil
		}
		if q.Action == "diagnostics" {
			return cam.summary()["details"], nil
		}
		if q.Action == "refreshGallery" || q.Action == "clearFilter" {
			cam.stalled = false
			cam.busyHits = 0
			cam.attempts = 0
			cam.refused = false
		}
		activeScan.Store(&scanningConn{cam.Conn, version})
		defer activeScan.Store(nil)
		e := cam.scan(q.Action == "clearFilter")
		if e != nil {
			return nil, e
		}
		if cam.timing != nil && len(cam.ids) > 0 && cam.timing.list.IsZero() {
			cam.timing.list = time.Now()
		}
		return cam.summary(), nil
	}
	if cam == nil || version != q.Version || q.Index < 0 || q.Index >= len(cam.ids) {
		return nil, errors.New("reconnect to the camera")
	}
	id := cam.ids[q.Index]
	switch q.Action {
	case "preview", "photoType":
		if q.Option != "preload" {
			activeScan.Store(&scanningConn{cam.Conn, version})
			defer activeScan.Store(nil)
		}
		name, e := cam.previewName(id)
		if e != nil {
			return nil, e
		}
		if q.Action == "photoType" {
			return photo(name), nil
		}
		day := ""
		if stamp := captureTime(cam.lastInfo); stamp != "" {
			day = stamp[:4] + "-" + stamp[4:6] + "-" + stamp[6:8]
		}
		key := thumbKey(cam.name, id, cam.lastInfo)
		b := readThumb(key)
		if b == nil {
			b, e = cam.query(0x100a, id)
			var reject rejected
			if e != nil && !errors.As(e, &reject) {
				return nil, e
			}
			tag, exif := objectOrientation(cam.lastInfo), orientation(b)
			applied := tag
			if applied < 2 {
				applied = exif
			}
			cam.traceLine(fmt.Sprintf("Preview %d · orientation · ObjectInfo %d · EXIF %d · applied %d", q.Index+1, tag, exif, applied))
			b = rotatePreview(b, applied)
			if e == nil {
				saveThumb(key, b)
			}
		} else {
			cam.traceLine("Thumbnail cache hit · metadata verified")
		}
		if cam.timing != nil && cam.timing.preview.IsZero() && len(b) > 2 && b[0] == 0xff && b[1] == 0xd8 {
			cam.timing.preview = time.Now()
		}
		return map[string]any{"day": day, "name": name, "photo": photo(name), "image": base64.StdEncoding.EncodeToString(b)}, nil
	case "import":
		return importOriginal(q, id)
	}
	return nil, errors.New("unknown request")
}
func serve() string {
	home, e := os.UserHomeDir()
	if e != nil {
		panic(e)
	}
	initFolder(home)
	thumbDir = filepath.Join(home, "Library", "Caches", "local.frameport.camera", "Thumbnails")
	loadAppearance()
	loadConnections()
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		panic(e)
	}
	token := rand.Text()
	host := ln.Addr().String()
	srv := http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src data:; frame-ancestors 'none'")
		if r.Host != host || r.URL.Path != "/"+token {
			http.NotFound(w, r)
			return
		}
		if r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			body := settingsHTML(page)
			if followSystem.Load() {
				body = strings.Replace(body, `data-theme="light"`, `data-theme="light" data-auto="true"`, 1)
			} else if darkMode.Load() {
				body = strings.Replace(body, `data-theme="light"`, `data-theme="dark"`, 1)
			}
			io.WriteString(w, body)
			return
		}
		var q request
		if r.Method != "POST" || r.Header.Get("X-Frameport") != "1" || json.NewDecoder(io.LimitReader(r.Body, 2048)).Decode(&q) != nil {
			http.Error(w, "invalid", 400)
			return
		}
		val, err := action(q)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			val = map[string]any{"error": err.Error(), "offline": errors.Is(err, errSessionLost)}
		}
		json.NewEncoder(w).Encode(val)
	})}
	go srv.Serve(ln)
	return "http://" + host + "/" + token
}

func importOriginal(q request, id uint32) (result any, err error) {
	job := &photoJob{version: q.Version, index: q.Index, token: q.Token, link: cam.Conn}
	cam.job = job
	currentPhoto.Store(job)
	defer func() { currentPhoto.Store(nil); cam.job = nil }()
	start := time.Now()
	d := &transferTrace{started: start, destination: "local folder", job: job}
	if publishPhoto != nil {
		d.destination = "Android provider"
	}
	state := "transfer mode"
	var meter *importMeter
	cam.traceLine(fmt.Sprintf("Import started · object %08X", id))
	defer func() {
		var bytes, size uint32
		if meter != nil {
			bytes = meter.received.Load()
			size = meter.total
		}
		if !job.seal() {
			state = "stopped by user"
			if job.closed {
				cam.lost = true
			}
			if cam.lost {
				state += " · session ended"
			}
			result = map[string]any{"stopped": true, "offline": cam.lost}
			err = nil
		} else if state == "saved" {
			cam.savedCount++
			cam.savedBytes += uint64(size)
		} else {
			cam.failedCount++
			state = "failed during " + state
		}
		if (meter != nil && meter.trace == nil) || diagnosticsOff.Load() {
			cam.lastTransfer = ""
			return
		}
		cam.lastTransfer = d.report(state, bytes, size)
		cam.traceLine(fmt.Sprintf("Import %s · received %d of %d B · %d ms", state, bytes, size, time.Since(start).Milliseconds()))
	}()
	if e := cam.set(0xd226, 2); e != nil {
		return nil, e
	}
	defer func() { _ = cam.set(0xd226, 0) }()
	state = "original metadata"
	name, size, restore, e := cam.originalInfo(id)
	if restore {
		defer func() { _ = cam.set(0xd227, 0) }()
	}
	if e != nil {
		return nil, e
	}
	state = "opening destination"
	d.setup = time.Since(start)
	meter = &importMeter{version: version, index: q.Index, token: q.Token, name: name, total: size}
	if !diagnosticsOff.Load() {
		meter.trace = d
	}
	cam.meter = meter
	activeImport.Store(meter)
	defer func() { activeImport.Store(nil); cam.meter = nil }()
	saved, err := saveTracked(folder, name, size, func(w io.Writer) error {
		state = "download"
		started := time.Now()
		if meter.trace == nil {
			meter.loopStart.Store(&started)
		}
		e := cam.download(w, id, size)
		if meter.trace == nil {
			d.download = time.Since(started)
		}
		if e == nil {
			state = "file verification or save"
		}
		return e
	}, d)
	if err != nil {
		return nil, err
	}
	state = "saved"
	return map[string]any{"name": saved, "size": size, "rate": mbps(size, d.download)}, nil
}
