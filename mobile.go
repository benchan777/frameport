//go:build android || mobiletest

package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Each Android request gets a separate reply channel. File-state notifications
// are independent, and can arrive before the originating GATT write completes.
type deviceCall struct {
	Diagnostics         bool
	Network             int64
	ID, Session         int64
	Op, Key, Text, Host string
	Data                []byte
}
type deviceReply struct {
	Path             string
	Elapsed          int64
	DBM              int
	MTU              int
	ID, Session      int64
	Key, Error, Text string
	Data             []byte
	Network          int64
	Props            map[string]uint
}

var mobileNetwork atomic.Int64
var sequence atomic.Int64
var outbox = make(chan deviceCall, 64)
var replies sync.Map
var bootOnce sync.Once
var mobileFiles sync.Mutex
var mobileHome string

func dispatch(ctx context.Context, timeout time.Duration, c deviceCall) (deviceReply, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c.ID = sequence.Add(1)
	ch := make(chan deviceReply, 1)
	replies.Store(c.ID, ch)
	defer replies.Delete(c.ID)
	select {
	case outbox <- c:
	case <-ctx.Done():
		return deviceReply{}, ctx.Err()
	}
	select {
	case r := <-ch:
		if r.Error != "" {
			return r, errors.New(r.Error)
		}
		return r, nil
	case <-ctx.Done():
		return deviceReply{}, fmt.Errorf("%s · %w", c.Op, ctx.Err())
	}
}
func phone(op, key, text string) (string, error) {
	r, err := dispatch(context.Background(), 5*time.Minute, deviceCall{Op: op, Key: key, Text: text})
	return r.Text, err
}

func mobileRPC(op int, b []byte) []byte {
	switch op {
	case 0:
		bootOnce.Do(func() {
			mobileHome = string(b)
			thumbDir = filepath.Join(filepath.Dir(mobileHome), "cache", "Frameport", "Thumbnails")
			preference = filepath.Join(mobileHome, "destination")
			defaults = filepath.Join(mobileHome, "staging")
			folder = defaults
			// Only previous interrupted downloads can remain in this private directory.
			if files, err := os.ReadDir(defaults); err == nil {
				for _, f := range files {
					if strings.HasPrefix(f.Name(), ".frameport-") {
						os.Remove(filepath.Join(defaults, f.Name()))
					}
				}
			}
			standbyPlatform = "Android"
			verifyMobile = func(items []savedCopy) (map[int]string, error) {
				data, err := json.Marshal(items)
				if err != nil {
					return nil, err
				}
				r, err := dispatch(context.Background(), 8*time.Second, deviceCall{Op: "verifyCopies", Text: string(data)})
				if err != nil {
					return nil, err
				}
				matches := map[int]string{}
				err = json.Unmarshal([]byte(r.Text), &matches)
				return matches, err
			}
			bleAction = phoneWakeAction
			loadAppearance()
			loadConnections()
			bluetooth = mobileBluetooth
			publishPhoto = func(path, name, day string) (string, string, error) {
				r, e := dispatch(context.Background(), 5*time.Minute, deviceCall{Op: "save", Key: path, Text: name, Host: day})
				if m := activeImport.Load(); m != nil && m.trace != nil && (r.Key == "Downloads" || r.Key == "chosen folder") {
					m.trace.destination = r.Key
				}
				return r.Text, r.Path, e
			}
			joinDriver = mobileJoin
			sampleSignal = mobileSignal
			manualReady = func(_, host string) bool {
				r, err := dispatch(context.Background(), time.Second*2, deviceCall{Op: "route", Text: host})
				if err == nil && r.Network != 0 {
					mobileNetwork.Store(r.Network)
					return true
				}
				return false
			}
		})
		theme := "light"
		if followSystem.Load() {
			theme = "auto"
		} else if darkMode.Load() {
			theme = "dark"
		}
		initial, _ := json.Marshal(map[string]any{"options": preferences(), "theme": theme})
		return initial
	case 1, 4:
		var image []byte
		var q request
		var val any
		err := json.Unmarshal(b, &q)
		if err == nil {
			if op == 4 || q.Action == "thumbUsage" {
				q.nativeImage = &image
			}
			val, err = phoneAction(q)
		}
		if err != nil {
			val = map[string]any{"error": androidLabel(err.Error()), "offline": errors.Is(err, errSessionLost)}
		}
		if op == 4 {
			if fields, ok := val.(map[string]any); ok {
				if cover, ok := fields["cover"].([]byte); ok {
					image = cover
					delete(fields, "cover")
				}
			}
			return galleryPacket(val, image)
		}
		result, _ := json.Marshal(val)
		return result
	case 2:
		raw, _ := json.Marshal(<-outbox)
		return raw
	case 3:
		var r deviceReply
		if json.Unmarshal(b, &r) == nil {
			if r.ID == 0 {
				mobileNotice(r)
			} else if ch, ok := replies.Load(r.ID); ok {
				select {
				case ch.(chan deviceReply) <- r:
				default:
				}
			}
		}
	}
	return nil
}

