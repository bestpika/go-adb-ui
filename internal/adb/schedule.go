package adb

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Only read-only background work may be preempted. A sent side effect must
// retain its slot until the runner exits, even when cancellation is requested.
type Priority int

const (
	Safety Priority = iota
	Monitoring
	Background
)

type priorityKey struct{}
type queuedReadKey struct{}
type nameReadKey struct{}

// WithNameRead keeps a bounded APK read from being repeatedly cancelled by
// ordinary polling. Safety work still preempts it; commands retain one slot.
// Queueing uses the caller's overall deadline, not the command execution limit.
func WithNameRead(ctx context.Context) context.Context {
	ctx = context.WithValue(WithPriority(ctx, Background), nameReadKey{}, true)
	return context.WithValue(ctx, queuedReadKey{}, true)
}

// WithQueuedRead separates queue time from command time for bounded, read-only
// polling. The caller must still provide an overall deadline for the batch.
func WithQueuedRead(ctx context.Context) context.Context {
	return context.WithValue(WithPriority(ctx, Monitoring), queuedReadKey{}, true)
}

// BindPhysical is called only after a verified device/boot identity. A stale
// binding can serialize extra work, but never authorizes a command or session.
func (c *Client) BindPhysical(serial, identity string) error {
	if serial == "" || identity == "" || len(serial) > 4096 || len(identity) > 256 || strings.ContainsAny(serial+identity, "\x00\r\n") {
		return fmt.Errorf("實體裝置關聯無效")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.physical == nil {
		c.physical = map[string]string{}
	}
	c.physical[serial] = identity
	c.dispatch()
	return nil
}
func (c *Client) samePhysical(a, b string) bool {
	return a != "" && (a == b || c.physical[a] != "" && c.physical[a] == c.physical[b])
}

func WithPriority(ctx context.Context, priority Priority) context.Context {
	return context.WithValue(ctx, priorityKey{}, priority)
}

type job struct {
	serial   string
	priority Priority
	ctx      context.Context
	cancel   context.CancelFunc
	ready    chan struct{}
	granted  bool
}

func (c *Client) withSlot(parent context.Context, serial string, run func(context.Context) error) error {
	if len(serial) > 4096 || strings.ContainsAny(serial, "\x00\r\n") || strings.HasPrefix(serial, "-") {
		return fmt.Errorf("裝置序號無效")
	}
	if e := parent.Err(); e != nil {
		return e
	}
	priority, ok := parent.Value(priorityKey{}).(Priority)
	if !ok {
		priority = Monitoring
	}
	if priority < Safety || priority > Background {
		return fmt.Errorf("排程優先權無效")
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	j := &job{serial: serial, priority: priority, ctx: ctx, cancel: cancel, ready: make(chan struct{})}
	c.mu.Lock()
	if len(c.queue) >= 128 {
		c.mu.Unlock()
		return fmt.Errorf("ADB 工作佇列已滿，本輪工作已略過")
	}
	c.queue = append(c.queue, j)
	slices.SortStableFunc(c.queue, func(a, b *job) int { return int(a.priority - b.priority) })
	c.dispatch()
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.queue = slices.DeleteFunc(c.queue, func(v *job) bool { return v == j })
		c.active = slices.DeleteFunc(c.active, func(v *job) bool { return v == j })
		c.dispatch()
		c.mu.Unlock()
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-j.ready:
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	err := run(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// Caller holds mu. Never release an active slot before its runner returns.
func (c *Client) dispatch() {
	for _, waiting := range c.queue {
		if waiting.ctx.Err() != nil {
			continue
		}
		blocked := len(c.active) >= 2
		for _, running := range c.active {
			if c.samePhysical(waiting.serial, running.serial) {
				blocked = true
			}
		}
		if !blocked {
			waiting.granted = true
			c.active = append(c.active, waiting)
			close(waiting.ready)
			continue
		}
		for _, running := range c.active {
			if running.priority == Background && waiting.priority < Background &&
				(waiting.priority == Safety || running.ctx.Value(nameReadKey{}) != true) &&
				(c.samePhysical(waiting.serial, running.serial) || len(c.active) >= 2) {
				running.cancel()
			}
		}
	}
	c.queue = slices.DeleteFunc(c.queue, func(v *job) bool { return v.granted })
}
