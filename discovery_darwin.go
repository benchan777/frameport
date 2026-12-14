package main

import (
	"context"
	"fmt"
	"runtime"
	"sync/atomic"
	"time"
)

var pendingDiscovery atomic.Pointer[discovery[*macWiFi]]

func cancelDiscovery() {
	if prev := pendingDiscovery.Swap(nil); prev != nil {
		prev.cancel()
	}
}

// The access point may not yet be visible. Run one SSID-specific scan
// only. Do not prompt, switch networks, or handle a password here.
func beginDiscovery(name string) string {
	cancelDiscovery()
	if !wifiAllowed() {
		return "Early discovery skipped · location authorization unavailable"
	}
	if !validSSID(name) {
		return "Early discovery skipped · network name unavailable"
	}
	d := newDiscovery[*macWiFi](name)
	pendingDiscovery.Store(d)
	go func() {
		defer close(d.done)
		defer d.cancel()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pool := msg(cls("NSAutoreleasePool"), "new")
		defer msg(pool, "drain")
		if !loadWiFi() || d.ctx.Err() != nil || !wifiAllowed() {
			return
		}
		a := adapterFor(name)
		if a == nil || !a.power() || a.current() || d.ctx.Err() != nil {
			return
		}
		start := time.Now()
		source := "cache"
		found := a.cached()
		cacheTime := time.Since(start)
		code := 0
		if !found && d.ctx.Err() == nil && wifiAllowed() {
			source = "targeted scan"
			found, code = a.scan()
		}
		a.earlyAt = time.Now()
		sample := a.earlyLog
		a.earlyLog = fmt.Sprintf("Early discovery · cache %s · source %s · total %s · secure match %t · code %d", preciseMS(cacheTime), source, preciseMS(a.earlyAt.Sub(start)), found, code)
		if sample != "" {
			a.earlyLog += "\n  Early discovery · " + sample
		}
		if d.ctx.Err() == nil {
			d.serve(a)
		}
	}()
	return "Early discovery dispatched"
}

func adapterFor(name string) *macWiFi {
	iface := msg(msg(cls("CWWiFiClient"), "sharedWiFiClient"), "interface")
	data := msg(str(name), "dataUsingEncoding:", 4)
	if iface == 0 || data == 0 {
		return nil
	}
	return &macWiFi{iface: iface, ssid: data, target: name}
}

func (a *macWiFi) join(ctx context.Context, target joinTarget, p joinProgress) joinState {
	a.ctx, a.progress = ctx, p
	return joinNetwork(ctx, target, a, p, pauseJoin)
}
func (a *macWiFi) earlyMatch() bool {
	return a.network != 0 && !a.earlyAt.IsZero() && time.Since(a.earlyAt) < 12*time.Second && a.matches(a.network)
}

func takeDiscovery(ctx context.Context, t joinTarget, p joinProgress) (joinState, bool) {
	d := pendingDiscovery.Load()
	if d == nil || ctx.Err() != nil || !pendingDiscovery.CompareAndSwap(d, nil) {
		return joinState{}, false
	}
	start := time.Now()
	p("discovery", "Checking the camera network…")
	var result joinState
	ok := d.use(ctx, t.ssid, func(a *macWiFi) {
		p(a.earlyLog, "")
		p(fmt.Sprintf("Early discovery · head start %s · remaining wait %s · result age %s", preciseMS(start.Sub(d.started)), preciseMS(time.Since(start)), preciseMS(time.Since(a.earlyAt))), "")
		result = a.join(ctx, t, p)
	})
	if !ok {
		p("Early discovery unavailable · continuing with normal adapter", "")
	}
	return result, ok
}
