package main

import (
	"errors"
	"net"
	"testing"
	"time"
)

// The first request on a revisited page in the 0.11 log was a bare GetThumb
// for 0x13ef. Even if a name survived cache eviction, re-read ObjectInfo.
func TestUncachedRevisit(t *testing.T) {
	client, peer := net.Pipe()
	defer client.Close()
	defer peer.Close()
	peer.SetDeadline(time.Now().Add(3 * time.Second))
	previous := cam
	defer func() { cam = previous }()
	const handle = 0x13ef
	cam = &camera{Conn: client, name: "X-E5", ids: []uint32{handle}}
	cam.propNames = map[uint32]string{handle: "A.RAF"}
	done := make(chan error, 1)
	go func() {
		defer peer.Close()
		for _, step := range []struct {
			op  uint16
			arg uint32
		}{
			{0x1008, handle}, {0x1008, handle}, {0x100a, handle}, {0x1015, 0xd212}, {0x1008, handle}, {0x100a, handle},
		} {
			req, e := frame(peer)
			if e != nil {
				done <- e
				return
			}
			if len(req) != 16 || u16(req[6:]) != step.op || u32(req[12:]) != step.arg {
				done <- errors.New("unexpected preview command or handle")
				return
			}
			var payload []byte
			switch step.op {
			case 0x1008:
				payload = append(make([]byte, 52), []byte("\x06A\x00.\x00R\x00A\x00F\x00\x00\x00")...)
			case 0x100a:
				payload = []byte{255, 216, 255, 217}
			default:
				payload = []byte{0, 0}
			}
			tx := u32(req[8:])
			if _, e = peer.Write(append(packet(2, step.op, tx, payload), packet(3, 0x2001, tx, nil)...)); e != nil {
				done <- e
				return
			}
		}
		done <- nil
	}()
	for _, cmd := range []string{"photoType", "preview", "keepAlive", "preview"} {
		data, e := action(request{Action: cmd, Version: version})
		if e != nil {
			t.Fatal(e)
		}
		if cmd == "photoType" && data != true {
			t.Fatal("range check missed RAF")
		}
		if cmd == "preview" && data.(map[string]any)["name"] != "A.RAF" {
			t.Fatal(data)
		}
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if _, e := action(request{Action: "keepAlive", Version: version}); !errors.Is(e, errSessionLost) {
		t.Fatalf("lost session not reported: %v", e)
	}
}
