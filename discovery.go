//go:build darwin || mactest

package main

import (
	"context"
	"time"
)

// Keep a scan result on the worker thread that owns its native objects.
// Only the normal, authorized join can submit work to that thread.
type discovery[T any] struct {
	name    string
	started time.Time
	ctx     context.Context
	cancel  context.CancelFunc
	job     chan func(T)
	done    chan struct{}
}

func newDiscovery[T any](name string) *discovery[T] {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	return &discovery[T]{name: name, started: time.Now(), ctx: ctx, cancel: cancel, job: make(chan func(T)), done: make(chan struct{})}
}
func (d *discovery[T]) serve(value T) {
	select {
	case run := <-d.job:
		run(value)
	case <-d.ctx.Done():
	}
}
func (d *discovery[T]) use(ctx context.Context, name string, run func(T)) bool {
	defer d.cancel()
	if d.name != name || d.ctx.Err() != nil || ctx.Err() != nil {
		return false
	}
	select {
	case <-ctx.Done():
		return false
	case <-d.ctx.Done():
		return false
	case <-d.done:
		return false
	case d.job <- run:
		// Once accepted, hold the join lock until any blocking native
		// operation finishes, including when the user presses Stop.
		<-d.done
		return true
	}
}
