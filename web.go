//go:build !darwin && !android

package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed index.html
var page string

func serve() string {
	home, e := os.UserHomeDir()
	if e != nil {
		panic(e)
	}
	initFolder(home)
	thumbDir = filepath.Join(home, "Library", "Caches", "local.frameport.camera", "Thumbnails")
	loadAppearance()
	loadConnections()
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
			body := settingsHTML(page)
			if followSystem.Load() {
				body = strings.Replace(body, `data-theme="light"`, `data-theme="light" data-auto="true"`, 1)
			} else if darkMode.Load() {
				body = strings.Replace(body, `data-theme="light"`, `data-theme="dark"`, 1)
			}
			io.WriteString(w, body)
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
			val = map[string]any{"error": err.Error(), "offline": errors.Is(err, errSessionLost)}
		}
		json.NewEncoder(w).Encode(val)
	})}
	go srv.Serve(ln)
	return "http://" + host + "/" + token
}
