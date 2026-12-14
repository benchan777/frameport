package main

import (
	"context"
	"fmt"
	"github.com/ebitengine/purego"
	"net"
	"runtime"
	"strings"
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
					s.tcp = true
					s.window, s.rtt = u32(buf[36:]), u32(buf[44:])
					s.packets, s.rx, s.disorder = le.Uint64(buf[80:]), le.Uint64(buf[88:]), le.Uint64(buf[96:])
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
			s += fmt.Sprintf(" · receive window %d B · smoothed RTT %d ms · RX out of order %d B", u32(buf[36:]), u32(buf[44:]), le.Uint64(buf[96:]))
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
