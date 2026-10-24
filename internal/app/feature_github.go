package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/catalog"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/credential"
	"github.com/bestpika/go-adb-ui/internal/githubsync"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

func readProtectedPAT(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() > 65536 {
		return nil, fmt.Errorf("PAT 保護檔無效")
	}
	b, e := io.ReadAll(io.LimitReader(f, 65537))
	if e != nil || len(b) > 65536 {
		return nil, fmt.Errorf("PAT 保護檔無效")
	}
	return b, nil
}

type protectedPAT struct {
	Format            int
	Repo, File, Token string
}

func (a *Application) loadPAT() {
	b, e := readProtectedPAT(filepath.Join(a.directory, "github-pat.dpapi"))
	if e != nil {
		if !os.IsNotExist(e) {
			a.features.SyncDetail = "PAT 保護檔不可讀取，請重新設定"
		}
		return
	}
	if len(b) > 65536 {
		a.features.SyncDetail = "PAT 保護檔無效"
		return
	}
	plain, e := credential.Unprotect(b)
	if e != nil {
		a.features.SyncDetail = "PAT 無法由目前 Windows 帳號解開，請重新設定"
		return
	}
	defer clear(plain)
	var saved protectedPAT
	if json.Unmarshal(plain, &saved) != nil || saved.Format != 1 || saved.Token == "" || len(saved.Token) > 4096 || strings.ContainsAny(saved.Token, "\x00\r\n") || saved.Repo != a.settings.GitHubRepo || saved.File != a.settings.GitHubFile {
		a.features.SyncDetail = "PAT 保護檔與目前儲存庫／檔案設定不符或格式無效，請重新保存 PAT"
		return
	}
	a.features.token = saved.Token
	a.features.PATSet = a.features.token != ""
}
func (a *Application) saveGitHub(c Command) error {
	cfg := githubsync.Config{Repo: c.Repo, File: c.File}
	if !cfg.Valid() {
		return fmt.Errorf("GitHub 儲存庫或檔案路徑無效")
	}
	if c.Secret != "" {
		if len(c.Secret) > 4096 || strings.ContainsAny(c.Secret, "\x00\r\n") {
			return fmt.Errorf("PAT 格式無效")
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing != nil || a.ctx.Err() != nil {
		return fmt.Errorf("程式正在關閉，GitHub 設定未保存")
	}
	next := a.settings
	next.GitHubRepo, next.GitHubFile = cfg.Repo, cfg.File
	token := c.Secret
	if token == "" {
		token = a.features.token
	}
	var protected []byte
	if token != "" {
		plain, e := json.Marshal(protectedPAT{Format: 1, Repo: cfg.Repo, File: cfg.File, Token: token})
		if e != nil {
			return fmt.Errorf("PAT 保護資料無效")
		}
		protected, e = credential.Protect(plain)
		clear(plain)
		if e != nil {
			return e
		}
	}
	path := filepath.Join(a.directory, "github-pat.dpapi")
	var previous []byte
	previousExists := false
	if protected != nil {
		var e error
		previous, e = readProtectedPAT(path)
		if e != nil && !os.IsNotExist(e) {
			return fmt.Errorf("現有 PAT 保護檔不可讀取，未替換")
		}
		previousExists = e == nil
		if e = config.AtomicWrite(path, protected); e != nil {
			return fmt.Errorf("PAT 保護檔未保存")
		}
	}
	if e := a.saveSettingsLocked(next); e != nil {
		if protected != nil {
			var rollback error
			if previousExists {
				rollback = config.AtomicWrite(path, previous)
			} else {
				rollback = os.Remove(path)
			}
			if rollback != nil {
				a.features.token, a.features.PATSet = "", false
				return fmt.Errorf("GitHub 設定未保存，PAT 保護檔無法回復，請重新設定")
			}
		}
		return e
	}
	if a.features.syncCancel != nil {
		a.features.syncCancel()
	}
	a.features.syncCancel = nil
	a.features.syncGeneration = playstore.NewID()
	a.features.Confirmation = nil
	a.features.proof = nil
	a.features.preparing = ""
	if c.Secret != "" {
		a.features.token = c.Secret
		a.features.PATSet = true
	}
	a.settings = next
	a.features.SyncStatus = "idle"
	a.features.SyncDetail = "設定已保存，尚未驗證 GitHub 連線；先前同步已取消，已送出的遠端更新需重新讀回核對"
	return nil
}
func (a *Application) startupGitHub() {
	a.mu.Lock()
	ok := a.features.PATSet && (githubsync.Config{Repo: a.settings.GitHubRepo, File: a.settings.GitHubFile}).Valid()
	a.mu.Unlock()
	if ok {
		_ = a.downloadGitHub(false)
	}
}
func (a *Application) prepareGitHub() error { return a.downloadGitHub(true) }
func (a *Application) downloadGitHub(upload bool) error {
	a.mu.Lock()
	if a.features.SyncStatus == "running" || a.closing != nil || a.ctx.Err() != nil {
		a.mu.Unlock()
		return fmt.Errorf("同步尚在進行或程式正在關閉")
	}
	cfg := githubsync.Config{Repo: a.settings.GitHubRepo, File: a.settings.GitHubFile}
	token := a.features.token
	if !cfg.Valid() {
		a.mu.Unlock()
		return fmt.Errorf("GitHub 儲存庫或檔案路徑無效")
	}
	if token == "" {
		a.mu.Unlock()
		return fmt.Errorf("請先設定 PAT")
	}
	if a.smoke {
		a.mu.Unlock()
		return fmt.Errorf("隔離驗證不連線 GitHub")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	generation := playstore.NewID()
	factory := a.features.githubFactory
	a.features.syncGeneration = generation
	a.features.syncCancel = cancel
	a.features.SyncStatus = "running"
	a.features.SyncDetail = "下載並驗證名稱對照中"
	a.wg.Add(1)
	a.mu.Unlock()
	var proof *featureProof
	if upload {
		proof = a.beginFeature("github-sync")
	}
	go func() {
		defer a.wg.Done()
		defer cancel()
		client := githubsync.Client{Token: token}
		if factory != nil {
			client = factory(token)
			client.Token = token
		}
		remote, e := client.Read(ctx, cfg)
		a.mu.Lock()
		valid := a.features.syncGeneration == generation && a.closing == nil && ctx.Err() == nil
		a.mu.Unlock()
		if !valid {
			a.finishCanceledGitHub(generation)
			return
		}
		var merged catalog.Document
		var conflicts []catalog.Conflict
		if e == nil {
			merged, conflicts, e = a.mergeCatalog(ctx, remote.Document)
		}
		if e == nil && upload {
			if len(merged.LegacyAliases) != 0 {
				e = fmt.Errorf("請先在名稱對照確認舊別名，再重新同步")
			}
		}
		if e == nil && upload {
			proof.Config = cfg
			proof.GitHub = remote
			proof.Document = merged
			proof.Revision = featureRevision(merged)
			proof.Conflicts = conflicts
			proof.Title = "同步 App 名稱對照到 GitHub"
			proof.Lines = []string{"目標：" + cfg.Repo + " / " + remote.Branch + " / " + cfg.File, fmt.Sprintf("合併後 %d 筆；只上傳 ID、語系、名稱變體及個人別名。", len(merged.Entries)), "不包含手機識別、安裝歸屬、網址、logcat、圖示或 PAT。Repo 讀者可以看到別名，刪除後仍可能留在 Git 歷史。", "遠端變更不強制覆寫；內容相同不建立提交。"}
			e = a.showFeature(proof)
		}
		a.mu.Lock()
		if a.features.syncGeneration == generation {
			a.features.syncCancel = nil
			if e != nil {
				a.features.SyncStatus = "failed"
				a.features.SyncDetail = e.Error()
			} else {
				a.features.SyncStatus = "ready"
				a.features.SyncDetail = fmt.Sprintf("已下載合併 %d 筆，別名衝突 %d 筆；尚未上傳", len(merged.Entries), len(conflicts))
			}
		}
		a.mu.Unlock()
		a.publish()
	}()
	return nil
}
func (a *Application) uploadGitHub(p *featureProof, choices map[string]bool) error {
	d, err := catalog.Normalize(p.Document)
	if err != nil {
		return err
	}
	for _, c := range p.Conflicts {
		selected := 0
		for _, value := range catalog.ConflictOptions(c) {
			if choices[catalog.ConflictKey(c, value)] {
				selected++
				d, err = catalog.SetAlias(d, c.ID, value)
				if err != nil {
					return err
				}
			}
		}
		if selected > 1 {
			return fmt.Errorf("同一 App 只能採用一個自訂名稱，請重新同步確認")
		}
	}
	a.mu.Lock()
	if featureRevision(a.features.Catalog) != p.Revision || a.settings.GitHubRepo != p.Config.Repo || a.settings.GitHubFile != p.Config.File || a.closing != nil {
		a.mu.Unlock()
		return fmt.Errorf("本機資料或同步設定已變更，請重新同步")
	}
	token := a.features.token
	if a.features.SyncStatus == "running" {
		a.mu.Unlock()
		return fmt.Errorf("同步進行中")
	}
	a.features.SyncStatus = "running"
	a.features.SyncDetail = "上傳指定快照中"
	factory := a.features.githubFactory
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	a.features.syncCancel = cancel
	generation := playstore.NewID()
	a.features.syncGeneration = generation
	a.wg.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.wg.Done()
		defer cancel()
		client := githubsync.Client{Token: token}
		if factory != nil {
			client = factory(token)
			client.Token = token
		}
		local, _ := catalog.Wire(d)
		remote, _ := catalog.Wire(p.GitHub.Document)
		var e error
		detail := "內容相同，未建立 GitHub 提交"
		if string(local) != string(remote) || !p.GitHub.Exists {
			e = client.Write(ctx, p.Config, p.GitHub, d)
			detail = "名稱對照已同步"
			if e != nil {
				// An interrupted PUT may have committed. Read back once; never resend blindly.
				if ctx.Err() == nil {
					if check, readErr := client.Read(ctx, p.Config); readErr == nil {
						b, _ := catalog.Wire(check.Document)
						if string(b) == string(local) {
							e = nil
						}
					}
				}
			}
		}
		a.mu.Lock()
		valid := a.features.syncGeneration == generation && a.closing == nil && ctx.Err() == nil
		a.mu.Unlock()
		if valid && e == nil {
			select {
			case a.features.catalogWrite <- struct{}{}:
				a.mu.Lock()
				unchanged := featureRevision(a.features.Catalog) == p.Revision
				db := a.db
				a.mu.Unlock()
				if unchanged && db != nil {
					e = db.Put(ctx, "catalog", "all", d)
					if e == nil {
						a.mu.Lock()
						a.features.Catalog = d
						a.mu.Unlock()
					}
				} else {
					detail += "；本機資料已更新，請再同步"
				}
				<-a.features.catalogWrite
			case <-ctx.Done():
				e = ctx.Err()
			}
		}
		a.mu.Lock()
		if a.features.syncGeneration == generation {
			a.features.syncCancel = nil
			if e != nil || !valid {
				a.features.SyncStatus = "failed"
				a.features.SyncDetail = "同步未確認，請重新讀取後再同步"
				if e != nil && ctx.Err() == nil {
					a.features.SyncDetail = e.Error()
				}
			} else {
				a.features.SyncStatus = "ready"
				a.features.SyncDetail = detail
			}
		}
		a.mu.Unlock()
		a.publish()
	}()
	return nil
}
