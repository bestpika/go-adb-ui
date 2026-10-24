package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"github.com/bestpika/go-adb-ui/internal/external"
	"github.com/bestpika/go-adb-ui/internal/githubsync"
	"github.com/bestpika/go-adb-ui/internal/store"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func waitFeature(t *testing.T, a *Application, ready func() bool) {
	t.Helper()
	end := time.Now().Add(15 * time.Second)
	for time.Now().Before(end) {
		a.mu.Lock()
		ok := ready()
		a.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("feature result timed out")
}

type featureRunner struct {
	base        *lifecycleRunner
	mu          sync.Mutex
	enabled     map[string]int
	writes      map[string][]int
	polls       int
	failStore   bool
	systemFlags map[string]string
}

func (r *featureRunner) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(args) >= 3 && args[2] == "logcat" {
		r.polls++
		old := "1700000000.001 424 777 I ActivityTaskManager: START u0 {act=android.intent.action.VIEW dat=https://old.example/... cmp=org.browser/.Main} from uid 10123"
		if r.polls == 1 {
			return []byte(old), nil
		}
		return []byte(old + "\n1700000001.001 424 777 I ActivityTaskManager: START u0 {act=android.intent.action.VIEW dat=https://new.example/... cmp=org.browser/.Main} from uid 10123\n1700000001.002 424 777 I ActivityTaskManager: START u0 {dat=custom:private cmp=org.browser/.Main} from uid 10124\n1700000001.003 999 777 I ActivityTaskManager: START u0 {dat=https://forged.example/... cmp=org.browser/.Main} from uid 10123"), nil
	}
	if len(args) == 4 && args[2] == "shell" {
		cmd := args[3]
		if r.failStore && cmd == "'pm' 'disable-user' '--user' '0' 'com.android.vending'" {
			return nil, fmt.Errorf("商店停用結果未知")
		}
		switch cmd {
		case "'pidof' 'system_server'":
			return []byte("424"), nil
		case "'pm' 'list' 'packages' '-U' '--user' '0'":
			return []byte("package:org.example.game uid:10123\npackage:org.example.second uid:10124\npackage:com.android.vending uid:10050\n"), nil
		case "'pm' 'list' 'packages' '-s' '-U' '--user' '0'":
			var out strings.Builder
			out.WriteString("package:com.android.vending uid:10050\n")
			for pkg := range r.systemFlags {
				uid := 10123
				if pkg == "org.example.second" {
					uid = 10124
				}
				fmt.Fprintf(&out, "package:%s uid:%d\n", pkg, uid)
			}
			return []byte(out.String()), nil
		case "'pm' 'list' 'packages' '-d' '-U' '--user' '0'":
			var out strings.Builder
			for pkg, enabled := range r.enabled {
				if enabled >= 2 {
					uid := 10123
					if pkg == "org.example.second" {
						uid = 10124
					}
					fmt.Fprintf(&out, "package:%s uid:%d\n", pkg, uid)
				}
			}
			return []byte(out.String()), nil
		case "'dumpsys' 'activity' 'activities'":
			return []byte("mResumedActivity: ActivityRecord{abc u0 org.foreground/.Main t1}"), nil
		}
		if strings.Contains(cmd, "resolve-activity") {
			return []byte("org.launcher/.Home"), nil
		}
		if strings.Contains(cmd, "default_input_method") {
			return []byte("org.ime/.Input"), nil
		}
		for pkg, enabled := range r.enabled {
			if cmd == "'dumpsys' 'package' '"+pkg+"'" {
				uid := 10123
				if pkg == "org.example.second" {
					uid = 10124
				}
				return []byte(fmt.Sprintf("Package [%s] (123):\n userId=%d\n codePath=/data/app/%s\n firstInstallTime=2026-01-01\n versionCode=1\n flags=[ HAS_CODE %s ]\n User 0: installed=true hidden=false suspended=false enabled=%d\n", pkg, uid, pkg, r.systemFlags[pkg], enabled)), nil
			}
			for verb, value := range map[string]int{"disable-user": 3, "default-state": 0, "enable": 1} {
				if cmd == "'pm' '"+verb+"' '--user' '0' '"+pkg+"'" {
					r.enabled[pkg] = value
					r.writes[pkg] = append(r.writes[pkg], value)
					return nil, nil
				}
			}
		}
	}
	return r.base.Run(ctx, path, args, in, limit)
}
func featureFixture(t *testing.T) (*Application, *featureRunner) {
	t.Helper()
	a, e := Open(t.TempDir(), true)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = a.Close() })
	r := &featureRunner{base: newLifecycleRunner(), enabled: map[string]int{"org.example.game": 0, "org.example.second": 1}, writes: map[string][]int{}}
	a.mu.Lock()
	a.client = adb.New("fixture-only", r)
	a.views["one"] = View{Serial: "one", State: "device"}
	a.mu.Unlock()
	if e = a.openDevice("one"); e != nil {
		t.Fatal(e)
	}
	waitFeature(t, a, func() bool { return len(a.views["one"].Installed) == 3 })
	a.executor.Emergency.Store(false)
	return a, r
}
func confirmNewFeature(t *testing.T, a *Application) {
	t.Helper()
	waitFeature(t, a, func() bool { return a.features.Confirmation != nil })
	a.mu.Lock()
	token := a.features.Confirmation.Token
	a.mu.Unlock()
	if e := a.confirmFeature(Command{Text: token, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
}
func TestGeneralBatchDisablePersistsAndManuallyRestoresOriginals(t *testing.T) {
	a, r := featureFixture(t)
	pkgs := []string{"org.example.game", "org.example.second"}
	if e := a.prepareAppControl(Command{Serial: "one", Packages: pkgs}); e != nil {
		t.Fatal(e)
	}
	confirmNewFeature(t, a)
	waitFeature(t, a, func() bool { return !a.features.BatchRunning && len(a.features.Batch) == 2 })
	a.mu.Lock()
	results := append([]BatchResult(nil), a.features.Batch...)
	a.mu.Unlock()
	for _, v := range results {
		if v.Status != "success" {
			t.Fatalf("batch: %+v", results)
		}
	}
	r.mu.Lock()
	if r.enabled[pkgs[0]] != 3 || r.enabled[pkgs[1]] != 3 {
		t.Fatal("not disabled")
	}
	r.mu.Unlock()
	a.mu.Lock()
	v := a.views["one"]
	v.Identity.Session = "new-monitor-session"
	a.views["one"] = v
	a.settings.Protected[scope(v.Identity)] = []string{pkgs[0]}
	a.mu.Unlock()
	a.executor.Emergency.Store(true)
	a.publish()
	r.mu.Lock()
	if len(r.writes[pkgs[0]]) != 1 {
		t.Fatal("automatic restore")
	}
	r.mu.Unlock()
	if e := a.prepareAppControl(Command{Serial: "one", Packages: pkgs, Kind: "prepare-app-restore"}); e != nil {
		t.Fatal(e)
	}
	confirmNewFeature(t, a)
	waitFeature(t, a, func() bool { return !a.features.BatchRunning && len(a.features.Batch) == 2 })
	r.mu.Lock()
	if r.enabled[pkgs[0]] != 0 || r.enabled[pkgs[1]] != 1 {
		r.mu.Unlock()
		t.Fatalf("originals not restored: %+v", r.enabled)
	}
	r.mu.Unlock()
	a.mu.Lock()
	v = a.views["one"]
	p := &featureProof{Client: a.client, Identity: v.Identity, Connection: v.Connection}
	a.mu.Unlock()
	if e := a.controlGuard(p, pkgs[0]); e == nil || !strings.Contains(e.Error(), "緊急") {
		t.Fatalf("emergency must still block new disable: %v", e)
	}
}

func TestSystemAppBatchDisableAndRestoreOriginals(t *testing.T) {
	for _, flags := range []string{"SYSTEM", "UPDATED_SYSTEM_APP"} {
		for _, original := range []int{0, 1} {
			t.Run(fmt.Sprintf("%s/%d", flags, original), func(t *testing.T) {
				a, r := featureFixture(t)
				pkg := "org.example.game"
				r.mu.Lock()
				r.systemFlags = map[string]string{pkg: flags}
				r.enabled[pkg] = original
				r.mu.Unlock()
				if err := a.refreshInstalled("one"); err != nil {
					t.Fatal(err)
				}
				waitFeature(t, a, func() bool { return a.views["one"].SystemPackages[pkg] })
				if err := a.prepareAppControl(Command{Serial: "one", Packages: []string{pkg, "org.example.second"}}); err != nil {
					t.Fatal(err)
				}
				waitFeature(t, a, func() bool { return a.features.Confirmation != nil })
				r.mu.Lock()
				untouched := len(r.writes) == 0
				r.mu.Unlock()
				if !untouched {
					t.Fatal("準備及選取不得操作手機")
				}
				confirmNewFeature(t, a)
				waitFeature(t, a, func() bool { return !a.features.BatchRunning && len(a.features.Batch) == 2 })
				a.mu.Lock()
				for _, result := range a.features.Batch {
					if result.Status != "success" {
						t.Error(result)
					}
				}
				a.mu.Unlock()
				if err := a.prepareAppControl(Command{Kind: "prepare-app-restore", Serial: "one", Packages: []string{pkg}}); err != nil {
					t.Fatal(err)
				}
				confirmNewFeature(t, a)
				waitFeature(t, a, func() bool { return !a.features.BatchRunning && len(a.features.Batch) == 1 })
				r.mu.Lock()
				defer r.mu.Unlock()
				if r.enabled[pkg] != original || len(r.writes[pkg]) != 2 || r.writes[pkg][0] != 3 || r.writes[pkg][1] != original {
					t.Fatal("系統 App 必須精確還原原值", r.writes, r.enabled)
				}
			})
		}
	}
}

func TestFeatureCancellationRemainsAvailableInDatabaseRescue(t *testing.T) {
	for _, kind := range []string{"cancel-feature", "stop-trace"} {
		if !rescueCommand(kind) {
			t.Fatalf("cancellation blocked: %s", kind)
		}
	}
	if rescueCommand("confirm-feature") {
		t.Fatal("new side effects must not bypass database rescue")
	}
}
func TestTraceMultiAppBaselineAndSystemLoggerCannotBeSpoofed(t *testing.T) {
	a, r := featureFixture(t)
	if e := a.prepareTrace(Command{Serial: "one", Packages: []string{"org.example.game", "org.example.second"}}); e != nil {
		t.Fatal(e)
	}
	confirmNewFeature(t, a)
	waitFeature(t, a, func() bool { return len(a.features.Traces["one"].Events) == 2 })
	a.mu.Lock()
	events := append([]external.Event(nil), a.features.Traces["one"].Events...)
	v := a.views["one"]
	v.Identity.Session = "ram-session-changed"
	a.views["one"] = v
	a.mu.Unlock()
	a.publish()
	for _, e := range events {
		if e.LoggerPID != 424 || strings.Contains(e.URI, "old.example") || strings.Contains(e.URI, "forged") || e.SourceQuality != "explicit_uid" {
			t.Fatalf("bad source: %+v", e)
		}
	}
	r.mu.Lock()
	polls := r.polls
	r.mu.Unlock()
	if polls < 2 {
		t.Fatal("baseline missing")
	}
	if e := a.traceHistory(Command{Serial: "one", All: true, Hours: 1, Text: "new.example"}); e != nil {
		t.Fatal(e)
	}
	historyKey := TraceHistoryKey(v.Identity.ID, v.Identity.User)
	waitFeature(t, a, func() bool { return a.features.Traces[historyKey].Status == "history" })
	a.mu.Lock()
	if len(a.features.Traces[historyKey].Events) != 1 || len(a.features.Scopes) != 1 || a.features.Traces["one"].Status != "running" || a.features.workers["one"] == nil || len(a.features.Traces["one"].Events) != 2 {
		a.mu.Unlock()
		t.Fatal("saved history query failed")
	}
	a.mu.Unlock()
	a.featureCommand(Command{Kind: "stop-trace", Serial: "one"})
	waitFeature(t, a, func() bool { return a.features.workers["one"] == nil })
}

func TestTraceAndRAMMonitoringCoexistInBothStartOrders(t *testing.T) {
	for _, monitorFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("monitor-first-%t", monitorFirst), func(t *testing.T) {
			a, r := featureFixture(t)
			startRAM := func() {
				if err := a.startMonitoring("one", ""); err != nil {
					t.Fatal(err)
				}
				waitFeature(t, a, func() bool { return !a.views["one"].At.IsZero() && len(a.views["one"].Installed) == 3 })
			}
			if monitorFirst {
				startRAM()
			}
			if err := a.prepareTrace(Command{Serial: "one", All: true}); err != nil {
				t.Fatal(err)
			}
			confirmNewFeature(t, a)
			waitFeature(t, a, func() bool { return a.features.Traces["one"].Status == "running" })
			if !monitorFirst {
				startRAM()
			}
			waitFeature(t, a, func() bool { return len(a.features.Traces["one"].Events) == 2 })
			a.mu.Lock()
			view, trace := a.views["one"], a.features.Traces["one"]
			alive := a.features.workers["one"] != nil && a.workers["one"].android != nil
			a.mu.Unlock()
			if !alive || trace.Status != "running" || !view.Selected || view.At.IsZero() || view.Error != "" {
				t.Fatalf("監測與追蹤未同時保持有效：RAM=%+v trace=%+v", view, trace)
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if len(r.writes) != 0 {
				t.Fatal("唯讀並行測試不得送出修改手機的命令")
			}
		})
	}
}

type syncHTTP func(*http.Request) (*http.Response, error)

func (f syncHTTP) Do(r *http.Request) (*http.Response, error) { return f(r) }
func TestStartupDownloadAndManualNoopNeverUploadSecrets(t *testing.T) {
	a, e := Open(t.TempDir(), true)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = a.Close() })
	var mu sync.Mutex
	puts := 0
	remote := catalog.Document{Format: 1, Entries: []catalog.Entry{{ID: "org.example.app", Locale: "und", Name: "Remote"}}}
	transport := syncHTTP(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		var data any
		switch {
		case r.Method == "PUT":
			puts++
			var p struct{ SHA, Branch, Content string }
			if json.NewDecoder(r.Body).Decode(&p) != nil || p.SHA != "sha" || p.Branch != "main" {
				t.Error("not pinned")
			}
			raw, _ := base64.StdEncoding.DecodeString(p.Content)
			if strings.Contains(string(raw), "PRIVATE_FIXTURE") {
				t.Error("secret uploaded")
			}
			remote, e = catalog.Parse(raw)
			if e != nil {
				t.Error(e)
			}
			data = map[string]any{}
		case strings.Contains(r.URL.Path, "/contents/"):
			raw, _ := catalog.Wire(remote)
			data = map[string]any{"type": "file", "sha": "sha", "encoding": "base64", "size": len(raw), "content": base64.StdEncoding.EncodeToString(raw)}
		case strings.Contains(r.URL.Path, "/branches/"):
			data = map[string]string{"name": "main"}
		default:
			data = map[string]string{"default_branch": "main"}
		}
		b, _ := json.Marshal(data)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})
	a.mu.Lock()
	a.smoke = false
	a.settings.GitHubRepo = "owner/repo"
	a.settings.GitHubFile = "names.json"
	a.features.token = "PRIVATE_FIXTURE"
	a.features.PATSet = true
	a.features.githubFactory = func(token string) githubsync.Client { return githubsync.Client{Token: token, HTTP: transport} }
	a.mu.Unlock()
	a.startupGitHub()
	waitFeature(t, a, func() bool { return a.features.SyncStatus == "ready" })
	mu.Lock()
	if puts != 0 {
		t.Fatal("startup uploaded")
	}
	mu.Unlock()
	if e = a.downloadGitHub(true); e != nil {
		t.Fatal(e)
	}
	confirmNewFeature(t, a)
	waitFeature(t, a, func() bool { return a.features.SyncStatus == "ready" })
	mu.Lock()
	if puts != 0 {
		t.Fatal("no-op created commit")
	}
	mu.Unlock()
	if e = a.catalogAlias(Command{Package: "org.example.app", Locale: "zh-TW", Text: "別名"}); e != nil {
		t.Fatal(e)
	}
	if e = a.downloadGitHub(true); e != nil {
		t.Fatal(e)
	}
	confirmNewFeature(t, a)
	waitFeature(t, a, func() bool { return a.features.SyncStatus == "ready" })
	mu.Lock()
	aliasSynced := remote.Aliases["org.example.app"] == "別名"
	if puts != 1 || !aliasSynced {
		t.Fatal("manual alias not synced")
	}
	mu.Unlock()
	a.mu.Lock()
	b, _ := json.Marshal(a.featureSnapshotLocked())
	a.mu.Unlock()
	if strings.Contains(string(b), "PRIVATE_FIXTURE") {
		t.Fatal("snapshot leaked PAT")
	}
}
func TestSavedLaunchHistoryNeedsNoConnectedPhone(t *testing.T) {
	a, e := Open(t.TempDir(), true)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	ev := external.Event{At: time.Now(), Received: time.Now(), URI: "https://example.test/private", SourcePackage: "org.example.app", TargetPackage: "org.browser"}
	b, _ := json.Marshal(ev)
	if e = a.db.SaveLaunches(a.ctx, []store.LaunchRecord{{Device: "offline-device", User: 0, At: time.Now().UnixMilli(), Track: "track", Fingerprint: "f", Payload: b}}); e != nil {
		t.Fatal(e)
	}
	a.refreshTraceScopes(a.ctx)
	if e = a.traceHistory(Command{Device: "offline-device", User: 0, All: true, Hours: 1, Text: "org.browser"}); e != nil {
		t.Fatal(e)
	}
	key := TraceHistoryKey("offline-device", 0)
	waitFeature(t, a, func() bool { return a.features.Traces[key].Status == "history" })
	a.mu.Lock()
	result := a.features.Traces[key]
	a.mu.Unlock()
	if len(result.Events) != 1 {
		t.Fatal("offline history missing")
	}
	for _, c := range []Command{
		{Device: "offline-device", User: 0, All: false, Hours: 1},
		{Device: "offline-device", User: 0, All: true, Hours: 2, Text: "org.browser", RequestID: strconv.FormatInt(result.Before, 10)},
		{Device: "offline-device", User: 0, All: true, Hours: 1, Text: "changed", RequestID: strconv.FormatInt(result.Before, 10)},
		{Device: "offline-device", User: 0, All: false, Hours: 1, Text: "org.browser", Packages: []string{"org.example.app"}, RequestID: strconv.FormatInt(result.Before, 10)},
	} {
		if err := a.traceHistory(c); err == nil {
			t.Fatal("不可將空來源放寬為全部或將游標套用到其他條件", c)
		}
	}
}

