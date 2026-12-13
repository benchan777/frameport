package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeCopy(t *testing.T) {
	d := t.TempDir()
	copyPhoto := func(w io.Writer) error { _, e := io.WriteString(w, "abc"); return e }
	for _, v := range []string{"A.JPG", "A (1).JPG"} {
		got, e := save(d, "A.JPG", 3, copyPhoto)
		if got != v || e != nil {
			t.Fatal(got, e)
		}
	}
	if _, e := save(d, "B.JPG", 4, copyPhoto); e == nil {
		t.Fatal("short write")
	}
	if _, e := save(d, "B.JPG", 4, func(w io.Writer) error { copyPhoto(w); return io.ErrUnexpectedEOF }); !errors.Is(e, io.ErrUnexpectedEOF) {
		t.Fatal(e)
	}
	for _, v := range []string{"../A.JPG", "A.app", "/tmp/a.jpg", ".hidden.jpg"} {
		if _, e := save(d, v, 3, copyPhoto); e == nil {
			t.Fatal(v)
		}
	}
	files, _ := os.ReadDir(d)
	if len(files) != 2 {
		t.Fatal(files)
	}
	b, _ := os.ReadFile(filepath.Join(d, "A.JPG"))
	if string(b) != "abc" {
		t.Fatal("bad data")
	}
}
func TestBadFrames(t *testing.T) {
	for _, b := range [][]byte{words(11), words(1 << 30), words(12, 0), {0}} {
		if _, e := frame(bytes.NewReader(b)); e == nil {
			t.Fatal("bad frame accepted")
		}
	}
	if !strings.EqualFold(wide([]byte{65, 0, 66, 0, 0, 0, 67, 0}), "AB") {
		t.Fatal("wrong encoding")
	}
}
func TestFolder(t *testing.T) {
	home := t.TempDir()
	initFolder(home)
	path := filepath.Join(home, "Photo library")
	os.Mkdir(path, 0700)
	if e := remember(path); e != nil {
		t.Fatal(e)
	}
	initFolder(home)
	if folder != path {
		t.Fatal(folder)
	}
	if e := remember(""); e != nil || folder != path {
		t.Fatal("cancel changed folder")
	}
	src := filepath.Join(home, "photo.jpg")
	os.WriteFile(src, []byte("photo"), 0600)
	target := filepath.Join(path, "photo.jpg")
	if e := copyNew(src, target); e != nil {
		t.Fatal(e)
	}
	if e := copyNew(src, target); !os.IsExist(e) {
		t.Fatal(e)
	}
	os.Rename(path, path+"-offline")
	if requireDir(folder) == nil {
		t.Fatal("missing destination silently recreated")
	}
}
