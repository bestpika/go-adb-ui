package store

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func writerStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "中文 路徑 #data.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func waitWrites(t *testing.T, s *Store, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for len(s.writes) != n {
		if time.Now().After(deadline) {
			t.Fatalf("佇列=%d，預期=%d", len(s.writes), n)
		}
		runtime.Gosched()
	}
}

func holdWriter(t *testing.T, s *Store) func() {
	t.Helper()
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() { done <- s.write(context.Background(), func() error { close(started); <-release; return nil }) }()
	<-started
	var once sync.Once
	unblock := func() {
		once.Do(func() {
			close(release)
			if err := <-done; err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(unblock)
	return unblock
}

func TestWriterBoundAuditWaitAndCloseDrain(t *testing.T) {
	s := writerStore(t)
	release := holdWriter(t, s)
	ctx := context.Background()
	audit := make(chan error, 1)
	go func() {
		_, err := s.Audit(ctx, Event{Device: "d", Kind: "force-stop", Result: "prepared"})
		audit <- err
	}()
	waitWrites(t, s, 1)
	select {
	case err := <-audit:
		t.Fatalf("只入列就回傳：%v", err)
	default:
	}
	var committed atomic.Int32
	for i := 1; i < writerCapacity; i++ {
		s.writes <- writeRequest{ctx: ctx, done: make(chan error, 1), run: func() error { committed.Add(1); return nil }}
	}
	if err := s.Put(ctx, "test", "rejected", 1); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("滿佇列：%v", err)
	}
	// An independent read remains available while the writer is busy.
	if rows, err := s.Events(ctx, "", 10); err != nil || len(rows) != 0 {
		t.Fatalf("讀取阻塞／錯誤：%v", err)
	}
	closed := make(chan error, 1)
	go func() { closed <- s.Close() }()
	select {
	case <-closed:
		t.Fatal("尚有工作卻提早關閉")
	default:
	}
	release()
	if err := <-audit; err != nil {
		t.Fatal(err)
	}
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	if committed.Load() != writerCapacity-1 {
		t.Fatalf("遺失已接受工作：%d", committed.Load())
	}
	if err := s.Put(ctx, "x", "y", 1); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(s.path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	events, err := reopened.Events(ctx, "d", 10)
	if err != nil || len(events) != 1 || events[0].Result != "prepared" {
		t.Fatalf("稽核未提交：%v %v", events, err)
	}
}

func TestWriterCancellationAndReadOnly(t *testing.T) {
	s := writerStore(t)
	release := holdWriter(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- s.Put(ctx, "cancelled", "x", 1) }()
	waitWrites(t, s, 1)
	cancel()
	release()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var value int
	if err := s.Get(context.Background(), "cancelled", "x", &value); err == nil {
		t.Fatal("取消工作仍寫入")
	}
	if _, err := s.reader.Exec("INSERT INTO records VALUES('bad','bad','1')"); err == nil {
		t.Fatal("唯讀連線接受寫入")
	}
}

func TestSampleBatchAtomicAndNull(t *testing.T) {
	s := writerStore(t)
	ctx := context.Background()
	if err := s.write(ctx, func() error {
		_, err := s.db.Exec(`CREATE TRIGGER test_failure BEFORE INSERT ON samples WHEN NEW.package='reject' BEGIN SELECT RAISE(ABORT,'測試中止'); END`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	value := int64(123)
	good := Sample{Device: "d", Session: "s", Package: "ok", Started: at, Completed: at, Value: &value, Status: "valid"}
	bad := good
	bad.Package = "reject"
	if err := s.Samples(ctx, []Sample{good, bad}); err == nil {
		t.Fatal("故障批次未拒絕")
	}
	rows, err := s.History(ctx, "d", 0, "ok", at.Add(-time.Second), at.Add(time.Second), 10)
	if err != nil || len(rows) != 0 {
		t.Fatal("失敗批次部分提交", err)
	}
	null := good
	null.Value = nil
	null.Status = "timeout"
	if err = s.Samples(ctx, []Sample{good, null}); err != nil {
		t.Fatal(err)
	}
	rows, err = s.History(ctx, "d", 0, "ok", at.Add(-time.Second), at.Add(time.Second), 10)
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	var missing, valid int
	for _, r := range rows {
		if r.Value == nil {
			missing++
		} else if *r.Value == 123 {
			valid++
		}
	}
	if missing != 1 || valid != 1 {
		t.Fatal(rows)
	}
	if s.Samples(ctx, nil) == nil || s.Samples(ctx, make([]Sample, 101)) == nil {
		t.Fatal("未限制批次")
	}
}
