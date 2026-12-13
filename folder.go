package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

var defaults, preference string
var picked = make(chan string, 1)

func initFolder(home string) {
	defaults = filepath.Join(home, "Pictures", "Frameport")
	preference = filepath.Join(home, "Library", "Application Support", "Frameport", "destination")
	folder = defaults
	if b, e := os.ReadFile(preference); e == nil && filepath.IsAbs(string(b)) {
		folder = string(b)
	}
}
func remember(path string) error {
	if path == "" {
		return nil
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("invalid folder")
	}
	if e := requireDir(path); e != nil {
		return e
	}
	dir := filepath.Dir(preference)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".destination-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.WriteString(path)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if e = os.Rename(f.Name(), preference); e != nil {
		return e
	}
	folder = path
	return nil
}
func requireDir(path string) error {
	if path == defaults {
		return os.MkdirAll(path, 0700)
	}
	s, e := os.Stat(path)
	if e != nil || !s.IsDir() {
		return fmt.Errorf("destination unavailable. Reconnect the drive or choose another folder")
	}
	return nil
}

// For filesystems without hard links, reserve a new filename exclusively.
func copyNew(src, dst string) error {
	in, e := os.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = io.Copy(out, in)
	if e == nil {
		e = out.Sync()
	}
	closeErr := out.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		os.Remove(dst)
	}
	return e
}
