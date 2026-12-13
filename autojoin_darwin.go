package main

import (
	"context"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

var locationManager ID // main thread only
var locationStatus atomic.Int32

func locationChanged(_ ID, _ SEL, m ID) {
	if m == locationManager {
		locationStatus.Store(int32(msg(m, "authorizationStatus")))
	}
}

// Only ask for authorization to identify Wi-Fi networks. No location
// updates, coordinates or monitoring are requested.
func checkLocation(self ID, ask bool) {
	if locationManager == 0 {
		locationManager = msg(msg(cls("CLLocationManager"), "alloc"), "init")
		if locationManager == 0 {
			locationStatus.Store(-1)
			return
		}
		msg(locationManager, "setDelegate:", self)
	}
	locationChanged(0, 0, locationManager)
	if ask && locationStatus.Load() == 0 {
		msg(locationManager, "requestWhenInUseAuthorization")
	}
}

type macWiFi struct{ iface, ssid, network ID }

func (a macWiFi) power() bool { return objc.Send[bool](a.iface, sel("powerOn")) }
func (a macWiFi) permission(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	bluetooth("wifiPermission")
	for i := 0; i < 60; i++ {
		switch locationStatus.Load() {
		case 3, 4:
			return true
		case 0:
			if !pauseJoin(ctx, 500*time.Millisecond) {
				return false
			}
			bluetooth("wifiCheck")
		default:
			return false
		}
	}
	return false
}
func (a macWiFi) matches(obj ID) bool {
	data := msg(obj, "ssidData")
	return data != 0 && objc.Send[bool](a.ssid, sel("isEqualToData:"), data)
}
func (a macWiFi) current() bool {
	if !a.matches(a.iface) {
		return false
	}
	switch msg(a.iface, "security") {
	case 4, 5, 11, 13:
		return true
	}
	return false
}
func (a *macWiFi) scan() (bool, int) {
	a.network = 0
	var e ID
	hits := msg(a.iface, "scanForNetworksWithSSID:error:", a.ssid, unsafe.Pointer(&e))
	if hits == 0 {
		return false, int(msg(e, "code"))
	}
	iter := msg(hits, "objectEnumerator")
	for n := msg(iter, "nextObject"); n != 0; n = msg(iter, "nextObject") {
		if !a.matches(n) {
			continue
		}
		// WPA2 Personal, WPA3 Personal and WPA3 Transition.
		for _, security := range []int{4, 11, 13} {
			if objc.Send[bool](n, sel("supportsSecurity:"), security) {
				a.network = n
				return true, 0
			}
		}
	}
	return false, 0
}
func (a macWiFi) associate(password string) (bool, int) {
	if a.network == 0 {
		return false, 0
	}
	var e ID
	previous := text(msg(a.iface, "ssid"))
	device := text(msg(a.iface, "interfaceName"))
	camera := text(msg(a.network, "ssid"))
	ok := objc.Send[bool](a.iface, sel("associateToNetwork:password:error:"), a.network, str(password), unsafe.Pointer(&e))
	if ok || a.current() {
		rememberNetwork(device, previous, camera)
	}
	if !ok {
		return false, int(msg(e, "code"))
	}
	return true, 0
}
func (a macWiFi) routed(host string) bool {
	return onCameraSubnet(text(msg(a.iface, "interfaceName")), host)
}

var loadWiFi = sync.OnceValue(func() bool {
	for _, s := range []string{"CoreWLAN", "CoreLocation"} {
		if _, e := purego.Dlopen("/System/Library/Frameworks/"+s+".framework/"+s, purego.RTLD_GLOBAL|purego.RTLD_LAZY); e != nil {
			return false
		}
	}
	return cls("CWWiFiClient") != 0 && cls("CLLocationManager") != 0
})

func init() {
	joinDriver = func(ctx context.Context, target joinTarget, progress joinProgress) joinState {
		if !validTarget(target) {
			return manual("The camera didn’t send a usable network name and password.")
		}
		// The blocking CoreWLAN calls and their autoreleased objects share this
		// worker thread and pool. Bluetooth and AppKit stay on the main thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pool := msg(cls("NSAutoreleasePool"), "new")
		defer msg(pool, "drain")
		if !loadWiFi() {
			return unavailableWiFi()
		}
		client := msg(cls("CWWiFiClient"), "sharedWiFiClient")
		iface := msg(client, "interface")
		if iface == 0 {
			return manual("No Mac Wi-Fi adapter was found.")
		}
		ssidData := msg(str(target.ssid), "dataUsingEncoding:", 4)
		if ssidData == 0 {
			return unavailableWiFi()
		}
		return joinNetwork(ctx, target, &macWiFi{iface: iface, ssid: ssidData}, progress, pauseJoin)
	}
}
