package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Only Mac has the opt-in setting. Other platforms keep their existing behavior.
var diagnosticsOff atomic.Bool

type connectionSettings struct{ Gallery, Restore, SmallRequests, Diagnostics bool }

func applyConnections(v connectionSettings) {
	options.connectionSettings = v
	if galleryWakeLog != nil {
		diagnosticsOff.Store(!v.Diagnostics)
	}
}

var options = struct {
	sync.Mutex
	connectionSettings
}{connectionSettings: connectionSettings{true, true, true, false}}

func preferences() connectionSettings {
	options.Lock()
	defer options.Unlock()
	return options.connectionSettings
}
func settingsFile() string { return filepath.Join(filepath.Dir(preference), "connections.json") }
func loadConnections() {
	options.Lock()
	defer options.Unlock()
	v := connectionSettings{true, true, true, false}
	if data, e := os.ReadFile(settingsFile()); e == nil {
		candidate := v
		if json.Unmarshal(data, &candidate) == nil {
			v = candidate
		}
	}
	applyConnections(v)
}
func setOption(name string, on bool) error {
	options.Lock()
	defer options.Unlock()
	v := options.connectionSettings
	switch name {
	case "diagnosticLogging":
		v.Diagnostics = on
	case "autoGallery":
		v.Gallery = on
	case "smallRequests":
		v.SmallRequests = on
	case "restore":
		v.Restore = on
	default:
		return errors.New("unknown preference")
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err = writePreference(settingsFile(), string(data)); err != nil {
		return err
	}
	applyConnections(v)
	return nil
}
func settingsHTML(body string) string {
	v := preferences()
	for id, on := range map[string]bool{"autoGallery": v.Gallery, "restore": v.Restore, "smallRequests": v.SmallRequests, "diagnosticLogging": v.Diagnostics} {
		if !on {
			needle := "id=\"" + id + "\""
			body = strings.Replace(body, needle+" checked", needle, 1)
		}
	}
	return body
}

// Session only. Use the operating system's saved network profile, never
// read, log or persist credentials for the user's normal Wi-Fi.
type priorWiFi struct{ device, previous, camera string }

var previousWiFi priorWiFi // protected by nativeJoin
func rememberNetwork(device, previous, camera string) {
	if device != "" && previous != "" && previous != camera && camera != "" && !strings.ContainsRune(previous, 0) && len(previous) <= 32 {
		previousWiFi = priorWiFi{device, previous, camera}
	}
}

const (
	restoredWiFi = "Reconnected to your previous Wi-Fi network."
	keptWiFi     = "Kept your current Wi-Fi connection."
	failedWiFi   = "Couldn’t confirm the previous Wi-Fi connection. Check the Mac Wi-Fi menu."
)

var restoreDriver = func(context.Context, priorWiFi) string { return failedWiFi }
var manualReady = func(string, string) bool { return false }

func restorePrevious(ctx context.Context) string {
	for !nativeJoin.TryLock() {
		if !pauseJoin(ctx, 100*time.Millisecond) {
			return failedWiFi
		}
	}
	defer nativeJoin.Unlock()
	previous := previousWiFi
	previousWiFi = priorWiFi{}
	if previous.previous == "" || !preferences().Restore {
		return ""
	}
	if ctx.Err() != nil {
		return failedWiFi
	}
	return restoreDriver(ctx, previous)
}
func finishWiFi() string {
	ctx, cancel := context.WithTimeout(context.Background(), 13*time.Second)
	defer cancel()
	return restorePrevious(ctx)
}
func checkPrevious(ctx context.Context, p priorWiFi, current func() (string, bool), rejoin func(context.Context, priorWiFi), pause func(context.Context, time.Duration) bool) string {
	// If another network took over, the user's choice wins. A powered-off
	// interface or lost permission also prevents making any changes.
	state := func() string {
		s, ok := current()
		switch {
		case !ok:
			return failedWiFi
		case s == p.previous:
			return restoredWiFi
		case s != "" && s != p.camera:
			return keptWiFi
		default:
			return ""
		}
	}
	if answer := state(); answer != "" {
		return answer
	}
	if !pause(ctx, 400*time.Millisecond) {
		return failedWiFi
	}
	if answer := state(); answer != "" {
		return answer
	}
	if ctx.Err() != nil || !preferences().Restore {
		return ""
	}
	rejoin(ctx, p)
	for n := 0; n < 20; n++ {
		if answer := state(); answer != "" {
			return answer
		}
		if !pause(ctx, 350*time.Millisecond) {
			break
		}
	}
	return failedWiFi
}
