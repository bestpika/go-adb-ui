package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/appcontrol"
	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/external"
	"github.com/bestpika/go-adb-ui/internal/githubsync"
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/store"
)

type FeatureConfirmation struct {
	Token, Kind, Title string
	Lines              []string
	Expires            time.Time
	Conflicts          []catalog.Conflict
	ImportPreview      []appname.ImportedEntry
}
type BatchResult struct{ Package, Status, Detail string }
type TraceView struct {
	Status, Detail  string
	QueryID, Filter string
	From, To        int64
	Hours           int
	Events          []external.Event
	Before          int64
	More            bool
	All             bool
	Packages        []string
}
type FeatureSnapshot struct {
	BatchSerial                          string
	BatchRunning                         bool
	Catalog                              catalog.Document
	CatalogError, SyncStatus, SyncDetail string
	PATSet                               bool
	ImportCount                          int
	ImportBusy                           bool
	ImportRevision                       uint64
	Confirmation                         *FeatureConfirmation
	Controls                             []appcontrol.Operation
	Batch                                []BatchResult
	Traces                               map[string]TraceView
	Scopes                               []store.LaunchScope
}
type featureProof struct {
	FeatureConfirmation
	Client          *adb.Client
	Identity        device.Identity
	Connection      string
	Packages        []string
	States          map[string]appcontrol.State
	Operations      map[string]string
	EnableChecks    map[string]bool
	All, Restore    bool
	Enable          bool
	Store           *StoreConfirmation
	GitHub          githubsync.Snapshot
	Config          githubsync.Config
	Document        catalog.Document
	Revision        string
	Imported        *appname.ImportedDocument
	RuleFingerprint string
}
type traceWorker struct {
	cancel     context.CancelFunc
	Identity   device.Identity
	Connection string
	Client     *adb.Client
	ID         string
	All        bool
	Packages   []string
}
type featureState struct {
	catalogInvalid bool
	controlCancel  context.CancelFunc
	controlProof   *featureProof
	FeatureSnapshot
	service        *appcontrol.Service
	proof          *featureProof
	preparing      string
	importCancel   context.CancelFunc
	token          string
	syncGeneration string
	syncCancel     context.CancelFunc
	githubFactory  func(string) githubsync.Client
	workers        map[string]*traceWorker
	catalogWrite   chan struct{}
}

