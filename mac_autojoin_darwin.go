package main

import (
	"context"
	"fmt"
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

type macWiFi struct {
	iface, ssid, network ID
	ctx                  context.Context
	target               string
	prior                *priorWiFi
	progress             joinProgress
}

func adapterFor(name string) *macWiFi {
	iface := msg(msg(cls("CWWiFiClient"), "sharedWiFiClient"), "interface")
	data := msg(str(name), "dataUsingEncoding:", 4)
	if iface == 0 || data == 0 {
		return nil
	}
	return &macWiFi{iface: iface, ssid: data, target: name}
}

func (a macWiFi) power() bool { return objc.Send[bool](a.iface, sel("powerOn")) }
func (a macWiFi) permission(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	if wifiAllowed() {
		return true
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
	return personalSecurity(msg(a.iface, "security"))
}
func personalSecurity(security ID) bool {
	switch security {
	case 4, 5, 11, 13:
		return true
	}
	return false
}
func (a *macWiFi) scan() (bool, int) {
	a.network = 0
	var e ID
	// Never pass a nil SSID, which would request a broadcast scan.
	if a.ssid == 0 || a.ctx.Err() != nil {
		return false, 0
	}
	a.progress("CoreWLAN scan · directed", "")
	hits := msg(a.iface, "scanForNetworksWithSSID:error:", a.ssid, unsafe.Pointer(&e))
	if hits == 0 {
		return false, int(msg(e, "code"))
	}
	return a.choose(hits), 0
}
func supports(obj ID, name string) bool {
	return obj != 0 && objc.Send[bool](obj, sel("respondsToSelector:"), sel(name))
}
func (a *macWiFi) cached() bool {
	if !supports(a.iface, "cachedScanResults") {
		return false
	}
	return a.choose(msg(a.iface, "cachedScanResults"))
}
func (a *macWiFi) choose(hits ID) bool {
	a.network = 0
	if hits == 0 {
		return false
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
				if !diagnosticsOff.Load() {
					a.progress("Secure camera match · "+radioDetails(n), "")
				}
				return true
			}
		}
	}
	return false
}

// Keep the original network across cached association and fallback.
func (a *macWiFi) capturePrevious() {
	if a.prior != nil {
		return
	}
	start := time.Now()
	a.prior = &priorWiFi{text(msg(a.iface, "interfaceName")), text(msg(a.iface, "ssid")), a.target}
	a.progress.measured("Previous network lookup", start, a.prior.previous != "")
}
func (a *macWiFi) associate(password string) (bool, int) {
	if a.network == 0 {
		return false, 0
	}
	if a.prior == nil || a.ctx.Err() != nil || !wifiAllowed() {
		return false, 0
	}
	var e ID
	rememberNetwork(a.prior.device, a.prior.previous, a.target)
	ok := objc.Send[bool](a.iface, sel("associateToNetwork:password:error:"), a.network, str(password), unsafe.Pointer(&e))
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

// Per Bluetooth scan. No network discovery, permission prompt or change
// of network here. The join never waits for the preparation worker.
type wifiPreparation struct {
	report atomic.Pointer[string]
}

var preparation atomic.Pointer[wifiPreparation]

func startPreparation() {
	state := new(wifiPreparation)
	preparation.Store(state)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pool := msg(cls("NSAutoreleasePool"), "new")
		defer msg(pool, "drain")
		start := time.Now()
		result := "Wi-Fi preparation unavailable"
		if loadWiFi() {
			client := msg(cls("CWWiFiClient"), "sharedWiFiClient")
			iface := msg(client, "interface")
			loaded := time.Now()
			bluetooth("wifiCheck")
			result = fmt.Sprintf("During Bluetooth · Wi-Fi setup %s · adapter %t · permission check %s · authorized %t", preciseMS(loaded.Sub(start)), iface != 0, preciseMS(time.Since(loaded)), wifiAllowed())
		}
		state.report.Store(&result)
	}()
}

// Before a gallery socket exists, only use RSSI from the active, matching
// camera network. This never scans or requests location permission.
func setupReading(epoch int) *signalReading {
	radioLock.Lock()
	network := status.Network
	valid := epoch == status.Epoch && network != ""
	radioLock.Unlock()
	if !valid || !wifiAllowed() || !signalLock.TryLock() {
		return nil
	}
	defer signalLock.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := msg(cls("NSAutoreleasePool"), "new")
	defer msg(pool, "drain")
	if !loadWiFi() {
		return nil
	}
	a := adapterFor(network)
	if a == nil || !a.current() {
		return nil
	}
	n := int(msg(a.iface, "rssiValue"))
	if n >= 0 || n <= -127 || !a.current() {
		return nil
	}
	return &signalReading{DBM: n, Details: radioDetailsAt(a.iface, n)}
}

func init() {
	setupSignal = setupReading
	prepareWiFi = startPreparation
	joinDriver = func(ctx context.Context, target joinTarget, progress joinProgress) joinState {
		return runMacJoins(ctx, progress, func(attempt int) joinState {
			return macJoin(ctx, target, progress, attempt)
		}, pauseJoin)
	}
}
func macJoin(ctx context.Context, target joinTarget, progress joinProgress, attempt int) joinState {
	if !validTarget(target) {
		return manual("The camera didn’t send a usable network name and password.")
	}
	if state := preparation.Load(); attempt == 1 && state != nil {
		if detail := state.report.Load(); detail != nil {
			progress(*detail, "")
		} else {
			progress("Wi-Fi preparation still running", "")
		}
	}
	if ctx.Err() != nil {
		return manual("Wi-Fi setup interrupted.")
	}
	// The blocking CoreWLAN calls and their autoreleased objects share this
	// worker thread and pool. Bluetooth and AppKit stay on the main thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := msg(cls("NSAutoreleasePool"), "new")
	defer msg(pool, "drain")
	start := time.Now()
	if !loadWiFi() {
		return unavailableWiFi()
	}
	a := adapterFor(target.ssid)
	progress.measured("Wi-Fi adapter setup", start, a != nil)
	if a == nil {
		return manual("No Mac Wi-Fi adapter was found.")
	}
	a.ctx, a.progress = ctx, progress
	return joinNetwork(ctx, target, a, progress, pauseJoin)
}

// CWNetwork and CWInterface both expose these signal and channel values.
// Keep SSIDs, device addresses and credentials out of the diagnostics.
func radioDetails(source ID) string {
	return radioDetailsAt(source, int(msg(source, "rssiValue")))
}
func radioDetailsAt(source ID, rssi int) string {
	var band, number, width int
	if ch := msg(source, "wlanChannel"); ch != 0 {
		band = int(msg(ch, "channelBand"))
		number = int(msg(ch, "channelNumber"))
		width = int(msg(ch, "channelWidth"))
	}
	return formatRadio(band, number, width, rssi, int(msg(source, "noiseMeasurement")))
}

func (a *macWiFi) linkRadio() string {
	if !wifiAllowed() || !a.current() {
		return "Camera radio sample unavailable"
	}
	return radioDetails(a.iface)
}
