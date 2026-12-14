package main

import (
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

var errStopped = errors.New("import stopped")
var currentPhoto atomic.Pointer[photoJob]

// The camera mutex stays with the import. A second RPC can stop precisely
// one photo, even while its original metadata or payload read is blocked.
type photoJob struct {
	version, index, token int
	link                  net.Conn
	stopped               atomic.Bool
	mu                    sync.Mutex
	sealed                bool
	timer                 *time.Timer
	closed                bool
}

func stopPhoto(q request) string {
	j := currentPhoto.Load()
	if j == nil || j.version != q.Version || j.index != q.Index || j.token != q.Token {
		return "pending"
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.sealed {
		return "saving"
	}
	if !j.stopped.Swap(true) {
		// A partial PTP frame cannot be skipped. Allow a short time for its
		// reply and cleanup, then interrupt this socket to unblock the reader.
		j.timer = time.AfterFunc(750*time.Millisecond, func() {
			j.mu.Lock()
			defer j.mu.Unlock()
			if !j.sealed {
				j.closed = true
				_ = j.link.Close()
			}
		})
	}
	return "stopping"
}

// This is the commit boundary. Once a verified file is handed to its
// destination, finish publishing it and skip the remainder of the batch.
func (j *photoJob) seal() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.sealed = true
	if j.timer != nil {
		j.timer.Stop()
	}
	return !j.stopped.Load()
}