func (a *Application) initFeatures() {
	a.features = featureState{FeatureSnapshot: FeatureSnapshot{Catalog: catalog.Document{Format: 2, Aliases: map[string]string{}, LegacyAliases: map[string][]string{}}, Traces: map[string]TraceView{}}, workers: map[string]*traceWorker{}, catalogWrite: make(chan struct{}, 1)}
	if a.db != nil {
		a.features.Scopes, _ = a.db.LaunchScopes(a.ctx)
	}
	a.features.service = &appcontrol.Service{Directory: filepath.Join(a.directory, "app-control"), Records: a.db}
	if a.db != nil {
		var d catalog.Document
		e := a.db.Get(a.ctx, "catalog", "all", &d)
		if e == nil {
			if d, e = catalog.Normalize(d); e == nil {
				a.features.Catalog = d
			} else {
				a.features.CatalogError = e.Error()
				a.features.catalogInvalid = true
			}
		} else if !errors.Is(e, sql.ErrNoRows) {
			a.features.CatalogError = "名稱帳本讀取失敗"
			a.features.catalogInvalid = true
		}
		if ops, e := a.features.service.Reconcile(a.ctx); e == nil {
			a.features.Controls = ops
		} else {
			a.features.CatalogError = "App 停用證據不可用：" + e.Error()
		}
	} else {
		a.features.service.Records = nil
	}
	if a.db != nil && !a.features.catalogInvalid {
		a.importLegacyAliases()
		a.importKnownNames()
		a.loadImportedNames()
	}
	a.loadPAT()
}
func (a *Application) featureSnapshotLocked() FeatureSnapshot {
	s := a.features.FeatureSnapshot
	s.Catalog = s.Catalog.Clone()
	s.Controls = slices.Clone(s.Controls)
	s.Batch = slices.Clone(s.Batch)
	s.Scopes = slices.Clone(s.Scopes)
	if s.Confirmation != nil {
		c := *s.Confirmation
		c.Lines = slices.Clone(c.Lines)
		c.Conflicts = slices.Clone(c.Conflicts)
		c.ImportPreview = slices.Clone(c.ImportPreview)
		for i := range c.ImportPreview {
			c.ImportPreview[i].Icon = slices.Clone(c.ImportPreview[i].Icon)
		}
		for i := range c.Conflicts {
			c.Conflicts[i].Options = slices.Clone(c.Conflicts[i].Options)
		}
		s.Confirmation = &c
	}
	s.Traces = map[string]TraceView{}
	for k, v := range a.features.Traces {
		v.Events = slices.Clone(v.Events)
		for i := range v.Events {
			v.Events[i].Candidates = slices.Clone(v.Events[i].Candidates)
		}
		v.Packages = slices.Clone(v.Packages)
		s.Traces[k] = v
	}
	return s
}
func sameConnection(a, b device.Identity) bool {
	return a.ID == b.ID && a.Boot == b.Boot && a.User == b.User && a.Serial == b.Serial && a.ID != ""
}
func (a *Application) syncFeaturesLocked() {
	if a.ctx == nil {
		return
	}
	if p := a.features.controlProof; p != nil {
		v := a.views[p.Identity.Serial]
		if a.closing != nil || a.rebuilding || a.ctx.Err() != nil || a.client != p.Client || v.Connection != p.Connection || v.BrowseStatus == "closing" || v.Identity.ID != "" && !sameConnection(v.Identity, p.Identity) {
			a.features.controlCancel()
		}
	}
	for serial, w := range a.features.workers {
		v := a.views[serial]
		if a.closing != nil || a.rebuilding || a.ctx.Err() != nil || v.Connection != w.Connection || a.client != w.Client || v.BrowseStatus == "closing" || v.Identity.ID != "" && !sameConnection(v.Identity, w.Identity) {
			w.cancel()
		}
	}
	if a.closing != nil || a.rebuilding || a.ctx.Err() != nil {
		if a.features.syncCancel != nil {
			a.features.syncCancel()
		}
		a.features.Confirmation = nil
		a.features.proof = nil
		a.features.preparing = ""
	}
}
func (a *Application) featureCommand(c Command) (bool, error) {
	switch c.Kind {
	case "prepare-root-memory", "prepare-rule-arm", "prepare-reclaim":
		return true, a.prepareAction(c)
	case "prepare-name-import", "prepare-device-name-import":
		return true, a.prepareNameImport(c)
	case "prepare-trace":
		return true, a.prepareTrace(c)
	case "stop-trace":
		a.mu.Lock()
		if w := a.features.workers[c.Serial]; w != nil {
			w.cancel()
		}
		a.mu.Unlock()
		return true, nil
	case "trace-history":
		return true, a.traceHistory(c)
	case "prepare-app-disable", "prepare-app-restore", "prepare-app-enable":
		return true, a.prepareAppControl(c)
	case "control-list":
		return true, a.saveControlList(c)
	case "confirm-feature":
		return true, a.confirmFeature(c)
	case "cancel-feature":
		a.mu.Lock()
		if a.features.importCancel != nil {
			a.features.importCancel()
			a.features.importCancel = nil
		}
		a.features.ImportBusy = false
		a.features.Confirmation = nil
		a.features.proof = nil
		a.features.preparing = ""
		a.mu.Unlock()
		return true, nil
	case "github-settings":
		return true, a.saveGitHub(c)
	case "prepare-github-sync":
		return true, a.prepareGitHub()
	case "catalog-alias":
		return true, a.catalogAlias(c)
	}
	return false, nil
}
func (a *Application) beginFeature(kind string) *featureProof {
	a.mu.Lock()
	a.rebuildConfirmation = nil
	a.mu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	id := playstore.NewID()
	if a.features.importCancel != nil {
		a.features.importCancel()
		a.features.importCancel = nil
	}
	a.features.ImportBusy = false
	a.features.preparing = id
	a.features.Confirmation = nil
	a.features.proof = nil
	a.stopConfirmation = nil
	a.storeConfirmation = nil
	a.tabConfirmation = nil
	a.toolConfirmation = nil
	a.wirelessConfirmation = nil
	return &featureProof{FeatureConfirmation: FeatureConfirmation{Token: id, Kind: kind, Expires: time.Now().Add(30 * time.Second)}}
}
func (a *Application) showFeature(p *featureProof) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.features.preparing != p.Token || a.closing != nil || a.ctx.Err() != nil {
		return context.Canceled
	}
	if p.Client != nil {
		v := a.views[p.Identity.Serial]
		if a.client != p.Client || v.Connection != p.Connection || !sameConnection(v.Identity, p.Identity) {
			return fmt.Errorf("連線身分已變更")
		}
	}
	p.Expires = time.Now().Add(30 * time.Second)
	if p.Kind == "github-sync" || p.Kind == "name-import" {
		p.Expires = time.Now().Add(5 * time.Minute)
	}
	a.features.proof = p
	a.features.ImportBusy = false
	c := p.FeatureConfirmation
	a.features.Confirmation = &c
	return nil
}
func (a *Application) confirmFeature(c Command) error {
	a.mu.Lock()
	p := a.features.proof
	a.features.proof = nil
	a.features.Confirmation = nil
	a.features.preparing = ""
	a.mu.Unlock()
	if p == nil || !c.Confirmed || c.Text != p.Token || !time.Now().Before(p.Expires) {
		return fmt.Errorf("確認已取消、過期或不符")
	}
	switch p.Kind {
	case "root-memory", "rule-arm", "reclaim":
		return a.confirmAction(p)
	case "name-import":
		return a.confirmNameImport(p)
	case "trace":
		return a.startTrace(p)
	case "app-control":
		return a.runAppControl(p)
	case "github-sync":
		return a.uploadGitHub(p, c.Choices)
	}
	return fmt.Errorf("確認類型無效")
}
func (a *Application) mergeCatalog(ctx context.Context, d catalog.Document) (catalog.Document, []catalog.Conflict, error) {
	select {
	case a.features.catalogWrite <- struct{}{}:
	case <-ctx.Done():
		return catalog.Document{}, nil, ctx.Err()
	}
	defer func() { <-a.features.catalogWrite }()
	a.mu.Lock()
	old := a.features.Catalog
	db := a.db
	invalid := a.features.catalogInvalid
	a.mu.Unlock()
	if db == nil || invalid {
		return old, nil, fmt.Errorf("名稱帳本資料庫不可用")
	}
	merged, conflicts, e := catalog.Merge(old, d)
	if e == nil {
		e = db.Put(ctx, "catalog", "all", merged)
	}
	a.mu.Lock()
	if e == nil {
		a.features.Catalog = merged
		a.features.CatalogError = ""
	} else {
		a.features.CatalogError = "名稱帳本未保存"
	}
	a.mu.Unlock()
	return merged, conflicts, e
}
func (a *Application) observeNames(ctx context.Context, ids []device.Installed, pkg string, labels map[string]string, local, play string) {
	if a.features.catalogWrite == nil {
		return
	}
	d := catalog.Document{Format: 1}
	entries := map[string]catalog.Entry{}
	add := func(v catalog.Entry) {
		appendNameEntry(entries, v)
	}
	for _, v := range ids {
		add(catalog.Entry{ID: v.Package, Locale: "und", Source: "手機觀察"})
	}
	for lang, name := range labels {
		add(catalog.Entry{ID: pkg, Locale: lang, Name: name, Source: "APK"})
	}
	if len(labels) == 0 && local != "" {
		add(catalog.Entry{ID: pkg, Locale: "und", Name: local, Source: "APK"})
	}
	if play != "" {
		add(catalog.Entry{ID: pkg, Locale: "zh-TW", Name: play, Source: "Play"})
	}
	for _, v := range entries {
		d.Entries = append(d.Entries, v)
	}
	if len(d.Entries) > 0 {
		_, _, e := a.mergeCatalog(ctx, d)
		if e != nil {
			a.mu.Lock()
			a.features.CatalogError = "名稱帳本未保存"
			a.mu.Unlock()
		}
	}
}
func (a *Application) catalogAlias(c Command) error {
	if (!adb.Package(c.Package) && c.Package != "android") || !catalog.Text(c.Text) {
		return fmt.Errorf("別名無效")
	}
	select {
	case a.features.catalogWrite <- struct{}{}:
	case <-a.ctx.Done():
		return a.ctx.Err()
	}
	defer func() { <-a.features.catalogWrite }()
	a.mu.Lock()
	d := a.features.Catalog.Clone()
	db := a.db
	invalid := a.features.catalogInvalid
	a.mu.Unlock()
	if db == nil || invalid {
		return fmt.Errorf("名稱帳本不可寫入，保留目前紀錄")
	}
	d, e := catalog.SetAlias(d, c.Package, c.Text)
	if e != nil {
		return e
	}
	if e = db.Put(a.ctx, "catalog", "all", d); e != nil {
		return e
	}
	a.mu.Lock()
	a.features.Catalog = d
	a.mu.Unlock()
	return nil
}
func featureRevision(d catalog.Document) string { b, _ := json.Marshal(d); return string(b) }
