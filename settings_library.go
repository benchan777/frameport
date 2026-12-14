package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

type backupEntry struct {
	ID, Name, Firmware, Model string
	Date                      time.Time
	Size                      int
	Unverified                string `json:",omitempty"`
}
type savedSettings struct {
	backupEntry
	Data     []byte
	Digest   string
	FileInfo []byte `json:",omitempty"`
}

var backupID = regexp.MustCompile(`^[a-zA-Z0-9_-]{26}$`)

func settingsDir() string { return filepath.Join(filepath.Dir(preference), "Camera Backups") }
func (b savedSettings) digest() string {
	b.Digest = ""
	raw, _ := json.Marshal(b)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
func backupName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) == 0 || len([]rune(s)) > 64 || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", errors.New("choose a backup name of 1–64 characters")
	}
	return s, nil
}
func loadBackup(id string) (savedSettings, error) {
	var b savedSettings
	bad := errors.New("backup missing, damaged or incompatible")
	if !backupID.MatchString(id) {
		return b, bad
	}
	path := filepath.Join(settingsDir(), id+".fpbackup")
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 6<<20 {
		return b, bad
	}
	f, e := os.Open(path)
	if e != nil {
		return b, bad
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, 6<<20))
	if e != nil {
		return b, bad
	}
	return decodeBackup(raw, id)
}

// An imported file may have been renamed by a document provider.
// Validate the ID inside the backup metadata before using it as a filename.
func decodeBackup(raw []byte, id string) (savedSettings, error) {
	var b savedSettings
	if json.Unmarshal(raw, &b) != nil || !backupID.MatchString(b.ID) || (id != "" && b.ID != id) || b.Model != "X-E5" || len(b.Data) < 1 || len(b.Data) > maxSettings || b.Size != len(b.Data) || (len(b.FileInfo) != 0 && b.Unverified == "") || b.Digest != b.digest() {
		return savedSettings{}, errors.New("backup missing, damaged or incompatible")
	}
	return b, nil
}
func storeBackup(b savedSettings) error {
	if !backupID.MatchString(b.ID) || b.Size == 0 || b.Size > maxSettings || b.Size != len(b.Data) {
		return errors.New("invalid backup")
	}
	dir := settingsDir()
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	b.Digest = b.digest()
	raw, e := json.Marshal(b)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".pending-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(raw); e == nil {
		e = f.Sync()
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	if e = os.Rename(f.Name(), filepath.Join(dir, b.ID+".fpbackup")); e != nil {
		return e
	}
	check, e := loadBackup(b.ID)
	if e != nil || check.Digest != b.Digest {
		return errors.New("could not verify the saved backup")
	}
	return nil
}
func saveSettings(name, firmware string, data []byte) error {
	return saveSettingsCopy(name, firmware, data, nil)
}
func saveSettingsCopy(name, firmware string, data []byte, issue *backupInfoError) error {
	b := savedSettings{backupEntry: backupEntry{ID: rand.Text(), Name: name, Model: "X-E5", Firmware: firmware, Date: time.Now().UTC(), Size: len(data)}, Data: data}
	if issue != nil {
		b.Unverified = issue.reason
		b.FileInfo = issue.header
	}
	return storeBackup(b)
}

// Recheck only checksum-valid copies retained by 0.23 with their C922
// header. loadBackup verifies the original digest first. Derive this view
// without editing the file or changing the metadata covered by its digest.
type backupSummary struct {
	backupEntry
	Reverified bool
}

func (b savedSettings) summary() backupSummary {
	item := backupSummary{backupEntry: b.backupEntry}
	if b.Unverified != "" && len(b.FileInfo) >= 44 && hasZlibHeader(b.Data) &&
		checkBackupInfo(b.FileInfo, b.Data, false, func(string) {}) == nil {
		item.Unverified = ""
		item.Reverified = true
	}
	return item
}

type backupLibrary struct {
	Items      []backupSummary
	Unreadable int
}

func listBackups() (backupLibrary, error) {
	result := backupLibrary{Items: []backupSummary{}}
	files, e := os.ReadDir(settingsDir())
	if e != nil && !os.IsNotExist(e) {
		return result, e
	}
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".fpbackup")
		if !ok {
			continue
		}
		b, err := loadBackup(id)
		if err != nil {
			result.Unreadable++
			continue
		}
		result.Items = append(result.Items, b.summary())
	}
	sort.Slice(result.Items, func(i, j int) bool { return result.Items[i].Date.After(result.Items[j].Date) })
	return result, nil
}
