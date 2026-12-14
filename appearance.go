package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

var darkMode, followSystem atomic.Bool
var themeLock sync.Mutex
var applyAppAppearance = func() {}

func appearancePath() string { return filepath.Join(filepath.Dir(preference), "appearance") }
func loadAppearance() {
	data, _ := os.ReadFile(appearancePath())
	followSystem.Store(string(data) == "auto")
	darkMode.Store(string(data) == "dark")
}
func changeAppearance(theme string) error {
	if theme != "light" && theme != "dark" && theme != "auto" {
		return errors.New("unknown appearance")
	}
	themeLock.Lock()
	defer themeLock.Unlock()
	if err := writePreference(appearancePath(), theme); err != nil {
		return err
	}
	followSystem.Store(theme == "auto")
	darkMode.Store(theme == "dark")
	bluetooth("appearance")
	return nil
}
func writePreference(path, value string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".appearance-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(value)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}

	return nil
}
