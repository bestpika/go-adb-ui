package app

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

func awaitClosing(t *testing.T, a *Application, phase string) Snapshot {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case s := <-a.Updates:
			if s.Closing != nil && s.Closing.Phase == phase {
				return s
			}
		case <-deadline:
			t.Fatalf("未收到關閉狀態 %s", phase)
		}
	}
}

func TestCloseFourDevicesShareOneAbsoluteDeadline(t *testing.T) {
	for _, timedOut := range []bool{false, true} {
		t.Run(fmtCloseCase(timedOut), func(t *testing.T) {
			a, err := Open(t.TempDir(), true)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			deadline := time.Now().Add(40 * time.Millisecond)
			a.mu.Lock()
			a.closing = &ClosingState{Phase: "restoring", Deadline: deadline}
			for _, serial := range []string{"one", "two", "three", "four"} {
				a.closeTargets = append(a.closeTargets, &device.Android{Serial: serial})
			}
			a.mu.Unlock()
			calls, refreshes := 0, 0
			var first context.Context
			a.finishCloseWith(func(ctx context.Context, target *device.Android) error {
				calls++
				got, ok := ctx.Deadline()
				if !ok || !got.Equal(deadline) {
					t.Fatal("每台重設截止時間")
				}
				if first == nil {
					first = ctx
				} else if first != ctx {
					t.Fatal("不同裝置未共用 context")
				}
				if timedOut && calls == 1 {
					<-ctx.Done()
				}
				if timedOut && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
					t.Fatal("逾期後繼續取得新時間預算")
				}
				if calls == 1 {
					return errors.New("首台復原失敗")
				}
				return ctx.Err()
			}, func(ctx context.Context) error {
				refreshes++
				if first != ctx {
					t.Fatal("最後對帳取得額外時間")
				}
				return ctx.Err()
			})
			if calls != 4 || refreshes != 1 {
				t.Fatalf("未核對所有目標：%d/%d", calls, refreshes)
			}
			a.mu.Lock()
			phase := a.closing.Phase
			a.mu.Unlock()
			if phase != "blocked" {
				t.Fatal("後續成功掩蓋首台失敗")
			}
		})
	}
}

func fmtCloseCase(timedOut bool) string {
	if timedOut {
		return "shared-timeout"
	}
	return "first-fails-others-continue"
}

type closeQueryRunner struct{ started chan struct{} }

func (r closeQueryRunner) Run(ctx context.Context, _ string, _ []string, _ io.Reader, _ int) ([]byte, error) {
	close(r.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestCloseCancelsInFlightOrdinaryQuery(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	started := make(chan struct{})
	client := adb.New("not-a-real-executable", closeQueryRunner{started: started})
	target := &device.Android{Client: client, Serial: "fake", Identity: device.Identity{ID: "phone", Session: "connection"}}
	a.mu.Lock()
	a.workers["fake"] = worker{ctx: ctx, cancel: cancel, android: target, auto: newAutoRuntime()}
	a.views["fake"] = View{Serial: "fake", Identity: target.Identity, Selected: true}
	a.mu.Unlock()
	result := make(chan error, 1)
	go func() {
		_, err := client.Run(ctx, "fake", []string{"shell", "fixed-read-only-fixture"}, nil, 1024, time.Minute)
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("查詢未啟動")
	}
	a.RequestClose()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("一般查詢未取消：%v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("關閉等待一般查詢自然逾時")
	}
	awaitClosing(t, a, "ready")
}

func TestCloseWithoutRecovery(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	start := time.Now()
	a.RequestClose()
	s := awaitClosing(t, a, "ready")
	if s.Closing.Deadline.Before(start.Add(29*time.Second)) || s.Closing.Deadline.After(start.Add(31*time.Second)) {
		t.Fatal("不是全部裝置共用的 30 秒截止時間")
	}
	if !a.executor.Emergency.Load() {
		t.Fatal("未封鎖新副作用")
	}
	if err := a.command(Command{Kind: "monitor"}); err == nil {
		t.Fatal("關閉時仍接受一般操作")
	}
}

func TestCloseKeepsUnresolvedEvidenceAndRequiresChoice(t *testing.T) {
	dir := t.TempDir()
	a, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	op := playstore.Operation{Format: 1, ID: playstore.NewID(), Device: "phone", Session: "old-session", User: 0, Install: "install", Game: "org.example.game", Original: 0, Status: "unknown", At: time.Now()}
	if err := a.db.Put(context.Background(), "store-operation", op.ID, op); err != nil {
		t.Fatal(err)
	}
	// Startup reconciliation supplies the independent durable copy; no device or
	// executable is provided to this test, so closing cannot contact a phone.
	if err := a.refreshRecovery(context.Background()); err != nil {
		t.Fatal(err)
	}
	a.RequestClose()
	s := awaitClosing(t, a, "blocked")
	if len(s.Pending) != 1 {
		t.Fatal("未結紀錄消失")
	}
	if err := a.command(Command{Kind: "exit-force"}); err == nil {
		t.Fatal("未明確確認仍可離開")
	}
	if err := a.command(Command{Kind: "exit-return"}); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	stillClosing := a.closing != nil
	a.mu.Unlock()
	if stillClosing || !a.executor.Emergency.Load() {
		t.Fatal("返回時錯誤恢復副作用授權")
	}
	a.RequestClose()
	awaitClosing(t, a, "blocked")
	if err := a.command(Command{Kind: "exit-force", Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	r := &playstore.Service{Directory: filepath.Join(dir, "recovery")}
	files, err := r.Load()
	if err != nil || len(files) != 1 || files[0].Status != "unknown" {
		t.Fatalf("離開遺失證據：%v %v", files, err)
	}
}
