package main

import (
	"context"
	"fmt"
	"github.com/ebitengine/purego"
	"net"
	"runtime"
	"syscall"
	"time"
)

// Use CoreWLAN only if the camera socket is on its interface. No scanning,
// location prompt or collection of network names or hardware addresses.
func init() {
	// Configure only the X-E5 socket before TCP negotiates window scaling.
	// Keep a larger existing buffer and allow macOS to decline either hint.
	dialCamera = func(network, address string, timeout time.Duration) (net.Conn, error) {
		d := net.Dialer{Timeout: timeout, Control: func(_, _ string, c syscall.RawConn) error {
			return c.Control(func(raw uintptr) {
				fd := int(raw)
				if current, e := syscall.GetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_RCVBUF); e == nil {
					for size := 2 << 20; size > current && size >= 512<<10; size /= 2 {
						if syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_RCVBUF, size) == nil {
							break
						}
					}
				}
				_ = syscall.SetsockoptInt(fd, syscall.IPPROTO_TCP, syscall.TCP_SENDMOREACKS, 1)
			})
		}}
		return d.Dial(network, address)
	}
	// Darwin's TCP_CONNECTION_INFO returns the tcp_connection_info struct.
	// Use only the fixed prefix of the arm64 ABI, checking its returned size.
	var info func(int32, int32, int32, *[256]byte, *uint32) int32
	if fn, err := purego.Dlsym(purego.RTLD_DEFAULT, "getsockopt"); err == nil {
		purego.RegisterFunc(&info, fn)
	}
	platformProbe = func(link net.Conn) func() pauseSample {
		tcp, ok := link.(*net.TCPConn)
		if !ok {
			return nil
		}
		raw, e := tcp.SyscallConn()
		if e != nil {
			return nil
		}
		var index int
		if peer, e := net.InterfaceByName("awdl0"); e == nil {
			index = peer.Index
		}
		return func() pauseSample {
			s := pauseSample{queue: -1}
			_ = raw.Control(func(fd uintptr) {
				if v, e := syscall.GetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_NREAD); e == nil {
					s.queue = v
				}
				var buf [256]byte
				size := uint32(len(buf))
				if info != nil && info(int32(fd), syscall.IPPROTO_TCP, 0x106, &buf, &size) == 0 && size >= 104 {
					s.decodeTCP(buf[:104])
				}
			})
			// Aggregate interface counters only. AWDL can be idle during radio
			// scheduling, so a zero delta does not rule out off-channel activity.
			if index != 0 {
				if b, e := syscall.RouteRIB(syscall.NET_RT_IFLIST, index); e == nil {
					msgs, _ := syscall.ParseRoutingMessage(b)
					for _, m := range msgs {
						if a, ok := m.(*syscall.InterfaceMessage); ok && int(a.Header.Index) == index {
							s.peer = true
							s.peerBytes = a.Header.Data.Ibytes + a.Header.Data.Obytes
							break
						}
					}
				}
			}
			return s
		}
	}
	socketDetail = func(fd uintptr) string {
		s := ""
		if v, e := syscall.GetsockoptInt(int(fd), syscall.IPPROTO_TCP, syscall.TCP_SENDMOREACKS); e == nil {
			s = fmt.Sprintf(" · extra ACKs %t", v != 0)
		}
		const tcpConnectionInfo = 0x106
		var buf [256]byte
		size := uint32(len(buf))
		if info != nil && info(int32(fd), syscall.IPPROTO_TCP, tcpConnectionInfo, &buf, &size) == 0 && size >= 104 {
			var snap pauseSample
			snap.decodeTCP(buf[:104])
			s += " · " + snap.counters()
		}
		return s
	}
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
		if cameraInterface(iface, local.IP) {
			return radioDetails(iface)
		}
		return unavailable
	}
	sampleSignal = func(s *signalTarget) signalReading {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pool := msg(cls("NSAutoreleasePool"), "new")
		defer msg(pool, "drain")
		if !loadWiFi() {
			return signalReading{}
		}
		iface := msg(msg(cls("CWWiFiClient"), "sharedWiFiClient"), "interface")
		if iface == 0 || !cameraInterface(iface, s.local) {
			return signalReading{}
		}
		// A manual connection can have no Bluetooth name. In that case
		// the verified X-E5 gallery socket identifies the Wi-Fi link.
		if s.ssid != "" {
			if !wifiAllowed() {
				return signalReading{}
			}
			a := macWiFi{iface: iface, ssid: msg(str(s.ssid), "dataUsingEncoding:", 4)}
			if a.ssid == 0 || !a.current() {
				return signalReading{}
			}
		}
		dbm := int(msg(iface, "rssiValue"))
		return signalReading{DBM: dbm, Details: radioDetailsAt(iface, dbm)}
	}
}

func cameraInterface(iface ID, local net.IP) bool {
	device, e := net.InterfaceByName(text(msg(iface, "interfaceName")))
	if e != nil {
		return false
	}
	addresses, e := device.Addrs()
	if e != nil {
		return false
	}
	for _, addr := range addresses {
		if n, ok := addr.(*net.IPNet); ok && n.IP.Equal(local) {
			return true
		}
	}
	return false
}
