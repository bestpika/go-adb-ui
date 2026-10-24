package app

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/automation"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/game"
	"github.com/bestpika/go-adb-ui/internal/memory"
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/store"
	"github.com/bestpika/go-adb-ui/internal/tooling"
)

type View struct {
	Connection                               string
	Store                                    *playstore.State
	StoreAt                                  time.Time
	StoreError                               string
	StoreLoading                             bool
	Opened                                   bool
	BrowseStatus, InstalledError             string
	CloseStep                                string
	InstalledAt                              time.Time
	SystemPackages                           map[string]bool
	DisabledPackages                         map[string]bool
	ControlStateError                        string
	NamePackage, NameStatus                  string
	Serial, Model, State, Error              string
	Identity                                 device.Identity
	Overview                                 memory.Overview
	At, Started                              time.Time
	Ranking                                  []memory.Process
	AppRanking                               []device.RankedApp
	Samples                                  []store.Sample
	Foreground                               []string
	Apps                                     []device.AppReading
	Installed                                []device.Installed
	Names                                    map[string]appname.Name
	Selected                                 bool
	OverviewTiming, AppTiming, RankingTiming SamplingTiming
	RankingStarted, RankingAt                time.Time
	RankingError                             string
	AutomationMode, AutomationReason         string
	Root                                     *device.RootReading
	RootAttempt                              time.Time
	Preparation                              []PrepCandidate
	AliasOf                                  string
}
type Snapshot struct {
	Features                    FeatureSnapshot
	RebuildConfirmation         *RebuildConfirmation
	Rebuilding, RestartRequired bool
	PairSuccess                 uint64
	PairRequestID               string
	NameBusy                    bool
	TabConfirmation             *TabConfirmation
	Discovery                   Discovery
	LocalDiagnostic             *LocalDiagnostics
	Maintenance                 bool
	Devices                     []View
	Message                     string
	Events                      []store.Event
	EventPage                   *store.EventPage
	History                     []store.Sample
	HistoryPlot                 *store.Comparison
	Pending                     []playstore.Operation
	Settings                    config.Settings
	Busy                        bool
	StopConfirmation            *StopConfirmation
	Games                       []game.State
	StoreConfirmation           *StoreConfirmation
	Closing                     *ClosingState
	DatabaseError               string
	SettingsError               string
	WirelessConfirmation        *WirelessConfirmation
	ToolConfirmation            *ToolConfirmation
	ToolDownload                *ToolDownload
	ToolChecks                  map[string]ToolCheck
	ActiveADB                   ToolCheck
	ActiveADBKey                string
}
type Command struct {
	actionProof                 *featureProof
	Packages                    []string
	All                         bool
	Repo, File, Secret, Locale  string
	Device                      string
	User, Hours                 int
	Choices                     map[string]bool
	Kind, Serial, Package, Text string
	RequestID                   string
	Confirmed                   bool
	AllowForeground             bool
	AllowProtected              bool
}
type worker struct {
	connection  device.Identity
	rankRefresh chan struct{}
	done        chan struct{}
	expected    string
	ctx         context.Context
	cancel      context.CancelFunc
	android     *device.Android
	auto        *autoRuntime
}
type Application struct {
	features                    featureState
	rebuildConfirmation         *RebuildConfirmation
	rebuilding, restartRequired bool
	pairSuccess                 uint64
	pairRequestID               string
	catalogCancels              map[string]context.CancelFunc
	nameCancel                  context.CancelFunc
	browsers                    map[string]worker
	tabConfirmation             *TabConfirmation
	tabCloseQueryID             uint64
	discovery                   Discovery
	discoveryCancel             context.CancelFunc
	discoveryClient             *adb.Client
	serviceConnectCancel        context.CancelFunc
	localDiagnostic             *LocalDiagnostics
	maintenanceCancel           context.CancelFunc
	ctx                         context.Context
	cancel                      context.CancelFunc
	mu                          sync.Mutex
	settings                    config.Settings
	systemDark                  bool
	directory                   string
	client                      *adb.Client
	db                          *store.Store
	executor                    *automation.Executor
	recovery                    *playstore.Service
	views                       map[string]View
	workers                     map[string]worker
	message                     string
	events                      []store.Event
	eventPage                   *store.EventPage
	history                     []store.Sample
	historyPlot                 *store.Comparison
	pending                     []playstore.Operation
	commands                    chan Command
	Updates                     chan Snapshot
	Invalidate                  func()
	wg                          sync.WaitGroup
	smoke                       bool
	nameBusy                    bool
	importedNames               appname.ImportedDocument
	nameGeneration              uint64
	nameChecks                  map[string]time.Time
	play                        appname.Play
	stopConfirmation            *StopConfirmation
	games                       *game.Service
	storeConfirmation           *StoreConfirmation
	storeAuthorizations         map[string]bool
	storeConnections            map[string]storeConnection
	closing                     *ClosingState
	closeTargets                []*device.Android
	closeRequests               chan struct{}
	databaseError               string
	settingsError               string
	wirelessConfirmation        *WirelessConfirmation
	resumeBlocked               bool
	toolConfirmation            *ToolConfirmation
	toolDownload                *ToolDownload
	toolCancel                  context.CancelFunc
	toolInstaller               toolInstaller
	toolResolver                func(context.Context, string) (tooling.Spec, error)
	toolResults                 chan toolResult
	toolChecks                  map[string]ToolCheck
	toolProbe                   func(context.Context, string, string) (string, error)
	activeADB                   ToolCheck
	activeADBClient             *adb.Client
	activeADBKey                string
	activeADBCancel             context.CancelFunc
}