func TestKnownPhoneNamesSurviveCacheAndKeepLocaleAndAliasPriority(t *testing.T) {
	dir := t.TempDir()
	a, e := Open(dir, true)
	if e != nil {
		t.Fatal(e)
	}
	if e = a.db.Put(a.ctx, "app_name", "old", map[string]any{"Package": "org.example.app", "Local": "Default label", "Labels": map[string]string{"zh-rTW": "繁體名稱", "en": "English"}}); e != nil {
		t.Fatal(e)
	}
	a.Close()
	a, e = Open(dir, true)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.mu.Lock()
	entries := append([]catalog.Entry(nil), a.features.Catalog.Entries...)
	a.mu.Unlock()
	found := false
	for _, v := range entries {
		if v.ID == "org.example.app" && v.Locale == "zh-TW" && v.Name == "繁體名稱" {
			found = true
		}
	}
	if !found {
		t.Fatal(entries)
	}
	if e = a.catalogAlias(Command{Package: "org.example.app", Locale: "zh_TW", Text: "別名"}); e != nil {
		t.Fatal(e)
	}
	a.mu.Lock()
	idx := map[string]catalog.Entry{}
	for _, v := range a.features.Catalog.Entries {
		idx[catalog.Key(v.ID, v.Locale)] = v
	}
	a.mu.Unlock()
	name, alias := catalogName(idx, "org.example.app")
	if name != "繁體名稱" || alias != "" || a.features.Catalog.Aliases["org.example.app"] != "別名" {
		t.Fatal(name, alias)
	}
}
