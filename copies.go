package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Index only travels to the Android storage worker. Legacy lines contain just
// a camera identity, so require a matching original leaf and metadata size.
type savedCopy struct {
	Key   string
	Root  string
	Name  string
	Size  uint32
	Day   string `json:",omitempty"`
	Index int
}

func folderKey(dir string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(filepath.Clean(dir))))
}
func validLeaf(s string) bool { return photo(s) && filepath.Base(s) == s && s[0] != '.' }
func (c *camera) loadHistory() {
	if c.importHistory != nil {
		return
	}
	c.importHistory = map[string][]savedCopy{}
	f, err := os.Open(c.historyPath())
	if err != nil {
		return
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		var entry savedCopy
		if len(lines.Bytes()) == 64 && lines.Bytes()[0] != '{' {
			entry.Key = lines.Text()
		} else if json.Unmarshal(lines.Bytes(), &entry) != nil || len(entry.Key) != 64 || entry.Root == "" || !validLeaf(entry.Name) || entry.Size == 0 {
			continue
		}
		c.importHistory[entry.Key] = append(c.importHistory[entry.Key], entry)
	}
}
func (c *camera) imported(key string) bool { c.loadHistory(); return len(c.importHistory[key]) > 0 }
func (c *camera) recordCopy(key, name string, size uint32, root string) bool {
	path := c.historyPath()
	if len(key) != 64 || path == "" || root == "" || !validLeaf(name) || size == 0 {
		return false
	}
	c.loadHistory()
	entry := savedCopy{Key: key, Root: root, Name: name, Size: size}
	for _, old := range c.importHistory[key] {
		if old == entry {
			return true
		}
	}
	if os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return false
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if e != nil {
		return false
	}
	e = json.NewEncoder(f).Encode(entry)
	if f.Close() != nil || e != nil {
		return false
	}
	c.importHistory[key] = append(c.importHistory[key], entry)
	return true
}

var verifyMobile func([]savedCopy) (map[int]string, error)

// Only snapshot known camera metadata. Never fetch a thumbnail or wait on
// the destination provider while holding the camera lock.
func copySnapshot(q request) (string, []savedCopy, error) {
	lock.Lock()
	defer lock.Unlock()
	if cam == nil || version != q.Version {
		return "", nil, errors.New("Gallery closed")
	}
	cam.loadHistory()
	var items []savedCopy
	for _, i := range q.Indices {
		if i < 0 || i >= len(cam.ids) {
			return "", nil, errors.New("Gallery changed")
		}
		m := cam.library[cam.ids[i]]
		for _, entry := range cam.importHistory[m.key] {
			if entry.Root == "" {
				entry.Name = m.Name
				entry.Size = m.size
			}
			if !validLeaf(entry.Name) || entry.Size == 0 {
				continue
			}
			entry.Index = i
			entry.Day = m.Day
			entry.Key = ""
			items = append(items, entry)
		}
	}
	return folder, items, nil
}

func localCopies(q request) (map[int]string, error) {
	dir, items, err := copySnapshot(q)
	if err != nil {
		return nil, err
	}
	matches := map[int]string{}
	if len(items) == 0 {
		return matches, nil
	}
	if verifyMobile != nil {
		return verifyMobile(items)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return matches, nil
	}
	defer root.Close()
	key := folderKey(dir)
	for _, e := range items {
		if e.Root != "" && e.Root != key {
			continue
		}
		paths := []string{e.Name}
		if _, err := time.Parse("2006-01-02", e.Day); err == nil {
			paths = append(paths, filepath.Join(e.Day[:4], e.Day, e.Name))
		}
		for _, path := range paths {
			if f, err := root.Lstat(path); err == nil && f.Mode().IsRegular() && f.Size() == int64(e.Size) {
				matches[e.Index] = filepath.Join(dir, path)
				break
			}
		}
	}
	return matches, nil
}
