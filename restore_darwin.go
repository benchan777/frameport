package main

import (
	"context"
	"os/exec"
	"runtime"
	"sync/atomic"
	"time"
)

func savedNetwork(ctx context.Context, p priorWiFi) {
	// No shell, no password argument. networksetup uses saved credentials.
	request, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if request.Err() == nil && p.device != "" && p.previous != "" {
		_ = exec.CommandContext(request, "/usr/sbin/networksetup", "-setairportnetwork", p.device, p.previous).Run()
	}
}
func wifiAllowed() bool {
	switch locationStatus.Load() {
	case 3, 4:
		return true
	}
	return false
}
func init() {
	restoreDriver = func(ctx context.Context, p priorWiFi) string {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pool := msg(cls("NSAutoreleasePool"), "new")
		defer msg(pool, "drain")
		if !loadWiFi() {
			return failedWiFi
		}
		client := msg(cls("CWWiFiClient"), "sharedWiFiClient")
		iface := msg(client, "interfaceWithName:", str(p.device))
		if iface == 0 {
			return failedWiFi
		}
		current := func() (string, bool) {
			if !wifiAllowed() || !(macWiFi{iface: iface}).power() {
				return "", false
			}
			name := text(msg(iface, "ssid"))
			if name == "" && (msg(iface, "ssidData") != 0 || msg(iface, "bssid") != 0) {
				return "", false
			}
			return name, true
		}
		return checkPrevious(ctx, p, current, savedNetwork, pauseJoin)
	}
	// A manual switch may be observed with existing permission. Never ask
	// for location on this path, or change networks just to check readiness.
	manualReady = func(camera, host string) bool {
		if camera == "" || !nativeJoin.TryLock() {
			return false
		}
		defer nativeJoin.Unlock()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pool := msg(cls("NSAutoreleasePool"), "new")
		defer msg(pool, "drain")
		if !loadWiFi() {
			return false
		}
		if !wifiAllowed() {
			bluetooth("wifiCheck")
		}
		if !wifiAllowed() {
			return false
		}
		iface := msg(msg(cls("CWWiFiClient"), "sharedWiFiClient"), "interface")
		a := macWiFi{iface: iface, ssid: msg(str(camera), "dataUsingEncoding:", 4)}
		return iface != 0 && a.current() && a.routed(host)
	}
}

var quitting atomic.Bool

func shouldQuit(_ ID, _ SEL, _ ID) uint64 {
	if configActive() {
		return 0
	}
	needWake := wake.requested || wake.observedID != "" || endingWake
	if !needWake && !preferences().Restore {
		return 1
	}
	if !needWake && nativeJoin.TryLock() {
		empty := previousWiFi.previous == ""
		nativeJoin.Unlock()
		if empty {
			return 1
		}
	}
	if quitting.CompareAndSwap(false, true) {
		stopJoin()
		go func() {
			done := make(chan struct{})
			go func() {
				if needWake {
					lock.Lock()
					disconnect()
					lock.Unlock()
					stopGalleryRadio()
				}
				finishWiFi()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(24 * time.Second):
			}
			bluetooth("finishQuit")
		}()
	}
	return 2 // NSTerminateLater, leave the main run loop free for callbacks.
}
