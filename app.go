package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page string
var folder string
var cam *camera
var lock sync.Mutex
var version int

type radio struct {
	Message, Network, Key, Link string
	CanStart                    bool
}

var status radio
var radioLock sync.Mutex
var bluetooth = func(string) {}

func update(r radio) { radioLock.Lock(); status = r; radioLock.Unlock() }

func photo(n string) bool {
	switch strings.ToLower(filepath.Ext(n)) {
	case ".jpg", ".jpeg", ".heif", ".hif", ".heic", ".raf", ".dng", ".tif", ".tiff", ".png":
		return true
	}
	return false
}
func save(dir, name string, size uint32, write func(io.Writer) error) (string, error) {
	if !photo(name) || filepath.Base(name) != name || strings.HasPrefix(name, ".") || size == 0 || size > 1<<30 {
		return "", errors.New("unsupported photo or size")
	}
	if e := requireDir(dir); e != nil {
		return "", e
	}
	f, e := os.CreateTemp(dir, ".frameport-")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = write(f); e != nil {
		return "", e
	}
	info, e := f.Stat()
	if e != nil {
		return "", e
	}
	if info.Size() != int64(size) {
		return "", errors.New("incomplete photo")
	}
	if e = f.Sync(); e != nil {
		return "", e
	}
	if e = f.Close(); e != nil {
		return "", e
	}
	ext := filepath.Ext(name)
	for i := 0; i < 10000; i++ {
		target := name
		if i > 0 {
			target = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext)
		}
		dst := filepath.Join(dir, target)
		e = os.Link(f.Name(), dst)
		if e != nil && !os.IsExist(e) {
			e = copyNew(f.Name(), dst)
		}
		if !os.IsExist(e) {
			return target, e
		}
	}
	return "", errors.New("too many copies")
}

type request struct {
	Action, IP     string
	Index, Version int
}

func disconnect() {
	if cam != nil {
		if cam.applied && !cam.lost {
			cam.call(0x9051, words(0))
		}
		cam.call(0x1003, nil)
		cam.Close()
		cam = nil
	}
}
func action(q request) (any, error) {
	switch q.Action {
	case "radio":
		radioLock.Lock()
		defer radioLock.Unlock()
		return status, nil
	case "scan", "pair", "stop", "startwifi":
		bluetooth(q.Action)
		return true, nil
	case "usb":
		return true, exec.Command("/usr/bin/open", "-b", "com.apple.Image_Capture").Run()
	}
	lock.Lock()
	defer lock.Unlock()
	switch q.Action {
	case "destination":
		return folder, nil
	case "choose":
		bluetooth("choose")
		if e := remember(<-picked); e != nil {
			return nil, e
		}
		return folder, nil
	case "show":
		if e := requireDir(folder); e != nil {
			return nil, e
		}
		return true, exec.Command("/usr/bin/open", folder).Run()
	}
	switch q.Action {
	case "disconnect":
		disconnect()
		return true, nil
	case "connect":
		ip := net.ParseIP(q.IP)
		if ip.To4() == nil || !ip.IsPrivate() {
			return nil, errors.New("enter the camera’s private IPv4 address")
		}
		disconnect()
		conn, e := net.DialTimeout("tcp", ip.String()+":55740", 6*time.Second)
		if e != nil {
			return nil, errors.New("camera unavailable. Join the camera Wi-Fi, allow Local Network access and retry")
		}
		c := &camera{Conn: conn}
		if e = c.setup(); e != nil {
			conn.Close()
			return nil, e
		}
		cam = c
		version++
		return c.summary(), nil
	case "copyDiagnostics", "diagnostics", "scanGallery", "clearFilter":
		if cam == nil || version != q.Version {
			return nil, errors.New("reconnect to the camera")
		}
		if q.Action == "copyDiagnostics" {
			log := cam.summary()["details"].(string)
			cmd := exec.Command("/usr/bin/pbcopy")
			cmd.Stdin = strings.NewReader(log)
			cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
			return map[string]any{"ok": cmd.Run() == nil, "log": log}, nil
		}
		if q.Action == "diagnostics" {
			return cam.summary()["details"], nil
		}
		e := cam.scan(q.Action == "clearFilter")
		if e != nil {
			return nil, e
		}
		return cam.summary(), nil
	}
	if cam == nil || version != q.Version || q.Index < 0 || q.Index >= len(cam.ids) {
		return nil, errors.New("reconnect to the camera")
	}
	id := cam.ids[q.Index]
	switch q.Action {
	case "preview":
		name, _, e := cam.info(id)
		if e != nil {
			return nil, e
		}
		b, e := cam.query(0x100a, id)
		var reject rejected
		if e != nil && !errors.As(e, &reject) {
			return nil, e
		}
		return map[string]any{"name": name, "photo": photo(name), "image": base64.StdEncoding.EncodeToString(b)}, nil
	case "import":
		if e := cam.set(0xd226, 2); e != nil {
			return nil, e
		}
		defer func() { _ = cam.set(0xd226, 0) }()
		name, size, e := cam.info(id)
		if e != nil {
			return nil, e
		}
		return save(folder, name, size, func(w io.Writer) error { return cam.download(w, id, size) })
	}
	return nil, errors.New("unknown request")
}
func serve() string {
	home, e := os.UserHomeDir()
	if e != nil {
		panic(e)
	}
	initFolder(home)
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		panic(e)
	}
	token := rand.Text()
	host := ln.Addr().String()
	srv := http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src data:; frame-ancestors 'none'")
		if r.Host != host || r.URL.Path != "/"+token {
			http.NotFound(w, r)
			return
		}
		if r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, page)
			return
		}
		var q request
		if r.Method != "POST" || r.Header.Get("X-Frameport") != "1" || json.NewDecoder(io.LimitReader(r.Body, 2048)).Decode(&q) != nil {
			http.Error(w, "invalid", 400)
			return
		}
		val, err := action(q)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			val = map[string]string{"error": err.Error()}
		}
		json.NewEncoder(w).Encode(val)
	})}
	go srv.Serve(ln)
	return "http://" + host + "/" + token
}
