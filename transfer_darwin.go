package main

import (
	"context"
	"fmt"
	"net"
	"runtime"
	"strings"
)

// Use CoreWLAN only if the camera socket is on its interface. No scanning,
// location prompt or collection of network names or hardware addresses.
func init() {
	radioSample = func(ctx context.Context, link net.Conn) string {
		const unavailable = "Mac Wi-Fi sample unavailable"
		tcp, ok := link.(*net.TCPConn)
		if !ok || ctx.Err() != nil {
			return unavailable
		}
		local, ok := tcp.LocalAddr().(*net.TCPAddr)
		if !ok {
			return unavailable
		}
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pool := msg(cls("NSAutoreleasePool"), "new")
		defer msg(pool, "drain")
		if !loadWiFi() {
			return unavailable
		}
		iface := msg(msg(cls("CWWiFiClient"), "sharedWiFiClient"), "interface")
		if iface == 0 {
			return unavailable
		}
		device, e := net.InterfaceByName(text(msg(iface, "interfaceName")))
		if e != nil {
			return unavailable
		}
		addresses, e := device.Addrs()
		if e != nil {
			return unavailable
		}
		for _, a := range addresses {
			ip, _, _ := net.ParseCIDR(a.String())
			if !ip.Equal(local.IP) {
				continue
			}
			var parts []string
			if ch := msg(iface, "wlanChannel"); ch != 0 {
				parts = append(parts, fmt.Sprintf("channel %d", msg(ch, "channelNumber")))
			}
			if r := int(msg(iface, "rssiValue")); r < 0 && r > -127 {
				parts = append(parts, fmt.Sprintf("RSSI %d dBm", r))
			}
			if n := int(msg(iface, "noiseMeasurement")); n < 0 && n > -127 {
				parts = append(parts, fmt.Sprintf("noise %d dBm", n))
			}
			if len(parts) > 0 {
				return strings.Join(parts, " · ")
			}
		}
		return unavailable
	}
}
