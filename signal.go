package main

import (
	"net"
	"sync"
	"sync/atomic"
)

// Only the socket's local address and the expected camera network are
// needed. Sampling must not wait on the gallery or import command lock.
type signalTarget struct {
	route   int64
	version int
	local   net.IP
	ssid    string
}
type signalReading struct {
	DBM     int    `json:"dbm"`
	Details string `json:"details"`
}

var activeSignal atomic.Pointer[signalTarget]
var signalLock sync.Mutex
var sampleSignal func(*signalTarget) signalReading

func currentSignal(version int) *signalReading {
	s := activeSignal.Load()
	if s == nil || s.version != version || sampleSignal == nil || !signalLock.TryLock() {
		return nil
	}
	defer signalLock.Unlock()
	v := sampleSignal(s)
	if activeSignal.Load() != s || v.DBM >= 0 || v.DBM <= -127 {
		return nil
	}
	return &v
}