// Operation 4 returns UTF-8 JSON, a NUL separator, then optional raw
// image bytes. JSON escapes NUL, so only the short header needs parsing.
func galleryPacket(val any, image []byte) []byte {
	header, err := json.Marshal(val)
	if err != nil {
		header = []byte(`{"error":"Invalid gallery response"}`)
		image = nil
	}
	packet := make([]byte, len(header)+1+len(image))
	copy(packet, header)
	copy(packet[len(header)+1:], image)
	return packet
}

func phoneAction(q request) (any, error) {
	switch q.Action {
	case "import":
		// Queue before the transfer so an unavailable lock never delays
		// camera I/O. Both operations run in order on the Android UI thread.
		outbox <- deviceCall{Op: "wifiPerformance", Session: 1}
		defer func() { outbox <- deviceCall{Op: "wifiPerformance"} }()
	case "choose", "downloads", "destination", "show":
		return phone(q.Action, "", "")
	case "wakeReport":
		if diagnosticsOff.Load() {
			return "", nil
		}
		return wakeReport(), nil
	case "copyInterval", "copyWake":
		log := intervalLog()
		if q.Action == "copyWake" {
			if diagnosticsOff.Load() {
				return false, nil
			}
			log = wakeReport()
		}
		if log == "" {
			return false, errors.New("No log available yet.")
		}
		_, err := phone("copy", "", log)
		return err == nil, err
	case "copyDiagnostics", "copyTransfer":
		if diagnosticsOff.Load() {
			return map[string]any{"ok": false, "log": ""}, nil
		}
		if q.Action == "copyTransfer" {
			q.Action = "transferLog"
		} else {
			q.Action = "diagnostics"
		}
		v, e := action(q)
		if e != nil {
			return nil, e
		}
		_, e = phone("copy", "", v.(string))
		return map[string]any{"ok": e == nil, "log": v}, nil
	case "backupFolder", "backupExport":
		mobileFiles.Lock()
		defer mobileFiles.Unlock()
		if configActive() {
			return nil, errors.New("wait for the transfer to finish")
		}
		if q.Action == "backupFolder" {
			path, e := phone("openBackup", "", "")
			if e != nil || path == "" {
				return "", e
			}
			if path != filepath.Join(mobileHome, "incoming") {
				return nil, errors.New("invalid backup path")
			}
			defer os.Remove(path)
			raw, e := os.ReadFile(path)
			if e != nil || len(raw) > 6<<20 {
				return nil, errors.New("cannot read backup")
			}
			item, e := decodeBackup(raw, "")
			if e != nil {
				return nil, e
			}
			if _, e = backupName(item.Name); e != nil {
				return nil, e
			}
			lock.Lock()
			defer lock.Unlock()
			if configActive() {
				return nil, errors.New("wait for the transfer to finish")
			}
			if _, e = os.Lstat(filepath.Join(settingsDir(), item.ID+".fpbackup")); !os.IsNotExist(e) {
				return nil, errors.New("a backup with that ID already exists")
			}
			return "Backup imported.", storeBackup(item)
		}
		if _, e := loadBackup(q.ID); e != nil {
			return nil, e
		}
		return phone("export", filepath.Join(settingsDir(), q.ID+".fpbackup"), q.ID+".fpbackup")
	case "backupStatus":
		s := configStatus()
		s.Message = androidLabel(s.Message)
		s.Log = androidLabel(s.Log)
		return s, nil
	case "joinWiFi":
		v, e := action(q)
		if s, ok := v.(joinState); ok {
			s.Message = androidLabel(s.Message)
			return s, e
		}
		return v, e
	case "radio":
		r, e := action(q)
		if e != nil {
			return nil, e
		}
		s := r.(radio)
		s.Join.Message = androidLabel(s.Join.Message)
		return s, nil
	case "connect":
		if mobileNetwork.Load() == 0 {
			r, err := dispatch(context.Background(), 3*time.Second, deviceCall{Op: "route", Text: q.IP, Key: "explicit"})
			if err != nil || r.Network == 0 {
				return nil, errors.New("Join the camera Wi-Fi network first.")
			}
			mobileNetwork.Store(r.Network)
		}
		network := mobileNetwork.Load()
		q.cameraRoute = network
		v, err := action(q)
		if err != nil {
			mobileNetwork.CompareAndSwap(network, 0)
		} else if info, ok := v.(map[string]any); ok {
			name, _ := info["name"].(string)
			if network != 0 && strings.Contains(strings.ToUpper(name), "X-E5") {
				outbox <- deviceCall{Op: "rememberCamera", Network: network}
			}
		}
		return v, err
	case "manualWiFi":
		stopJoin()
		mobileNetwork.Store(0)
		return phone("release", "", "")
	}
	return action(q)
}

