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
var prepareWiFi func()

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
			partial := status.Join.Log
			status.Join = manual("Wi-Fi setup timed out.")
			status.Join.Log = partial + " · timeout after 65 s"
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
				// A diagnostic has no user-facing status and cannot change join state.
				if message == "" {
					log += "\n  " + stage
					status.Join.Log = "Wi-Fi auto-join" + log
					return
				}
				if prepareWiFi != nil {
					log += fmt.Sprintf("\n+%s · %s", preciseMS(time.Since(start)), stage)
				} else {
					log += fmt.Sprintf(" · %s %d ms", stage, elapsed())
				}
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
		if prepareWiFi != nil {
			result.Log = fmt.Sprintf("Wi-Fi auto-join%s\nWi-Fi total · %s · %s", log, result.Stage, preciseMS(time.Since(start)))
		} else {
			result.Log = fmt.Sprintf("Wi-Fi auto-join%s · %s %d ms", log, result.Stage, elapsed())
		}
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

// These methods are optional. A cache miss, a redacted network profile or
// an unverified result always leaves the fresh CoreWLAN scan available.
type quickWiFi interface {
	wifiAdapter
	capturePrevious()
	cached() bool
	saved() bool
	joinSaved(context.Context) bool
}

func (p joinProgress) measured(name string, start time.Time, ok bool) {
	p(fmt.Sprintf("%s · %s · success %t", name, preciseMS(time.Since(start)), ok), "")
}

type joinAttempt struct {
	ctx      context.Context
	target   joinTarget
	a        wifiAdapter
	progress joinProgress
	pause    func(context.Context, time.Duration) bool
}

func (j joinAttempt) check(label string, f func() bool) bool {
	if j.ctx.Err() != nil {
		return false
	}
	start := time.Now()
	ok := f()
	j.progress.measured(label, start, ok)
	return ok && j.ctx.Err() == nil
}

// Never open a test TCP socket. The X-E5 accepts only one gallery session.
func (j joinAttempt) verify(path string, polls int) bool {
	j.progress("address", "Waiting for the Mac to get a camera network address…")
	start := time.Now()
	seen := false
	for i := 0; i < polls && j.ctx.Err() == nil; i++ {
		if j.a.current() {
			if !seen {
				j.progress.measured(path+" · secure network confirmed", start, true)
				seen = true
			}
			if j.a.routed(j.target.host) && j.ctx.Err() == nil {
				j.progress.measured(path+" · address verified", start, true)
				return true
			}
		}
		if i+1 < polls && !j.pause(j.ctx, 500*time.Millisecond) {
			break
		}
	}
	j.progress.measured(path+" · address verified", start, false)
	return false
}

func (j joinAttempt) associate(path string) (bool, int) {
	j.progress("associate", "Joining camera Wi-Fi…")
	if j.ctx.Err() != nil {
		return false, 0
	}
	if a, ok := j.a.(quickWiFi); ok {
		a.capturePrevious()
	}
	if j.ctx.Err() != nil {
		return false, 0
	}
	start := time.Now()
	ok, code := j.a.associate(j.target.key)
	j.progress.measured(path+" · CoreWLAN association", start, ok)
	if !ok {
		j.progress(fmt.Sprintf("%s · association code %d", path, code), "")
	}
	return ok, code
}

func (j joinAttempt) quick(a quickWiFi) bool {
	j.progress("cache", "Checking for the camera network…")
	if j.check("Secure cached match", a.cached) {
		ok, _ := j.associate("Cache")
		if ok || j.check("Cache · current after error", a.current) {
			// A stale cache entry may appear to work. Confirm both the
			// secured SSID and the local address before reporting success.
			if j.verify("Cache", 13) {
				return true
			}
			if j.check("Cache · still associated", a.current) {
				return false
			}
		}
	}
	if j.check("Secure saved profile", a.saved) {
		j.progress("associate", "Joining saved camera Wi-Fi…")
		if j.ctx.Err() != nil {
			return false
		}
		a.capturePrevious()
		if j.ctx.Err() != nil {
			return false
		}
		start := time.Now()
		request, cancel := context.WithTimeout(j.ctx, 5*time.Second)
		ok := a.joinSaved(request)
		timedOut := request.Err() == context.DeadlineExceeded
		cancel()
		j.progress.measured("Saved · networksetup", start, ok)
		if timedOut {
			j.progress("Saved · command timed out", "")
		}
		// networksetup can exit successfully even if macOS didn't switch.
		if ok || j.check("Saved · current after error", a.current) {
			if j.verify("Saved", 11) {
				return true
			}
		}
	}
	return false
}

func joinNetwork(ctx context.Context, t joinTarget, a wifiAdapter, progress joinProgress, pause func(context.Context, time.Duration) bool) joinState {
	stopped := manual("Wi-Fi setup interrupted.")
	if !validTarget(t) {
		return manual("The camera didn’t send a usable network name and password.")
	}
	j := joinAttempt{ctx, t, a, progress, pause}
	if ctx.Err() != nil {
		return stopped
	}
	if !j.check("Adapter power", a.power) {
		return manual("Turn on Wi-Fi on your Mac, then try again.")
	}
	progress("permission", "Allow Location Services so macOS can show Frameport the camera network. Frameport doesn’t request coordinates.")
	if !j.check("Location authorization", func() bool { return a.permission(ctx) }) {
		return manual("Wi-Fi identification needs Location Services. Allow Frameport in System Settings → Privacy & Security → Location Services, or join manually.")
	}
	current := j.check("Initial camera network check", a.current)
	path := "Already connected"
	if fast, ok := a.(quickWiFi); ok && !current && ctx.Err() == nil {
		if j.quick(fast) {
			return joined()
		}
		if ctx.Err() != nil {
			return stopped
		}
		progress("Fast paths unverified · using standard join", "")
		current = j.check("Fallback · current network", a.current)
		path = "Fallback"
	}
	if !current {
		path = "Fresh scan"
		found, code := false, 0
		for i := 1; i <= 3; i++ {
			if ctx.Err() != nil {
				return stopped
			}
			progress("scan", fmt.Sprintf("Looking for the camera network… %d of 3", i))
			start := time.Now()
			found, code = a.scan()
			progress.measured(fmt.Sprintf("Fresh scan %d · secured match (code %d)", i, code), start, found)
			current = j.check("After scan · current network", a.current)
			if found || current {
				break
			}
			if i < 3 && !pause(ctx, 1300*time.Millisecond) {
				return stopped
			}
		}
		if ctx.Err() != nil {
			return stopped
		}
		if !current {
			if !found {
				return systemFailure("Couldn’t find the camera’s secured Wi-Fi network.", code)
			}
			if ok, code := j.associate(path); !ok && !j.check("After association error · current network", a.current) {
				return systemFailure("macOS couldn’t join the camera network.", code)
			}
		}
	}
	if j.verify(path, 32) {
		return joined()
	}
	if ctx.Err() != nil {
		return stopped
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
