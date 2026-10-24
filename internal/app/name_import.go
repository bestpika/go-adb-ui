package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"github.com/bestpika/go-adb-ui/internal/device"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (a *Application) catalogIndexLocked() map[string]catalog.Entry {
	index := map[string]catalog.Entry{}
	for _, e := range a.features.Catalog.Entries {
		index[catalog.Key(e.ID, e.Locale)] = e
	}
	return index
}
func (a *Application) decorateImportedLocked(v *View) {
	for _, e := range a.importedNames.Entries {
		if n, ok := v.Names[e.Package]; ok {
			n.Imported = e.Name
			n.Icon = bytes.Clone(e.Icon)
			n.At = a.importedNames.At
			v.Names[e.Package] = n
		}
	}
}
func (a *Application) loadImportedNames() {
	var d appname.ImportedDocument
	err := a.db.ImportedNames(a.ctx, appname.ImportMaxBytes, &d)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err == nil {
		err = appname.ValidateImported(d)
	}
	if err != nil {
		a.features.CatalogError = "HTML 名稱圖示讀取失敗，未套用"
		return
	}
	a.importedNames = d
	a.features.ImportCount = len(d.Entries)
}

func (a *Application) prepareNameImport(c Command) (result error) {
	a.mu.Lock()
	a.features.ImportRevision++
	a.features.CatalogError = ""
	a.mu.Unlock()
	defer func() {
		if result != nil {
			a.mu.Lock()
			a.features.ImportBusy = false
			a.features.CatalogError = "匯入預覽失敗：" + result.Error()
			a.mu.Unlock()
			a.publish()
		}
	}()
	if a.databaseFailed() {
		return fmt.Errorf("資料庫不可用，不能匯入")
	}
	p := a.beginFeature("name-import")
	var target *device.Android
	parent := a.ctx
	if c.Kind == "prepare-device-name-import" {
		var err error
		target, parent, err = a.readTarget(c.Serial)
		if err != nil {
			a.featureCommand(Command{Kind: "cancel-feature"})
			return err
		}
		a.mu.Lock()
		p.Client = target.Client
		p.Identity = target.Identity
		p.Connection = a.views[c.Serial].Connection
		a.mu.Unlock()
	}
	ctx, cancel := context.WithTimeout(parent, 60*time.Second)
	a.mu.Lock()
	a.features.importCancel = cancel
	a.features.ImportBusy = true
	a.features.CatalogError = ""
	a.wg.Add(1)
	a.mu.Unlock()
	a.publish()
	go func() {
		defer a.wg.Done()
		defer cancel()
		defer func() {
			a.mu.Lock()
			if a.features.preparing == p.Token {
				a.features.ImportBusy = false
				a.features.importCancel = nil
			}
			a.mu.Unlock()
			a.publish()
		}()
		var d appname.ImportedDocument
		var err error
		if target != nil {
			var raw []byte
			if err = target.VerifyBatch(ctx); err == nil {
				raw, err = target.Client.ReadExportHTML(ctx, target.Serial, target.Identity.User, c.Text)
			}
			if err == nil {
				err = target.VerifyBatch(ctx)
			}
			if err == nil {
				d, err = appname.ParseHTMLContext(ctx, bytes.NewReader(raw))
			}
		} else {
			if !filepath.IsAbs(c.Text) || !strings.EqualFold(filepath.Ext(c.Text), ".html") {
				err = fmt.Errorf("請選擇 HTML 完整路徑")
			} else {
				var f *os.File
				f, err = os.Open(c.Text)
				if err == nil {
					info, e := f.Stat()
					if e != nil || !info.Mode().IsRegular() || info.Size() > appname.ImportMaxBytes {
						err = fmt.Errorf("HTML 不是一般檔案或超過 32 MiB")
					} else {
						d, err = appname.ParseHTMLContext(ctx, f)
					}
					f.Close()
				}
			}
		}
		if err == nil {
			err = appname.ValidateImported(d)
		}
		if err != nil {
			a.mu.Lock()
			if a.features.preparing == p.Token {
				a.features.preparing = ""
				a.features.ImportBusy = false
				a.features.importCancel = nil
				a.features.CatalogError = "匯入預覽失敗：" + err.Error()
			}
			a.mu.Unlock()
			a.publish()
			return
		}
		p.Imported = &d
		p.ImportPreview = d.Entries
		p.Title = "確認匯入 HTML 名稱與圖示"
		a.mu.Lock()
		old := map[string]bool{}
		for _, e := range a.importedNames.Entries {
			old[e.Package] = true
		}
		a.mu.Unlock()
		added, updated, missing := 0, 0, 0
		for _, e := range d.Entries {
			if old[e.Package] {
				updated++
			} else {
				added++
			}
			if e.Name == "" {
				missing++
			}
		}
		p.Lines = []string{fmt.Sprintf("共 %d 個 App；新增 %d、更新 %d、只有套件 ID %d。", len(d.Entries), added, updated, missing), "僅保存名稱與 64×64 圖示；既有自訂名稱不覆寫。HTML 的安裝、啟停與系統狀態不作為手機證據。", "同套件更新；本次沒有的既有匯入項目保留。圖示不會上傳 GitHub，不執行腳本或連結。"}
		err = a.showFeature(p)
		if err != nil {
			a.messageError(err)
		} else {
			a.publish()
		}
	}()
	return nil
}
func (a *Application) confirmNameImport(p *featureProof) error {
	if p.Imported == nil {
		return fmt.Errorf("匯入預覽已失效")
	}
	if p.Client != nil {
		target, parent, err := a.readTarget(p.Identity.Serial)
		if err != nil || target.Client != p.Client || target.Identity != p.Identity {
			return fmt.Errorf("來源裝置已變更，請重新取得預覽")
		}
		ctx, cancel := context.WithTimeout(parent, 15*time.Second)
		defer cancel()
		if err := target.VerifyBatch(ctx); err != nil {
			return fmt.Errorf("來源裝置確認失敗：%w", err)
		}
		a.mu.Lock()
		v := a.views[p.Identity.Serial]
		live := a.client == p.Client && v.Connection == p.Connection && v.Identity == p.Identity && v.Opened && v.BrowseStatus != "closing"
		a.mu.Unlock()
		if !live {
			return fmt.Errorf("來源裝置已變更，請重新取得預覽")
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing != nil || a.rebuilding || a.db == nil {
		return fmt.Errorf("資料庫或程式狀態已變更")
	}
	if p.Client != nil {
		v := a.views[p.Identity.Serial]
		if a.client != p.Client || v.Connection != p.Connection || v.Identity != p.Identity || !v.Opened || v.BrowseStatus == "closing" {
			return fmt.Errorf("來源裝置已變更，未保存匯入")
		}
	}
	merged := mergeImported(a.importedNames, *p.Imported)
	merged.At = time.Now().UTC()
	if err := appname.ValidateImported(merged); err != nil {
		return err
	}
	if err := a.db.Put(a.ctx, "name-import", "all", merged); err != nil {
		return err
	}
	a.cancelNamesLocked()
	a.importedNames = merged
	a.features.ImportCount = len(merged.Entries)
	a.features.CatalogError = ""
	a.message = "HTML 名稱與圖示已保存；手機與自訂名稱未變更"
	return nil
}
func mergeImported(old, next appname.ImportedDocument) appname.ImportedDocument {
	m := map[string]appname.ImportedEntry{}
	for _, e := range old.Entries {
		m[e.Package] = e
	}
	for _, e := range next.Entries {
		if previous, ok := m[e.Package]; ok && e.Name == "" {
			e.Name = previous.Name
		}
		m[e.Package] = e
	}
	d := appname.ImportedDocument{Format: 1}
	for _, e := range m {
		d.Entries = append(d.Entries, e)
	}
	sort.Slice(d.Entries, func(i, j int) bool { return d.Entries[i].Package < d.Entries[j].Package })
	return d
}
