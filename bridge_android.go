package main

/*
#cgo LDFLAGS: -landroid
#include <android/multinetwork.h>
#include <stdlib.h>
*/
import "C"
import (
	"net"
	"syscall"
	"time"
	"unsafe"
)

func main() {}
func init() {
	dialCamera = func(network, address string, timeout time.Duration) (net.Conn, error) {
		n := mobileNetwork.Load()
		d := net.Dialer{Timeout: timeout}
		if n != 0 {
			d.Control = func(_, _ string, c syscall.RawConn) error {
				var failure error
				err := c.Control(func(fd uintptr) {
					if v, e := C.android_setsocknetwork(C.net_handle_t(n), C.int(fd)); v != 0 {
						failure = e
					}
				})
				if err != nil {
					return err
				}
				return failure
			}
		}
		return d.Dial("tcp4", address)
	}
}

//export frameport
func frameport(op C.int, buf unsafe.Pointer, size C.int, out *C.int) unsafe.Pointer {
	b := mobileRPC(int(op), C.GoBytes(buf, size))
	*out = C.int(len(b))
	return C.CBytes(b)
}
