package adb

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"
)

func queued(t *testing.T, c *Client, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		size := len(c.queue)
		c.mu.Unlock()
		if size == n {
			return
		}
		runtime.Gosched()
	}
	t.Fatal("工作未進入預期佇列")
}
func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal("等待工作逾時")
		var zero T
		return zero
	}
}

func TestSchedulerPreemptsOnlyBackground(t *testing.T) {
	c := New("fake", nil)
	started := make(chan bool)
	background := make(chan error, 1)
	go func() {
		background <- c.withSlot(WithPriority(context.Background(), Background), "one", func(ctx context.Context) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		})
	}()
	receive(t, started)
	if e := c.withSlot(WithPriority(context.Background(), Safety), "one", func(context.Context) error { return nil }); e != nil {
		t.Fatal(e)
	}
	if e := receive(t, background); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}

func TestVerifiedTransportsShareSlot(t *testing.T) {
	c := New("fake", nil)
	if err := c.BindPhysical("usb", "verified/boot"); err != nil {
		t.Fatal(err)
	}
	if err := c.BindPhysical("192.0.2.1:5555", "verified/boot"); err != nil {
		t.Fatal(err)
	}
	started, release := make(chan bool), make(chan bool)
	done := make(chan error, 2)
	go func() {
		done <- c.withSlot(context.Background(), "usb", func(context.Context) error { close(started); <-release; return nil })
	}()
	receive(t, started)
	ran := make(chan bool, 1)
	go func() {
		done <- c.withSlot(context.Background(), "192.0.2.1:5555", func(context.Context) error { ran <- true; return nil })
	}()
	queued(t, c, 1)
	select {
	case <-ran:
		t.Fatal("same physical device ran concurrently")
	default:
	}
	close(release)
	for range 2 {
		if err := receive(t, done); err != nil {
			t.Fatal(err)
		}
	}
	receive(t, ran)
}

func TestSchedulerGlobalLimitPriorityAndSerial(t *testing.T) {
	c := New("fake", nil)
	started := make(chan string, 8)
	release := make(chan struct{})
	done := make(chan error, 5)
	launch := func(serial string, priority Priority, block bool) {
		go func() {
			done <- c.withSlot(WithPriority(context.Background(), priority), serial, func(ctx context.Context) error {
				started <- serial
				if block {
					select {
					case <-release:
					case <-ctx.Done():
						t.Error("非背景工作不應被搶占")
					}
				}
				return nil
			})
		}()
	}
	launch("one", Monitoring, true)
	receive(t, started)
	launch("two", Monitoring, true)
	receive(t, started)
	launch("one", Background, false)
	queued(t, c, 1)
	launch("three", Monitoring, false)
	queued(t, c, 2)
	launch("four", Safety, false)
	queued(t, c, 3)
	c.mu.Lock()
	if len(c.active) != 2 || c.queue[0].serial != "four" || c.queue[1].serial != "three" {
		t.Error("上限或優先序錯誤")
	}
	c.mu.Unlock()
	select {
	case v := <-started:
		t.Fatalf("超出全域上限：%s", v)
	default:
	}
	close(release)
	for range 5 {
		if e := receive(t, done); e != nil {
			t.Fatal(e)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.active) != 0 || len(c.queue) != 0 {
		t.Fatal("工作未釋放")
	}
}

func TestSchedulerCancelledQueueNeverRuns(t *testing.T) {
	c := New("fake", nil)
	started, release := make(chan bool), make(chan bool)
	first := make(chan error, 1)
	go func() {
		first <- c.withSlot(context.Background(), "one", func(context.Context) error { close(started); <-release; return nil })
	}()
	receive(t, started)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- c.withSlot(ctx, "one", func(context.Context) error { t.Error("取消工作不可執行"); return nil })
	}()
	queued(t, c, 1)
	cancel()
	if e := receive(t, done); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	close(release)
	receive(t, first)
}

func TestSchedulerQueueBound(t *testing.T) {
	c := New("fake", nil)
	for range 128 {
		c.queue = append(c.queue, &job{})
	}
	if e := c.withSlot(context.Background(), "one", func(context.Context) error { t.Error("滿佇列不可執行"); return nil }); e == nil {
		t.Fatal("未拒絕滿佇列")
	}
}

func TestNameReadYieldsOnlyToSafety(t *testing.T) {
	c := New("fake", nil)
	started, release := make(chan bool), make(chan bool)
	name, monitor := make(chan error, 1), make(chan error, 1)
	go func() {
		name <- c.withSlot(WithNameRead(context.Background()), "one", func(ctx context.Context) error {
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
	go func() {
		monitor <- c.withSlot(WithPriority(context.Background(), Monitoring), "one", func(context.Context) error { return nil })
	}()
	queued(t, c, 1)
	select {
	case err := <-name:
		t.Fatal("一般監測不應取消名稱讀取", err)
	default:
	}
	if err := c.withSlot(WithPriority(context.Background(), Safety), "one", func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := receive(t, name); !errors.Is(err, context.Canceled) {
		t.Fatal("安全工作須能取消名稱讀取", err)
	}
	if err := receive(t, monitor); err != nil {
		t.Fatal(err)
	}
}