func Open(directory string, smoke bool) (*Application, error) {
	s, e := config.Load(filepath.Join(directory, "settings.json"))
	if e != nil {
		return nil, e
	}
	systemDark := config.SystemDark()
	s.ResolveTheme(systemDark)
	if s.ADB == "" {
		if path, e := exec.LookPath("adb.exe"); e == nil {
			s.ADB = path
		}
	}
	db, e := store.Open(filepath.Join(directory, "history.db"))
	dbErr := e
	ctx, cancel := context.WithCancel(context.Background())
	a := &Application{ctx: ctx, cancel: cancel, settings: s, systemDark: systemDark, directory: directory, db: db, executor: &automation.Executor{DB: db}, views: map[string]View{}, workers: map[string]worker{}, commands: make(chan Command, 32), Updates: make(chan Snapshot, 1), smoke: smoke}
	a.client = adb.New(s.ADB, nil)
	a.executor.OnAuditError = a.databaseFault
	a.play.Consent(s.PlayConsent)
	a.recovery = &playstore.Service{Directory: filepath.Join(directory, "recovery")}
	a.storeAuthorizations = make(map[string]bool)
	a.closeRequests = make(chan struct{}, 1)
	a.toolInstaller = tooling.Installer{}
	a.toolResults = make(chan toolResult, 1)
	if dbErr == nil {
		a.games, dbErr = game.Open(ctx, recoveryRecords{a})
		if dbErr != nil {
			db.Close()
			a.db, a.executor.DB = nil, nil
		}
	}
	if dbErr != nil {
		a.databaseError = "資料庫／遊戲紀錄不可用，已進入救援模式：" + dbErr.Error()
		a.message = a.databaseError
		a.executor.Emergency.Store(true)
	} else {
		a.recovery.Records = recoveryRecords{a}
		a.play.Storage = recoveryRecords{a}
	}
	pending, e := a.recovery.Reconcile(ctx)
	if e != nil {
		a.message = "復原紀錄錯誤：" + e.Error()
		a.executor.Emergency.Store(true)
	}
	for _, v := range pending {
		if !playstore.Closed(v) {
			a.pending = append(a.pending, v)
		}
	}
	a.wg.Add(1)
	a.initFeatures()
	go a.loop()
	a.publish()
	if !smoke {
		a.startupGitHub()
	}
	return a, nil
}
func (a *Application) Emergency() {
	a.executor.Emergency.Store(true)
	a.revokeAutomation("已緊急停用，自動停止授權已解除")
	a.mu.Lock()
	a.message = "已緊急停用新的停止／商店停用；既有復原仍可處理"
	a.mu.Unlock()
	a.publish()
}
func (a *Application) Send(c Command) bool {
	select {
	case a.commands <- c:
		return true
	default:
		return false
	}
}
func (a *Application) SetInvalidate(f func()) { a.mu.Lock(); a.Invalidate = f; a.mu.Unlock() }
func (a *Application) publish() {
	var games []game.State
	if a.games != nil {
		games = a.games.Snapshot()
	}
	a.mu.Lock()
	a.syncActiveADBLocked()
	a.syncFeaturesLocked()
	s := Snapshot{Maintenance: a.maintenanceCancel != nil, LocalDiagnostic: a.localDiagnostic, Games: games, EventPage: a.eventPage, HistoryPlot: a.historyPlot, DatabaseError: a.databaseError, SettingsError: a.settingsError, Message: a.message, Events: append([]store.Event(nil), a.events...), History: append([]store.Sample(nil), a.history...), Pending: append([]playstore.Operation(nil), a.pending...)}
	s.ActiveADB, s.ActiveADBKey = a.activeADB, a.activeADBKey
	s.Features = a.featureSnapshotLocked()
	s.Discovery = a.discovery
	s.ToolChecks = make(map[string]ToolCheck, len(a.toolChecks))
	for kind, check := range a.toolChecks {
		s.ToolChecks[kind] = check
	}
	s.Rebuilding, s.RestartRequired, s.PairSuccess = a.rebuilding, a.restartRequired, a.pairSuccess
	s.PairRequestID = a.pairRequestID
	if a.rebuildConfirmation != nil {
		p := *a.rebuildConfirmation
		s.RebuildConfirmation = &p
	}
	s.NameBusy = a.nameBusy
	if a.tabConfirmation != nil {
		c := *a.tabConfirmation
		s.TabConfirmation = &c
	}
	s.Discovery.Services = append([]adb.Service(nil), a.discovery.Services...)
	if a.wirelessConfirmation != nil {
		c := *a.wirelessConfirmation
		s.WirelessConfirmation = &c
	}
	if a.toolConfirmation != nil {
		c := *a.toolConfirmation
		s.ToolConfirmation = &c
	}
	if a.toolDownload != nil {
		d := *a.toolDownload
		s.ToolDownload = &d
	}
	if a.closing != nil {
		v := *a.closing
		s.Closing = &v
	}
	if a.stopConfirmation != nil {
		v := *a.stopConfirmation
		s.StopConfirmation = &v
	}
	if a.storeConfirmation != nil {
		v := *a.storeConfirmation
		s.StoreConfirmation = &v
	}
	s.Settings = a.settings.Clone()
	nameIndex := make(map[string]catalog.Entry, len(a.features.Catalog.Entries))
	for _, entry := range a.features.Catalog.Entries {
		nameIndex[catalog.Key(entry.ID, entry.Locale)] = entry
		if entry.Name != "" && nameIndex[entry.ID].Name == "" {
			nameIndex[entry.ID] = entry
		}
	}
	for _, v := range a.views {
		if v.Store != nil {
			s := *v.Store
			v.Store = &s
		}
		v.SystemPackages = maps.Clone(v.SystemPackages)
		v.DisabledPackages = maps.Clone(v.DisabledPackages)
		if v.Root != nil {
			r := *v.Root
			r.Processes = append([]device.RootProcess(nil), r.Processes...)
			v.Root = &r
		}
		v.Ranking = append([]memory.Process(nil), v.Ranking...)
		v.AppRanking = append([]device.RankedApp(nil), v.AppRanking...)
		v.Samples = append([]store.Sample(nil), v.Samples...)
		v.Foreground = append([]string(nil), v.Foreground...)
		v.Apps = append([]device.AppReading(nil), v.Apps...)
		v.Preparation = append([]PrepCandidate(nil), v.Preparation...)
		v.Installed = append([]device.Installed(nil), v.Installed...)
		if v.Names != nil {
			names := make(map[string]appname.Name, len(v.Names))
			for p, n := range v.Names {
				n.Labels = maps.Clone(n.Labels)
				names[p] = n
			}
			v.Names = names
		}
		decorateNames(&v, nameIndex, a.features.Catalog.Aliases)
		a.decorateImportedLocked(&v)
		s.Devices = append(s.Devices, v)
	}
	sort.Slice(s.Devices, func(i, j int) bool { return s.Devices[i].Serial < s.Devices[j].Serial })
	invalidate := a.Invalidate
	a.mu.Unlock()
	select {
	case a.Updates <- s:
	default:
		select {
		case <-a.Updates:
		default:
		}
		select {
		case a.Updates <- s:
		default:
		}
	}
	if invalidate != nil {
		invalidate()
	}
}
func (a *Application) messageError(e error) {
	if e != nil {
		slog.Error("操作失敗", "錯誤", safeError(e))
		a.mu.Lock()
		a.message = e.Error()
		a.mu.Unlock()
	}
	a.publish()
}
func (a *Application) loop() {
	defer a.wg.Done()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			a.autoNames()
		case <-a.ctx.Done():
			return
		case <-a.closeRequests:
			a.finishClose()
		case c := <-a.commands:
			a.messageError(a.command(c))
		case result := <-a.toolResults:
			err := a.finishToolDownload(result)
			a.settingsFault(err)
			a.messageError(err)
		}
	}
}
func (a *Application) save() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.saveSettingsLocked(a.settings)
}
func (a *Application) command(c Command) (err error) {
	defer func() { a.settingsFault(err) }()
	if c.Kind == "exit-return" || c.Kind == "exit-force" {
		return a.closeChoice(c.Kind, c.Confirmed)
	}
	a.mu.Lock()
	closing := a.closing != nil
	restarting := a.rebuilding || a.restartRequired
	if c.Kind != "confirm-rebuild" && c.Kind != "cancel-rebuild" {
		a.rebuildConfirmation = nil
	}
	tabClosing := a.views[c.Serial].BrowseStatus == "closing"
	a.mu.Unlock()
	if restarting {
		return fmt.Errorf("資料庫正在重建或已重建，請等待完成後重新啟動程式")
	}
	if closing {
		return fmt.Errorf("正在關閉：請先返回程式，或確認保留復原紀錄後離開")
	}
	if tabClosing {
		return fmt.Errorf("此裝置正在結束與核對復原，不能開始新的工作")
	}
	if a.databaseFailed() && !rescueCommand(c.Kind) {
		return fmt.Errorf("救援模式禁止此操作：只提供唯讀監測與當次確認的獨立紀錄復原，不新增停止或商店停用")
	}
	if a.smoke && c.Kind != "theme" && c.Kind != "local-diagnostics" && c.Kind != "check-active-adb" {
		return fmt.Errorf("隔離 GUI 驗證不連接 ADB")
	}
	if handled, e := a.featureCommand(c); handled {
		return e
	}
	switch c.Kind {
	case "prepare-rebuild":
		return a.prepareRebuild()
	case "confirm-rebuild":
		return a.confirmRebuild(c)
	case "cancel-rebuild":
		a.mu.Lock()
		a.rebuildConfirmation = nil
		a.mu.Unlock()
		return nil
	case "refresh-ranking":
		return a.refreshRanking(c.Serial)
	case "open-device":
		return a.openDevice(c.Serial)
	case "refresh-installed":
		return a.refreshInstalled(c.Serial)
	case "cancel-installed":
		a.mu.Lock()
		if stop := a.catalogCancels[c.Serial]; stop != nil {
			stop()
		}
		a.mu.Unlock()
		return nil
	case "cancel-name-visible":
		a.mu.Lock()
		if a.nameCancel != nil {
			a.nameCancel()
		}
		a.mu.Unlock()
		return nil
	case "prepare-tab-close":
		return a.prepareTabClose(c.Serial)
	case "confirm-tab-close":
		return a.confirmTabClose(c)
	case "cancel-tab-close":
		a.mu.Lock()
		a.tabCloseQueryID++
		a.tabConfirmation = nil
		a.mu.Unlock()
		return nil
	case "prepare-tool":
		return a.queryTool(c.Text)
	case "check-tool":
		return a.checkTool(c.Package, c.Text)
	case "check-active-adb":
		return a.checkActiveADB(c.RequestID)
	case "connect-service":
		return a.connectService(c)
	case "discover-services":
		return a.discoverServices()
	case "cancel-discovery":
		a.cancelDiscovery()
		return nil
	case "tool-directory":
		return a.changeToolDirectory(c.Text)
	case "confirm-tool":
		return a.confirmTool(c)
	case "cancel-tool-confirmation":
		a.mu.Lock()
		a.toolConfirmation = nil
		a.mu.Unlock()
		return nil
	case "cancel-tool-download":
		a.cancelToolDownload()
		return nil
	case "local-diagnostics":
		return a.localDiagnostics()
	case "reclaim":
		return a.reclaim(c)
	case "forget-monitor":
		return a.forgetMonitor(c.Text)
	case "settings":
		return a.changeSettings(c)
	case "prepare-wireless":
		return a.prepareWireless(c)
	case "confirm-wireless":
		return a.confirmWireless(c)
	case "cancel-wireless":
		a.mu.Lock()
		a.wirelessConfirmation = nil
		a.mu.Unlock()
		return nil
	case "game-preparation":
		return a.previewPreparation(c)
	case "prepare-prep-stop":
		return a.prepareStop(c)
	case "root-memory":
		return a.rootMemory(c)
	case "rescue-independent":
		if !c.Confirmed {
			return fmt.Errorf("獨立紀錄救援需要重新確認")
		}
		return a.independentRecovery()
	case "rule-allow", "rule-threshold", "rule-low", "rule-mode":
		return a.ruleCommand(c)
	case "store-status":
		return a.refreshStore(c.Serial)
	case "prepare-store-disable", "prepare-store-independent", "prepare-store-restore", "prepare-store-enable":
		return a.prepareStore(c)
	case "confirm-store":
		return a.confirmStore(c)
	case "cancel-store":
		a.mu.Lock()
		a.storeConfirmation = nil
		a.mu.Unlock()
		return nil
	case "export-recovery":
		return a.exportRecovery(c.Text)
	case "game-start", "game-end", "game-mark", "game-reset-block":
		return a.gameCommand(c)
	case "game-exits":
		return a.gameExits(c)
	case "prepare-stop":
		return a.prepareStop(c)
	case "confirm-stop":
		return a.confirmStop(c)
	case "cancel-stop":
		a.mu.Lock()
		a.stopConfirmation = nil
		a.mu.Unlock()
		return nil
	case "name-visible":
		return nil
	case "name", "play-name":
		return a.startName(c)
	case "play-consent":
		a.play.Consent(c.Confirmed)
		a.mu.Lock()
		a.cancelNamesLocked()
		a.settings.PlayConsent = c.Confirmed
		if !c.Confirmed {
			a.settings.AutoPlayNames = false
		}
		a.mu.Unlock()
		return a.save()
	case "auto-play-names":
		a.mu.Lock()
		if c.Confirmed && !a.settings.PlayConsent {
			a.mu.Unlock()
			return fmt.Errorf("請先同意向 Google Play 傳送套件 ID")
		}
		a.cancelNamesLocked()
		a.settings.AutoPlayNames = c.Confirmed
		a.mu.Unlock()
		return a.save()
	case "play-clear":
		a.mu.Lock()
		a.cancelNamesLocked()
		a.nameChecks = nil
		a.mu.Unlock()
		clearErr := a.play.Clear(a.ctx)
		a.mu.Lock()
		for serial, v := range a.views {
			for p, n := range v.Names {
				n.Play = ""
				if n.Source == "Google Play" {
					n.Source = ""
				}
				v.Names[p] = n
			}
			a.views[serial] = v
		}
		a.mu.Unlock()
		return clearErr
	case "alias":
		return a.catalogAlias(c)
	case "scan":
		if a.client.Path == "" {
			return fmt.Errorf("請先在設定填寫 adb.exe 路徑")
		}
		version, e := a.client.Run(a.ctx, "", []string{"version"}, nil, 4096, 5*time.Second)
		if e != nil {
			return e
		}
		if !strings.Contains(string(version), "Android Debug Bridge") {
			return fmt.Errorf("不是有效的 ADB")
		}
		devices, e := a.client.Devices(a.ctx)
		if e != nil {
			return e
		}
		a.mu.Lock()
		seen := map[string]bool{}
		for _, d := range devices {
			seen[d.Serial] = true
			v := a.views[d.Serial]
			v.Serial = d.Serial
			v.Model = d.Model
			v.State = d.State
			a.views[d.Serial] = v
		}
		for serial, v := range a.views {
			if !seen[serial] || v.State != "device" {
				for _, op := range a.pending {
					p := a.storeConnections[op.ID]
					if op.Device == v.Identity.ID && op.User == v.Identity.User || p.Identity.Serial == serial {
						delete(a.storeAuthorizations, op.ID)
						delete(a.storeConnections, op.ID)
					}
				}
				v.Connection, v.Store, v.StoreAt, v.StoreError, v.StoreLoading = "", nil, time.Time{}, "連線已失效，請重新核對", false
				if b, ok := a.browsers[serial]; ok {
					b.cancel()
					delete(a.browsers, serial)
					v.BrowseStatus = "failed"
					v.Error = "裝置已離線，資料可能過期；請重新開啟連線"
				}
				if w, ok := a.workers[serial]; ok {
					w.cancel()
					delete(a.workers, serial)
				}
				v.Selected = false
				if !seen[serial] {
					v.State = "disconnected"
				}
				a.views[serial] = v
			}
		}
		a.message = "ADB 已確認；點裝置開啟標籤，RAM 監測仍須另外手動開始"
		a.mu.Unlock()
		return nil
	case "monitor":
		return a.toggle(c.Serial)
	case "theme":
		if !config.ValidTheme(c.Text) {
			return fmt.Errorf("請選擇跟隨系統、淺色或深色")
		}
		a.mu.Lock()
		a.settings.Theme = c.Text
		a.settings.ResolveTheme(a.systemDark)
		a.mu.Unlock()
		return a.save()
	case "adb":
		if !filepath.IsAbs(c.Text) {
			return fmt.Errorf("請輸入 adb.exe 完整路徑")
		}
		candidate := adb.New(c.Text, nil)
		if _, _, e := tooling.Version(a.ctx, c.Text, "adb", nil); e != nil {
			return fmt.Errorf("ADB 路徑或版本驗證失敗：%w", e)
		}
		a.stopWorkers()
		a.mu.Lock()
		a.settings.ADB = c.Text
		a.client = candidate
		a.message = "ADB 路徑已更換，請重新選取裝置"
		a.mu.Unlock()
		return a.save()
	case "connect":
		return a.client.Connect(a.ctx, c.Text)
	case "save-endpoint", "forget-endpoint":
		return a.rememberEndpoint(c.Text, c.Kind == "save-endpoint")
	case "pair":
		parts := strings.Fields(c.Text)
		if len(parts) != 2 {
			return fmt.Errorf("請輸入 IP:配對埠 與六位配對碼")
		}
		if err := a.client.Pair(a.ctx, parts[0], parts[1]); err != nil {
			return err
		}
		a.mu.Lock()
		a.pairSuccess++
		a.pairRequestID = c.RequestID
		a.message = "配對成功；請將 IP:PORT 改為手機的連線埠，配對碼留白，再按連線。"
		a.mu.Unlock()
		return nil
	case "track", "protect":
		if !adb.Package(c.Package) {
			return fmt.Errorf("套件名稱無效")
		}
		a.mu.Lock()
		v := a.views[c.Serial]
		key := scope(v.Identity)
		if v.Identity.ID == "" {
			a.mu.Unlock()
			return fmt.Errorf("請先開始監測")
		}
		target := a.settings.Tracked
		if c.Kind == "protect" {
			target = a.settings.Protected
		}
		target[key] = toggleString(target[key], c.Package)
		a.mu.Unlock()
		return a.save()
	case "history":
		return a.loadHistory(c)
	case "events", "events-next":
		return a.loadEvents(c)
	default:
		return fmt.Errorf("此操作尚未整合，未派發裝置指令")
	}
}
func scope(i device.Identity) string { return fmt.Sprintf("%s/%d", i.ID, i.User) }
func toggleString(s []string, v string) []string {
	out := make([]string, 0, len(s)+1)
	found := false
	for _, n := range s {
		if n == v {
			found = true
		} else {
			out = append(out, n)
		}
	}
	if !found {
		out = append(out, v)
	}
	return out
}
func (a *Application) toggle(serial string) error {
	a.mu.Lock()
	if w, ok := a.workers[serial]; ok {
		if err := a.rememberLocked(scope(a.views[serial].Identity), false); err != nil {
			a.mu.Unlock()
			return err
		}
		w.cancel()
		delete(a.workers, serial)
		v := a.views[serial]
		v.Selected = false
		a.views[serial] = v
		a.mu.Unlock()
		return nil
	}
	a.resumeBlocked = false
	a.mu.Unlock()
	return a.startMonitoring(serial, "")
}