// Bind readings to the gallery's Android Network, even while another
// Wi-Fi network or cellular connection is the system default.
func mobileSignal(s *signalTarget) signalReading {
	if s.route == 0 || mobileNetwork.Load() != s.route {
		return signalReading{}
	}
	r, err := dispatch(context.Background(), 1500*time.Millisecond, deviceCall{Op: "wifiSignal", Network: s.route})
	if err != nil || mobileNetwork.Load() != s.route {
		return signalReading{}
	}
	return signalReading{DBM: r.DBM, Details: r.Text}
}

func mobileJoin(ctx context.Context, t joinTarget, progress joinProgress) joinState {
	progress("scan", "Waiting for the X-E5. If the Wi-Fi panel opens, select the camera and return.")
	r, e := dispatch(ctx, 60*time.Second, deviceCall{Op: "join", Text: t.ssid, Key: t.key, Host: t.host})
	if e != nil || r.Network == 0 {
		if r.Key == "saved" && r.Text != "" {
			progress(r.Text, "Checking camera Wi-Fi…")
		}
		if ctx.Err() == nil && r.Key != "saved" {
			outbox <- deviceCall{Op: "release"}
		}
		if e != nil {
			return manual(e.Error())
		}
		return manual("Choose the X-E5 network in Wi-Fi settings.")
	}
	if ctx.Err() != nil {
		return manual("Wi-Fi connection canceled.")
	}
	mobileNetwork.Store(r.Network)
	if r.Text != "" {
		progress(r.Text, "Connected to camera Wi-Fi.")
	}
	return joined()
}
func androidLabel(s string) string {
	return strings.NewReplacer("this Mac", "this device", "your Mac", "your device", "Mac Wi-Fi", "Android Wi-Fi", "macOS", "Android").Replace(s)
}
