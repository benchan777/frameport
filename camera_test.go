package main

import (
	"bytes"
	"net"
	"os"
	"testing"
)

func TestGallery(t *testing.T) {
	host := os.Getenv("TEST_CAMERA")
	if host == "" {
		t.Skip("set TEST_CAMERA to the simulator address")
	}
	conn, e := net.Dial("tcp", host)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	c := &camera{Conn: conn}
	if e = c.setup(); e != nil {
		t.Fatal(e)
	}
	t.Log(c.name, len(c.ids))
	if len(c.ids) == 0 {
		t.Fatal("empty")
	}
	for _, id := range c.ids {
		name, _, e := c.info(id)
		if e != nil {
			t.Fatal(e)
		}
		t.Log(name)
		thumb, e := c.call(0x100a, nil, id)
		if e != nil {
			t.Fatal(e)
		}
		t.Log("preview", len(thumb))
		if name != "DSCF0001.JPG" {
			continue
		}
		if e = c.set(0xd226, 2); e != nil {
			t.Fatal(e)
		}
		_, size, e := c.info(id)
		if e != nil {
			t.Fatal(e)
		}
		var dst bytes.Buffer
		if e = c.download(&dst, id, size); e != nil {
			t.Fatal(e)
		}
		original, e := os.ReadFile(os.Getenv("TEST_PHOTO"))
		if e != nil || !bytes.Equal(original, dst.Bytes()) {
			t.Fatal("copy mismatch", size, len(original), e)
		}
		t.Log("verified", size)
		return
	}
	t.Fatal("missing test photo")
}
