package automation

import (
	"context"
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/store"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type Executor struct {
	DB           *store.Store
	OnAuditError func(error)
	Emergency    atomic.Bool
	mu           sync.Mutex
	blocked      map[string]bool
}
type Stop struct {
	Android                                                      *device.Android
	Package                                                      string
	Confirmed, Automatic, Protected, ActiveGame, AllowForeground bool
	Reason                                                       string
	Install                                                      string
	Guard                                                        func(context.Context) error
	BeforeSend                                                   func(context.Context, int64) error
}

func (x *Executor) Run(ctx context.Context, v Stop) error {
	ctx = adb.WithPriority(ctx, adb.Safety)
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.Emergency.Load() {
		return fmt.Errorf("已緊急停用")
	}
	if x.DB == nil || !v.Confirmed || !adb.Package(v.Package) || v.Install == "" || v.Guard == nil {
		return fmt.Errorf("稽核、套件或當次確認不足")
	}
	if v.Protected && (v.Automatic || v.ActiveGame) {
		return fmt.Errorf("受保護遊戲不可停止")
	}
	a := v.Android
	if a == nil {
		return fmt.Errorf("裝置不存在")
	}
	key := a.Identity.ID + "/" + a.Identity.Session + "/" + v.Package
	if x.blocked[key] {
		return fmt.Errorf("先前結果不明，須重新核對並重連")
	}
	check := func() error {
		if err := v.Guard(ctx); err != nil {
			return err
		}
		if x.Emergency.Load() {
			return fmt.Errorf("已緊急停用")
		}
		p, fg, e := a.StopSafety(ctx, v.Package)
		if e != nil {
			return e
		}
		if p.Install != v.Install {
			return fmt.Errorf("套件已更新或重新安裝，請重新確認")
		}
		if fg[v.Package] && (!v.AllowForeground || v.Automatic) {
			return fmt.Errorf("前景 App 受保護")
		}
		return nil
	}
	if e := check(); e != nil {
		return e
	}
	if v.Automatic && v.BeforeSend == nil {
		return fmt.Errorf("自動停止缺少限次重查")
	}
	if v.BeforeSend != nil {
		if err := v.BeforeSend(ctx, 0); err != nil {
			return err
		}
	}
	id, e := x.DB.Audit(ctx, store.Event{At: time.Now(), Device: a.Identity.ID, User: a.Identity.User, Session: a.Identity.Session, Package: v.Package, Kind: "force-stop", Result: "prepared", Detail: v.Reason})
	if e != nil {
		x.Emergency.Store(true)
		if x.OnAuditError != nil {
			x.OnAuditError(e)
		}
		return e
	}
	e = check()
	if e == nil {
		e = v.Guard(ctx)
	} // Recheck freshness after potentially slow Android queries.
	if e == nil && v.BeforeSend != nil {
		e = v.BeforeSend(ctx, id)
	}
	if e == nil {
		e = v.Guard(ctx)
	}
	if e == nil {
		e = ctx.Err()
	}
	if e == nil && x.Emergency.Load() {
		e = fmt.Errorf("已緊急停用")
	}
	if e != nil {
		if err := x.finish(ctx, id, "aborted", e.Error()); err != nil {
			return err
		}
		return e
	}
	if x.blocked == nil {
		x.blocked = map[string]bool{}
	}
	x.blocked[key] = true
	_, e = a.Client.Shell(ctx, a.Serial, "am", "force-stop", "--user", strconv.Itoa(a.Identity.User), v.Package)
	result := "success"
	detail := "指令完成，不宣稱釋放固定 RAM"
	if e != nil {
		result = "unknown"
		detail = "指令結果不明，禁止重送"
	}
	auditErr := x.finish(ctx, id, result, v.Reason+"；"+detail)
	if auditErr != nil {
		x.Emergency.Store(true)
		return auditErr
	}
	if e != nil {
		return e
	}
	delete(x.blocked, key)
	return nil
}

func (x *Executor) finish(ctx context.Context, id int64, result, detail string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err := x.DB.Finish(ctx, id, result, detail)
	if err != nil {
		x.Emergency.Store(true)
		if x.OnAuditError != nil {
			x.OnAuditError(err)
		}
	}
	return err
}
