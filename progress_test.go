package main

import (
	"bytes"
	"io"
	"path/filepath"
	"testing"
)

func TestProgressPackets(t *testing.T) {
	m := &importMeter{version: 1, index: 2, token: 99, total: 14}
	activeImport.Store(m)
	defer activeImport.Store(nil)
	q := request{Version: 1, Index: 2, Token: 99}
	for _, wrong := range []request{{Version: 2, Index: 2, Token: 99}, {Version: 1, Index: 3, Token: 99}, {Version: 1, Index: 2, Token: 98}} {
		if progressSnapshot(wrong) != false {
			t.Fatal("stale progress")
		}
	}
	for _, p := range [][]byte{packet(3, 0x2001, 10, nil), packet(2, 0x100a, 10, words(1)), packet(2, 0x101b, 11, words(2))} {
		if _, e := readPacket(bytes.NewReader(p), m, 10, 6, 8); e != nil || m.received.Load() != 0 {
			t.Fatal(e, m.received.Load())
		}
	}
	b := packet(2, 0x101b, 10, words(1, 2))
	for _, n := range []int{12, 16, 14, 20} {
		_, e := readPacket(bytes.NewReader(b[:n]), m, 10, 6, 8)
		if n < 20 && e == nil || n == 20 && e != nil {
			t.Fatal(n, e)
		}
		want := uint32(10)
		if n == 12 {
			want = 0
		}
		if n == 20 {
			want = 14
		}
		if progressSnapshot(q).(map[string]any)["received"] != want {
			t.Fatal(n, m.received.Load())
		}
	}
}

type halfwayCheck struct {
	m *importMeter
	t *testing.T
}

func (r halfwayCheck) Read(p []byte) (int, error) {
	if r.m.received.Load() != 4 {
		r.t.Fatal("meter did not advance mid-frame")
	}
	return copy(p, words(2)), io.EOF
}
func TestLiveCounter(t *testing.T) {
	m := &importMeter{total: 8}
	b := packet(2, 0x101b, 10, words(1, 2))
	r := io.MultiReader(bytes.NewReader(b[:16]), halfwayCheck{m, t})
	v, e := readPacket(r, m, 10, 0, 8)
	if e != nil || !bytes.Equal(v, b) || m.received.Load() != 8 {
		t.Fatal(e)
	}
}
func TestAppearancePreference(t *testing.T) {
	defer followSystem.Store(followSystem.Load())
	old, initial, action := preference, darkMode.Load(), bluetooth
	defer func() { preference = old; darkMode.Store(initial); bluetooth = action }()
	preference = filepath.Join(t.TempDir(), "settings", "destination")
	bluetooth = func(s string) {
		if s != "appearance" {
			t.Fatal(s)
		}
	}
	loadAppearance()
	if darkMode.Load() {
		t.Fatal("first launch")
	}
	for _, theme := range []string{"dark", "auto", "light"} {
		if err := changeAppearance(theme); err != nil {
			t.Fatal(err)
		}
		if changeAppearance("invalid") == nil {
			t.Fatal("unknown accepted")
		}
		darkMode.Store(theme != "dark")
		loadAppearance()
		if darkMode.Load() != (theme == "dark") || followSystem.Load() != (theme == "auto") {
			t.Fatal(theme)
		}
	}
}
