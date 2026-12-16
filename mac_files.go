//go:build darwin || mactest

package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
)

var filePanel sync.Mutex
var backupPath = make(chan string, 1)
var lastGallery, lastPhoto string // protected by lock, like cam

func init() {
	desktopAction = macAction
	archiveDiagnostics = func(c *camera) {
		lastGallery = macGalleryDetails(c)
		if c.lastTransfer != "" {
			lastPhoto = c.lastTransfer
		}
	}
}

func macGalleryDetails(c *camera) string {
	details, _ := c.summary()["details"].(string)
	if details != "" && c.raw.Status != "" {
		details += "\n" + c.raw.Status
	}
	return details
}

func macAction(q request) (any, error) {
	switch q.Action {
	case "macGallery", "macPhoto":
		if diagnosticsOff.Load() {
			return "", nil
		}
		lock.Lock()
		defer lock.Unlock()
		if q.Action == "macPhoto" {
			if cam != nil && cam.lastTransfer != "" {
				return cam.lastTransfer, nil
			}
			return lastPhoto, nil
		}
		if cam != nil {
			return macGalleryDetails(cam), nil
		}
		return lastGallery, nil
	case "macImport", "macExport":
		if !filePanel.TryLock() {
			return nil, errors.New("finish the open file dialog first")
		}
		defer filePanel.Unlock()
		if configActive() {
			return nil, errors.New("finish the camera transfer first")
		}
		if q.Action == "macExport" && !backupID.MatchString(q.ID) {
			return nil, errors.New("invalid backup ID")
		}
		// AppKit runs a nested event loop. Don't hold the camera lock through it.
		bluetooth(q.Action)
		path := <-backupPath
		if path == "" {
			return "", nil
		}
		lock.Lock()
		defer lock.Unlock()
		if configActive() {
			return nil, errors.New("finish the camera transfer first")
		}
		if q.Action == "macImport" {
			return importMacBackup(path)
		}
		return exportMacBackup(q.ID, path)
	}
	return nil, errors.New("unknown Mac action")
}

func importMacBackup(path string) (string, error) {
	const limit = 6 << 20
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return "", errors.New("cannot read this backup file")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(raw) > limit {
		return "", errors.New("cannot read this backup file")
	}
	b, err := decodeBackup(raw, "")
	if err != nil {
		return "", err
	}
	if _, err = backupName(b.Name); err != nil {
		return "", err
	}
	if _, err = os.Lstat(filepath.Join(settingsDir(), b.ID+".fpbackup")); !os.IsNotExist(err) {
		return "", errors.New("a backup with this ID already exists or cannot be accessed")
	}
	if err = storeBackup(b); err != nil {
		return "", err
	}
	return "Backup imported.", nil
}

func exportMacBackup(id, path string) (string, error) {
	if _, err := loadBackup(id); err != nil {
		return "", err
	}
	err := copyNew(filepath.Join(settingsDir(), id+".fpbackup"), path)
	if os.IsExist(err) {
		return "", errors.New("choose a new filename to keep the existing file")
	}
	if err != nil {
		return "", err
	}
	return "Backup exported.", nil
}
