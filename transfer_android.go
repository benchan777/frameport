package main

/*
#include <netinet/in.h>
#include <linux/tcp.h>
#include <stddef.h>
#include <stdio.h>
#include <sys/socket.h>

// Query the camera fd only. These are receive-side reorder counts and
// local send retries. TCP_INFO cannot report retransmits at the camera.
static void tcp_snapshot(int fd, char *dst, size_t cap) {
 struct tcp_info t = {0};
 socklen_t n = sizeof(t);
 if (getsockopt(fd, IPPROTO_TCP, TCP_INFO, &t, &n) || n < offsetof(struct tcp_info,tcpi_total_retrans)+sizeof(t.tcpi_total_retrans)) return;
 int used = snprintf(dst,cap," · RTT %.1f ms · RX MSS %u B · local TX retrans %u",t.tcpi_rtt/1000.0,t.tcpi_rcv_mss,t.tcpi_total_retrans);
 if (used<0 || (size_t)used>=cap) return;
 if (n>=offsetof(struct tcp_info,tcpi_rcv_ooopack)+sizeof(t.tcpi_rcv_ooopack))
   snprintf(dst+used,cap-used," · RX out of order %u/%u segments",t.tcpi_rcv_ooopack,t.tcpi_segs_in);
}
*/
import "C"

import (
	"context"
	"net"
	"time"
)

func init() {
	socketDetail = func(fd uintptr) string {
		var buf [256]C.char
		C.tcp_snapshot(C.int(fd), &buf[0], C.size_t(len(buf)))
		return C.GoString(&buf[0])
	}
	radioSample = func(ctx context.Context, _ net.Conn) string {
		network := mobileNetwork.Load()
		if network == 0 {
			return "Camera network released"
		}
		r, err := dispatch(ctx, 1500*time.Millisecond, deviceCall{Op: "linkSample", Network: network})
		if err != nil || r.Text == "" {
			return "Android Wi-Fi sample unavailable"
		}
		return r.Text
	}
}
