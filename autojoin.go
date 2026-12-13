package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Network credentials come only from this pairing's ready notification.
// The UI identifies that notification by generation, never by password.
type joinState struct {
	Stage, Message string
	Busy           bool
	Log            string
}
type joinProgress func(string, string)
type joinTarget struct{ ssid, key, host string }

var joinDriver = func(context.Context, joinTarget, joinProgress) joinState {
	return unavailableWiFi()
}

func unavailableWiFi() joinState { return manual("Automatic joining is unavailable on this Mac.") }
func manual(s string) joinState  { return joinState{Stage: "manual", Message: s} }
func joined() joinState {
	return joinState{Stage: "joined", Message: "Connected to camera Wi-Fi. Open the gallery to browse photos."}
}

// Generation, status, and cancelJoin are protected by radioLock.
var generation int
var cancelJoin context.CancelFunc
var nativeJoin sync.Mutex

func update(r radio) {
	radioLock.Lock()
	defer radioLock.Unlock()
	if status.Network != r.Network || status.Key != r.Key {
		if cancelJoin != nil {
			cancelJoin()
			cancelJoin = nil
		}
		generation++
	} else if r.Network != "" {
		r.Join = status.Join
	}
	r.Epoch = generation
	status = r
}
func stopJoin() {
	radioLock.Lock()
	defer radioLock.Unlock()
	if cancelJoin != nil || status.Join.Stage == "joined" {
		if cancelJoin != nil {
			cancelJoin()
		}
		cancelJoin = nil
		generation++
		status.Epoch = generation
		status.Join = joinState{Stage: "details", Message: "Camera Wi-Fi details", Log: status.Join.Log}
	}
}
func startJoin(q request) (any, error) {
	radioLock.Lock()
	defer radioLock.Unlock()
	if q.Token != generation || status.Network == "" || status.RAW.Pending {
		return nil, errors.New("waiting for the X-E5 to report Wi-Fi is ready")
	}
	if status.Join.Busy {
		return status.Join, nil
	}
	if !nativeJoin.TryLock() {
		status.Join = manual("macOS is still finishing the previous Wi-Fi request. Try again shortly.")
		return status.Join, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	cancelJoin = cancel
	timer := time.AfterFunc(65*time.Second, func() {
		radioLock.Lock()
		defer radioLock.Unlock()
		if generation == q.Token && status.Join.Busy {
			generation++
			status.Epoch = generation
			cancel()
			cancelJoin = nil
			status.Join = manual("Wi-Fi setup timed out.")
			status.Join.Log = "Wi-Fi auto-join · timeout after 65 s"
		}
	})
	status.Join = joinState{Stage: "starting", Message: "Checking Mac Wi-Fi…", Busy: true}
	target := joinTarget{status.Network, status.Key, q.IP}
	go func() {
		defer timer.Stop()
		defer nativeJoin.Unlock()
		defer cancel()
		start := time.Now()
		var log string
		elapsed := func() int64 { return time.Since(start).Milliseconds() }
		progress := func(stage, message string) {
			radioLock.Lock()
			defer radioLock.Unlock()
			if q.Token == generation && ctx.Err() == nil {
				log += fmt.Sprintf(" · %s %d ms", stage, elapsed())
				status.Join = joinState{Stage: stage, Message: message, Busy: true, Log: "Wi-Fi auto-join" + log}
			}
		}
		result := joinDriver(ctx, target, progress)
		radioLock.Lock()
		defer radioLock.Unlock()
		if generation != q.Token {
			return
		}
		if ctx.Err() != nil {
			result = manual("Wi-Fi setup timed out.")
		}
		result.Log = fmt.Sprintf("Wi-Fi auto-join%s · %s %d ms", log, result.Stage, elapsed())
		if result.Stage == "manual" {
			result.Log += " · " + result.Message
		}
		status.Join = result
		cancelJoin = nil
	}()
	return status.Join, nil
}

func validTarget(t joinTarget) bool {
	return len(t.ssid) > 0 && len(t.ssid) <= 32 && len(t.key) >= 8 && len(t.key) <= 64 &&
		utf8.ValidString(t.ssid) && utf8.ValidString(t.key) && !strings.ContainsRune(t.ssid, 0) && !strings.ContainsRune(t.key, 0)
}

type wifiAdapter interface {
	power() bool
	permission(context.Context) bool
	current() bool
	scan() (bool, int)
	associate(string) (bool, int)
	routed(string) bool
}

func pauseJoin(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
func systemFailure(reason string, code int) joinState {
	if code != 0 {
		reason += fmt.Sprintf(" (macOS %d)", code)
	}
	return manual(reason)
}
func joinNetwork(ctx context.Context, t joinTarget, a wifiAdapter, progress joinProgress, pause func(context.Context, time.Duration) bool) joinState {
	stopped := manual("Wi-Fi setup interrupted.")
	if !validTarget(t) {
		return manual("The camera didn’t send a usable network name and password.")
	}
	if ctx.Err() != nil {
		return stopped
	}
	if !a.power() {
		return manual("Turn on Wi-Fi on your Mac, then try again.")
	}
	progress("permission", "Allow Location Services so macOS can show Frameport the camera network. Frameport doesn’t request coordinates.")
	if !a.permission(ctx) {
		return manual("Wi-Fi identification needs Location Services. Allow Frameport in System Settings → Privacy & Security → Location Services, or join manually.")
	}
	if ctx.Err() != nil {
		return stopped
	}
	if !a.current() {
		found := false
		code := 0
		for i := 1; i <= 3; i++ {
			if ctx.Err() != nil {
				return stopped
			}
			progress("scan", fmt.Sprintf("Looking for the camera network… %d of 3", i))
			found, code = a.scan()
			if found || a.current() {
				break
			}
			if i < 3 && !pause(ctx, 1300*time.Millisecond) {
				return stopped
			}
		}
		if ctx.Err() != nil {
			return stopped
		}
		if !a.current() {
			if !found {
				return systemFailure("Couldn’t find the camera’s secured Wi-Fi network.", code)
			}
			progress("associate", "Joining camera Wi-Fi…")
			if ctx.Err() != nil {
				return stopped
			}
			if ok, code := a.associate(t.key); !ok && !a.current() {
				return systemFailure("macOS couldn’t join the camera network.", code)
			}
		}
	}
	progress("address", "Waiting for the Mac to get a camera network address…")
	// Never probe the camera port here. A second TCP connection can disrupt
	// the X-E5's single gallery session.
	for i := 0; i < 32; i++ {
		if ctx.Err() != nil {
			return stopped
		}
		if a.current() && a.routed(t.host) {
			return joined()
		}
		if !pause(ctx, 500*time.Millisecond) {
			return stopped
		}
	}
	return manual("Couldn’t verify the camera network address. If already connected, try Open gallery.")
}
func onCameraSubnet(name, host string) bool {
	i, e := net.InterfaceByName(name)
	if e != nil {
		return false
	}
	addrs, e := i.Addrs()
	if e != nil {
		return false
	}
	return containsCamera(addrs, net.ParseIP(host))
}
func containsCamera(addrs []net.Addr, ip net.IP) bool {
	if ip.To4() == nil || !ip.IsPrivate() {
		return false
	}
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() && !n.IP.Equal(ip) && n.Contains(ip) {
			return true
		}
	}
	return false
}