func (a *Application) startMonitoring(serial, expected string) error {
	a.mu.Lock()
	if _, exists := a.workers[serial]; exists || a.closing != nil || (expected != "" && a.resumeBlocked) {
		a.mu.Unlock()
		return fmt.Errorf("裝置已在監測或目前禁止自動恢復")
	}
	v, ok := a.views[serial]
	if !ok || v.State != "device" {
		a.mu.Unlock()
		return fmt.Errorf("裝置尚未就緒或未授權")
	}
	if len(a.workers) >= 4 {
		a.mu.Unlock()
		return fmt.Errorf("同時最多監測四台")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	android := &device.Android{Client: a.client, Serial: serial}
	w := worker{ctx: ctx, cancel: cancel, android: android, connection: v.Identity, auto: newAutoRuntime(), expected: expected, done: make(chan struct{}), rankRefresh: make(chan struct{}, 1)}
	a.workers[serial] = w
	v.Selected = true
	if stop := a.catalogCancels[serial]; stop != nil {
		stop()
		delete(a.catalogCancels, serial)
		v.BrowseStatus = "ready"
	}
	v.Identity = device.Identity{}
	v.StoreLoading = false
	v.Installed, v.SystemPackages, v.InstalledError, v.InstalledAt = nil, nil, "", time.Time{}
	v.AliasOf = ""
	v.Names = nil
	v.Apps = nil
	v.Preparation = nil
	v.Root = nil
	v.Ranking = nil
	v.AppRanking = nil
	v.Overview = memory.Overview{}
	v.Started, v.At = time.Time{}, time.Time{}
	v.OverviewTiming, v.AppTiming, v.RankingTiming = SamplingTiming{}, SamplingTiming{}, SamplingTiming{}
	v.RankingStarted, v.RankingAt, v.RankingError = time.Time{}, time.Time{}, ""
	v.Error, v.CloseStep = "", ""
	v.AutomationMode, v.AutomationReason = "observe", "新連線，未授權自動停止"
	a.views[serial] = v
	a.mu.Unlock()
	a.wg.Add(1)
	go a.monitor(ctx, android, w.done)
	return nil
}
func (a *Application) monitor(ctx context.Context, android *device.Android, done chan struct{}) {
	defer a.wg.Done()
	if done != nil {
		defer close(done)
	}
	id, e := android.ReadIdentity(ctx)
	if e != nil {
		a.workerError(android, e)
		return
	}
	id.Session = playstore.NewID()
	android.Identity = id
	a.mu.Lock()
	w := a.workers[android.Serial]
	if w.android != android || (w.expected != "" && w.expected != scope(id)) {
		a.mu.Unlock()
		a.workerError(android, fmt.Errorf("重新核對後不是先前勾選的手機／使用者，不恢復監測"))
		return
	}
	v := a.views[android.Serial]
	if v.Connection == "" || w.connection.ID != id.ID || w.connection.Boot != id.Boot || w.connection.User != id.User {
		v.Connection = playstore.NewID()
		v.Store, v.StoreAt, v.StoreError = nil, time.Time{}, ""
	}
	a.views[android.Serial] = v
	a.mu.Unlock()
	if e = a.admitIdentity(android, id); e != nil {
		a.workerError(android, e)
		a.publish()
		return
	}
	a.mu.Lock()
	e = a.rememberLocked(scope(id), true)
	a.mu.Unlock()
	if e != nil {
		a.settingsFault(e)
		a.workerError(android, fmt.Errorf("無法保存裝置選擇：%w", e))
		return
	}
	defer func() {
		flushCtx, flushCancel := context.WithTimeout(context.Background(), 2*time.Second)
		a.flushObservations(flushCtx, android, w.auto, true)
		flushCancel()
		if a.games == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := a.games.End(ctx, id.ID, id.User, id.Session, true); err != nil {
			a.executor.Emergency.Store(true)
			a.messageError(err)
		}
		a.publish()
	}()
	installed, systems, installedErr := android.InstalledCatalog(ctx)
	var disabled map[string]bool
	var controlErr error
	if installedErr == nil {
		disabled, controlErr = android.DisabledPackages(ctx, installed)
	}
	a.mu.Lock()
	if ctx.Err() != nil || a.workers[android.Serial].android != android {
		a.mu.Unlock()
		return
	}
	v = a.views[android.Serial]
	v.Identity = id
	v.Names = map[string]appname.Name{}
	v.Installed = installed
	v.SystemPackages = systems
	v.DisabledPackages, v.ControlStateError = disabled, ""
	if controlErr != nil {
		v.ControlStateError = "停用狀態未核對：" + safeError(controlErr)
	}
	if installedErr == nil {
		v.InstalledAt = time.Now()
		v.InstalledError = ""
	} else {
		v.InstalledError = "App 清單尚未完成：" + safeError(installedErr)
	}
	a.views[android.Serial] = v
	a.mu.Unlock()
	a.mu.Lock()
	settings := a.settings
	a.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var lanes sync.WaitGroup
	for _, lane := range []struct {
		name   string
		period time.Duration
		run    func()
	}{
		{"apps", config.Period(settings.AppSeconds), func() {
			started := time.Now()
			a.beginTiming(android, "apps", started)
			a.sampleApps(ctx, android)
			a.updateTiming(android, "apps", "completed", time.Now())
		}},
		{"ranking", config.Period(settings.RankingSeconds), func() {
			started := time.Now()
			a.beginTiming(android, "ranking", started)
			rank, appRank, err := android.RankMemory(ctx)
			status := "valid"
			a.mu.Lock()
			v := a.views[android.Serial]
			if a.workers[android.Serial].android == android && v.Identity.Session == id.Session {
				v.RankingError = ""
				if err == nil {
					v.Ranking, v.RankingStarted, v.RankingAt = rank, started, time.Now()
					v.AppRanking = appRank
				} else {
					v.RankingError = "排行未完成，保留舊值：" + safeError(err)
				}
				a.views[android.Serial] = v
			}
			a.mu.Unlock()
			if err != nil {
				slog.Warn("記憶體排行未完成", "錯誤", safeError(err))
				status = "error"
			}
			a.updateTiming(android, "ranking", status, time.Now())
			if !a.databaseFailed() {
				a.databaseFault(a.db.Cleanup(ctx, settings.RetentionDays, settings.HistoryBytes))
			}
		}},
	} {
		lanes.Add(1)
		go func() {
			defer lanes.Done()
			if lane.name == "ranking" {
				periodicRefresh(ctx, lane.period, lane.run, func(n uint64) { a.skipped(android, lane.name, n) }, w.rankRefresh)
			} else {
				periodic(ctx, lane.period, lane.run, func(n uint64) { a.skipped(android, lane.name, n) })
			}
		}()
	}
	defer func() { cancel(); lanes.Wait() }()
	periodic(ctx, config.Period(settings.OverviewSeconds), func() {
		started := time.Now()
		a.beginTiming(android, "overview", started)
		if e = android.Verify(ctx); e != nil {
			a.workerError(android, e)
			cancel()
			return
		}
		b, err := android.Client.Shell(ctx, android.Serial, "cat", "/proc/meminfo")
		var overview memory.Overview
		if err == nil {
			overview, err = memory.Meminfo(string(b))
		}
		finished := time.Now()
		sample := store.Sample{Device: id.ID, User: id.User, Session: id.Session, Started: started, Completed: finished, Status: "valid"}
		if err != nil {
			sample.Status = "error"
		} else {
			sample.Total = &overview.Total
			sample.Value = overview.Available
		}
		if e = a.writeSample(ctx, sample); e != nil {
			a.executor.Emergency.Store(true)
			err = fmt.Errorf("歷史寫入失敗，停止功能已鎖定：%w", e)
		}
		a.mu.Lock()
		v = a.views[android.Serial]
		if a.workers[android.Serial].android == android && v.Identity.Session == id.Session {
			v.Error = ""
			if err == nil {
				v.Started = started
				v.At = finished
				v.Overview = overview
			} else {
				v.Error = "目前顯示舊值；" + err.Error()
			}
			a.views[android.Serial] = v
		}
		a.mu.Unlock()
		a.updateTiming(android, "overview", sample.Status, finished)
		a.observeGame(ctx, android)
		a.evaluateRules(ctx, android)
		a.publish()
	}, func(n uint64) { a.skipped(android, "overview", n) })
}

func (a *Application) sampleApps(ctx context.Context, android *device.Android) {
	id := android.Identity
	a.mu.Lock()
	packages := append([]string(nil), a.settings.Tracked[scope(id)]...)
	packages = append(packages, a.settings.Protected[scope(id)]...)
	rules := a.settings.Rules[scope(id)]
	packages = append(packages, rules.Allowed...)
	for p := range rules.Thresholds {
		packages = append(packages, p)
	}
	a.mu.Unlock()
	if a.games != nil {
		for _, g := range a.games.Snapshot() {
			if g.Device == id.ID && g.User == id.User && g.Current != nil && g.Current.Status == "active" {
				packages = append(packages, g.Current.Package)
			}
		}
	}
	seen := map[string]bool{}
	var readings []device.AppReading
	var samples []store.Sample
	flush := func() {
		if len(samples) == 0 {
			return
		}
		if err := a.writeSamples(ctx, samples); err != nil {
			a.executor.Emergency.Store(true)
			a.messageError(fmt.Errorf("App 歷史批次未保存，保留即時資料：%w", err))
		}
		samples = nil
	}
	// A single batch cannot monopolize the device indefinitely. Late work is skipped.
	batch, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for _, pkg := range packages {
		if seen[pkg] {
			continue
		}
		seen[pkg] = true
		r := device.AppReading{Package: pkg, Started: time.Now(), Status: "gap", Detail: "本輪工作超時，未補送積壓採樣"}
		if batch.Err() == nil {
			query, done := context.WithTimeout(batch, 10*time.Second)
			r = android.AppMemory(query, pkg)
			done()
		}
		if r.Completed.IsZero() {
			r.Completed = time.Now()
		}
		s := store.Sample{Device: id.ID, User: id.User, Session: id.Session, Package: pkg, Started: r.Started, Completed: r.Completed, Value: r.PSS, Status: r.Status}
		samples = append(samples, s)
		if len(samples) == 100 {
			flush()
		}
		readings = append(readings, r)
		a.observeGameProcesses(ctx, android, r)
	}
	flush()
	a.mu.Lock()
	v := a.views[android.Serial]
	if a.workers[android.Serial].android == android && v.Identity.Session == id.Session {
		v.Apps = readings
		a.views[android.Serial] = v
	}
	a.mu.Unlock()
	a.evaluateRules(ctx, android)
	a.publish()
}
func (a *Application) workerError(android *device.Android, e error) {
	a.mu.Lock()
	serial := android.Serial
	if a.workers[serial].android != android {
		a.mu.Unlock()
		return
	}
	v := a.views[serial]
	v.Error = e.Error()
	v.Selected = false
	a.views[serial] = v
	a.workers[serial].cancel()
	delete(a.workers, serial)
	a.mu.Unlock()
	a.publish()
}
func (a *Application) stopWorkers() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.resumeBlocked = true
	a.invalidateBrowsersLocked("設定已變更，請重新開啟裝置並核對身分")
	for serial, w := range a.workers {
		w.cancel()
		delete(a.workers, serial)
		v := a.views[serial]
		v.Selected = false
		a.views[serial] = v
	}
}
func (a *Application) Close() error {
	a.executor.Emergency.Store(true)
	a.cancel()
	a.wg.Wait()
	if a.db != nil {
		return a.db.Close()
	}
	return nil
}
