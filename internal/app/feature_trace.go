package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/external"
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func (a *Application) prepareTrace(c Command) error {
	target, connection, e := a.featureTarget(c.Serial)
	if e != nil {
		return e
	}
	a.mu.Lock()
	busy := a.features.workers[c.Serial] != nil
	db := a.db
	a.mu.Unlock()
	if busy {
		return fmt.Errorf("請先停止目前追蹤")
	}
	if db == nil {
		return fmt.Errorf("外部開啟歷史資料庫不可用")
	}
	pkgs := slices.Clone(c.Packages)
	slices.Sort(pkgs)
	pkgs = slices.Compact(pkgs)
	if !c.All && len(pkgs) == 0 {
		return fmt.Errorf("請選擇來源 App 或所有 App")
	}
	if len(pkgs) > 10000 {
		return fmt.Errorf("來源 App 數量超限")
	}
	for _, pkg := range pkgs {
		if !adb.Package(pkg) && pkg != "android" {
			return fmt.Errorf("來源 App 無效")
		}
	}
	p := a.beginFeature("trace")
	p.Client, p.Identity, p.Connection = target.Client, target.Identity, connection
	p.All, p.Packages = c.All, pkgs
	p.Title = "開始外部開啟紀錄追蹤？"
	p.Lines = []string{fmt.Sprintf("裝置 %s · Android 使用者 %d", c.Serial, target.Identity.User), "只追蹤基準建立後的新紀錄，不讀取為歷史、不清除手機 logcat。與 RAM 監測分開，斷線、換工具或重開不自動續抓。", "來源：所有 App"}
	if !c.All {
		p.Lines[2] = "指定來源 App："
		p.Lines = append(p.Lines, pkgs...)
	}
	p.Lines = append(p.Lines, "僅保存解析後的啟動請求與網址／目標到本機未加密 SQLite，依歷史設定清理；網址可能含個資或憑證，不傳至 GitHub。畫面預設遮蔽內容。", "Android 可能隱藏完整網址；START 不代表成功，WebView、系統代理或瀏覽器後續跳轉不保證可見；共用 UID 不硬歸屬，缺口與保存失敗會明示。")
	return a.showFeature(p)
}
func (a *Application) traceCurrentLocked(serial string, w *traceWorker) bool {
	v := a.views[serial]
	return a.features.workers[serial] == w && a.client == w.Client && v.Opened && v.Connection == w.Connection && (v.Identity.ID == "" || sameConnection(v.Identity, w.Identity)) && v.BrowseStatus != "closing" && a.closing == nil && !a.rebuilding
}
func traceRead(ctx context.Context, target *device.Android) (string, error) {
	b, e := target.Client.Run(ctx, target.Serial, []string{"logcat", "-d", "-b", "system", "-v", "epoch", "-t", "2000", "ActivityTaskManager:I", "ActivityManager:I", "*:S"}, nil, 512<<10, 8*time.Second)
	return string(b), e
}
func (a *Application) startTrace(p *featureProof) error {
	a.mu.Lock()
	v := a.views[p.Identity.Serial]
	if a.db == nil || a.features.workers[p.Identity.Serial] != nil || a.client != p.Client || v.Connection != p.Connection || !sameConnection(v.Identity, p.Identity) || !v.Opened {
		a.mu.Unlock()
		return fmt.Errorf("追蹤目標或資料庫已變更")
	}
	ctx, cancel := context.WithCancel(adb.WithQueuedRead(a.ctx))
	w := &traceWorker{cancel: cancel, Identity: p.Identity, Connection: p.Connection, Client: p.Client, ID: playstore.NewID(), All: p.All, Packages: slices.Clone(p.Packages)}
	serial := p.Identity.Serial
	a.features.workers[serial] = w
	a.features.Traces[serial] = TraceView{Status: "starting", Detail: "正在建立基準，既有 logcat 不存入歷史", All: w.All, Packages: w.Packages}
	db := a.db
	a.wg.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.wg.Done()
		defer cancel()
		status, detail := "stopped", "追蹤已停止；已保存歷史仍可查詢"
		defer func() {
			a.mu.Lock()
			if a.features.workers[serial] == w {
				delete(a.features.workers, serial)
				tv := a.features.Traces[serial]
				tv.Status, tv.Detail = status, detail
				a.features.Traces[serial] = tv
			}
			a.mu.Unlock()
			a.publish()
		}()
		target := &device.Android{Client: w.Client, Serial: serial, Identity: w.Identity}
		var cursor external.Cursor
		var inventory []device.Installed
		loggerIdentity := ""
		first := true
		for {
			a.mu.Lock()
			current := a.traceCurrentLocked(serial, w)
			a.mu.Unlock()
			if !current || ctx.Err() != nil {
				return
			}
			batchCtx, done := context.WithTimeout(ctx, 45*time.Second)
			stage := "核對讀取前身分"
			e := target.VerifyBatch(batchCtx)
			var before, after []device.Installed
			var raw string
			var logger, loggerAfter string
			if e == nil {
				stage = "讀取來源套件清單"
				before, e = target.Installed(batchCtx)
			}
			if e == nil && !first && !slices.Equal(inventory, before) {
				e = fmt.Errorf("套件與 UID 清單已變更，請重新開始")
			}
			if e == nil {
				stage = "核對系統記錄程序"
				logger, e = traceLogger(batchCtx, target)
				if e == nil && !first && logger != loggerIdentity {
					e = fmt.Errorf("系統記錄程序已變更，請重新開始")
				}
			}
			if e == nil {
				stage = "讀取系統啟動紀錄"
				raw, e = traceRead(batchCtx, target)
			}
			if e == nil {
				stage = "核對讀取後記錄程序"
				loggerAfter, e = traceLogger(batchCtx, target)
				if e == nil && loggerAfter != logger {
					e = fmt.Errorf("系統記錄程序已變更，請重新開始")
				}
			}
			if e == nil {
				stage = "核對讀取後套件清單"
				after, e = target.Installed(batchCtx)
			}
			if e == nil && !slices.Equal(before, after) {
				e = fmt.Errorf("讀取期間套件清單已變更")
			}
			if e == nil {
				stage = "核對讀取後身分"
				e = target.VerifyBatch(batchCtx)
			}
			var items []external.Item
			gap := false
			if e == nil {
				stage = "解析新紀錄與建立基準"
				if first {
					inventory = before
					for _, pkg := range w.Packages {
						found := false
						for _, i := range before {
							if i.Package == pkg {
								found = true
							}
						}
						if !found && !w.All {
							e = fmt.Errorf("來源 App 已不在安裝清單")
							break
						}
					}
					if e == nil {
						e = cursor.Baseline(raw)
						loggerIdentity = logger
					}
				} else {
					items, gap, e = cursor.Read(raw)
				}
			}
			var saved []external.Event
			records := []store.LaunchRecord{}
			if e == nil && !first {
				owners := map[int][]string{}
				for _, i := range before {
					owners[i.UID] = append(owners[i.UID], i.Package)
				}
				for _, it := range items {
					ev := it.Event
					if strconv.Itoa(ev.LoggerPID) != logger {
						continue
					}
					if ev.SourceUID/100000 != w.Identity.User {
						continue
					}
					own := owners[ev.SourceUID]
					match := w.All
					for _, pkg := range own {
						if slices.Contains(w.Packages, pkg) {
							match = true
						}
					}
					if !match {
						continue
					}
					ev.SourceQuality = "unknown"
					if len(own) == 1 {
						ev.SourcePackage = own[0]
						ev.SourceQuality = "explicit_uid"
					} else if len(own) > 1 {
						ev.SourceQuality = "shared_uid"
						ev.Candidates = slices.Clone(own)
					}
					if ev.URI == "" && ev.SourcePackage != "" && ev.TargetPackage == ev.SourcePackage {
						continue
					}
					ev.Received = time.Now().UTC()
					var payload []byte
					payload, e = json.Marshal(ev)
					if e != nil {
						stage = "編碼本機紀錄"
						break
					}
					records = append(records, store.LaunchRecord{Device: w.Identity.ID, User: w.Identity.User, At: ev.Received.UnixMilli(), Track: w.ID, Fingerprint: it.Fingerprint, Payload: payload})
					saved = append(saved, ev)
				}
			}
			a.mu.Lock()
			current = a.traceCurrentLocked(serial, w)
			a.mu.Unlock()
			if e == nil && (!current || ctx.Err() != nil) {
				e = context.Canceled
			}
			if e == nil {
				stage = "保存本機紀錄"
				e = db.SaveLaunches(batchCtx, records)
			}
			if e == nil && len(records) > 0 {
				a.refreshTraceScopes(batchCtx)
			}
			done()
			if e != nil {
				if ctx.Err() != nil {
					return
				}
				status, detail = "failed", "追蹤已暫停，可能有未保存缺口；"+stage+"失敗："+safeError(e)
				return
			}
			a.mu.Lock()
			if a.traceCurrentLocked(serial, w) {
				tv := a.features.Traces[serial]
				tv.Status = "running"
				tv.Detail = "追蹤中；未觀察到紀錄不代表沒有開啟。START 結果未確認。"
				if gap {
					tv.Detail = "可能有緩衝區覆蓋／讀取缺口；不保證完整紀錄。"
				}
				if len(saved) > 0 {
					tv.Events = append(saved, tv.Events...)
					if len(tv.Events) > 500 {
						tv.Events = tv.Events[:500]
					}
				}
				a.features.Traces[serial] = tv
			}
			a.mu.Unlock()
			a.publish()
			first = false
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
		}
	}()
	return nil
}
func (a *Application) traceHistory(c Command) error {
	return a.queryTraceHistory(c)
}
