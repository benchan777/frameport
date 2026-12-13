package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

var darkMode atomic.Bool
var themeLock sync.Mutex
var applyAppAppearance = func() {}

func appearancePath() string { return filepath.Join(filepath.Dir(preference), "appearance") }
func loadAppearance() {
	data, _ := os.ReadFile(appearancePath())
	darkMode.Store(string(data) == "dark")
}
func changeAppearance(theme string) error {
	if theme != "light" && theme != "dark" {
		return errors.New("unknown appearance")
	}
	themeLock.Lock()
	defer themeLock.Unlock()
	dir := filepath.Dir(preference)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".appearance-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(theme)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), appearancePath()); err != nil {
		return err
	}
	darkMode.Store(theme == "dark")
	bluetooth("appearance")
	return nil
}
