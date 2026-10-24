package adb

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

type queuedReadRunner func(context.Context) error

func (r queuedReadRunner) Run(ctx context.Context, _ string, _ []string, _ io.Reader, _ int) ([]byte, error) {
	return nil, r(ctx)
}

func TestQueuedReadWaitDoesNotConsumeCommandTimeout(t *testing.T) {
	testReadWaitDoesNotConsumeCommandTimeout(t, WithQueuedRead)
}

func TestNameReadWaitDoesNotConsumeCommandTimeout(t *testing.T) {
	testReadWaitDoesNotConsumeCommandTimeout(t, WithNameRead)
}

func testReadWaitDoesNotConsumeCommandTimeout(t *testing.T, readContext func(context.Context) context.Context) {
	t.Helper()
	c := New("fake", queuedReadRunner(func(ctx context.Context) error {
		if remaining := time.Until(deadline(ctx)); remaining < 30*time.Millisecond {
			t.Error("指令期限已被排隊耗用", remaining)
		}
		return nil
	}))
	started, release := make(chan bool), make(chan bool)
	done := make(chan error, 1)
	go func() {
		done <- c.withSlot(context.Background(), "one", func(context.Context) error { close(started); <-release; return nil })
	}()
	receive(t, started)
	ctx, cancel := context.WithTimeout(readContext(context.Background()), 3*time.Second)
	defer cancel()
	read := make(chan error, 1)
	go func() { _, e := c.Run(ctx, "one", []string{"readonly"}, nil, 100, 100*time.Millisecond); read <- e }()
	queued(t, c, 1)
	<-time.After(150 * time.Millisecond)
	close(release)
	if e := receive(t, done); e != nil {
		t.Fatal(e)
	}
	if e := receive(t, read); e != nil {
		t.Fatal(e)
	}
}

func deadline(ctx context.Context) time.Time { d, _ := ctx.Deadline(); return d }

func TestQueuedReadIsNotPreemptedAndSafetyRunsNext(t *testing.T) {
	for _, firstIsTrace := range []bool{false, true} {
		c := New("fake", nil)
		ctx, cancel := context.WithTimeout(WithQueuedRead(context.Background()), 3*time.Second)
		defer cancel()
		started, release := make(chan bool), make(chan bool)
		done := make(chan error, 3)
		first, second := context.Background(), ctx
		if firstIsTrace {
			first, second = ctx, context.Background()
		}
		go func() {
			done <- c.withSlot(first, "one", func(ctx context.Context) error {
				close(started)
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			})
		}()
		receive(t, started)
		order := make(chan string, 2)
		go func() {
			done <- c.withSlot(second, "one", func(context.Context) error { order <- "monitor-or-trace"; return nil })
		}()
		queued(t, c, 1)
		go func() {
			done <- c.withSlot(WithPriority(context.Background(), Safety), "one", func(context.Context) error { order <- "safety"; return nil })
		}()
		queued(t, c, 2)
		close(release)
		for range 3 {
			if e := receive(t, done); e != nil {
				t.Fatal("監測與追蹤不可互相取消", e)
			}
		}
		if receive(t, order) != "safety" {
			t.Fatal("復原必須先執行")
		}
	}
}

func TestQueuedReadHasBoundedQueueAndExecutionErrors(t *testing.T) {
	testReadHasBoundedQueueAndExecutionErrors(t, WithQueuedRead)
}

func TestNameReadHasBoundedQueueAndExecutionErrors(t *testing.T) {
	testReadHasBoundedQueueAndExecutionErrors(t, WithNameRead)
}

func testReadHasBoundedQueueAndExecutionErrors(t *testing.T, readContext func(context.Context) context.Context) {
	t.Helper()
	c := New("fake", queuedReadRunner(func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }))
	if _, err := c.Run(readContext(context.Background()), "one", nil, nil, 100, time.Millisecond); err == nil {
		t.Fatal("必須有整輪期限")
	}
	ctx, cancel := context.WithTimeout(readContext(context.Background()), time.Second)
	defer cancel()
	_, err := c.Run(ctx, "one", nil, nil, 100, time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "執行 ADB") {
		t.Fatal(err)
	}
	ctx2, cancel2 := context.WithCancel(ctx)
	cancel2()
	_, err = c.Run(ctx2, "one", nil, nil, 100, time.Second)
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "等待 ADB") {
		t.Fatal(err)
	}
}
