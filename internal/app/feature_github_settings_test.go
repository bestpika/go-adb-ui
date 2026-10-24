package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/credential"
)

func TestGitHubSettingsFailureKeepsProtectedPATAndTarget(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows DPAPI 儲存驗證")
	}
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "new", true: "replace"}[existing], func(t *testing.T) {
			dir := t.TempDir()
			a, e := Open(dir, true)
			if e != nil {
				t.Fatal(e)
			}
			t.Cleanup(func() { _ = a.Close() })
			path := filepath.Join(dir, "github-pat.dpapi")
			var original []byte
			if existing {
				original, e = credential.Protect([]byte("PRIVATE_OLD_FIXTURE"))
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(path, original, 0600); e != nil {
					t.Fatal(e)
				}
			}
			a.mu.Lock()
			a.settings.GitHubRepo = "old/repo"
			a.settings.GitHubFile = "old.json"
			if existing {
				a.features.token = "PRIVATE_OLD_FIXTURE"
				a.features.PATSet = true
			}
			a.mu.Unlock()
			if e = os.Mkdir(filepath.Join(dir, "settings.json"), 0700); e != nil {
				t.Fatal(e)
			}
			e = a.saveGitHub(Command{Repo: "new/repo", File: "new.json", Secret: "PRIVATE_NEW_FIXTURE"})
			if e == nil {
				t.Fatal("blocked settings must fail")
			}
			if strings.Contains(e.Error(), "PRIVATE_") {
				t.Fatal("secret in error")
			}
			a.mu.Lock()
			repo, file, token, set := a.settings.GitHubRepo, a.settings.GitHubFile, a.features.token, a.features.PATSet
			a.mu.Unlock()
			if repo != "old/repo" || file != "old.json" || set != existing || existing && token != "PRIVATE_OLD_FIXTURE" || !existing && token != "" {
				t.Fatal("failed save changed active configuration")
			}
			current, e := os.ReadFile(path)
			if existing {
				if e != nil || !bytes.Equal(current, original) {
					t.Fatal("old protected PAT not restored")
				}
			} else if !os.IsNotExist(e) {
				t.Fatal("new protected PAT should be removed after failed save")
			}
		})
	}
}

func TestGitHubSettingsChangeCancelsOldWorkWithoutStuckStatus(t *testing.T) {
	a, e := Open(t.TempDir(), true)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	var canceled atomic.Bool
	a.mu.Lock()
	a.features.SyncStatus = "running"
	a.features.syncGeneration = "old"
	a.features.syncCancel = func() { canceled.Store(true) }
	a.mu.Unlock()
	if e = a.saveGitHub(Command{Repo: "owner/repo", File: "app-names.json"}); e != nil {
		t.Fatal(e)
	}
	a.mu.Lock()
	status, generation, cancel := a.features.SyncStatus, a.features.syncGeneration, a.features.syncCancel
	a.mu.Unlock()
	if !canceled.Load() || status == "running" || generation == "old" || cancel != nil {
		t.Fatal("settings change left stale running work")
	}
	if _, e = readProtectedPAT(filepath.Join(a.directory, "missing")); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}

func TestProtectedPATIsBoundToSavedRepositoryAndFile(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows DPAPI 儲存驗證")
	}
	for _, tc := range []struct {
		name, repo, file string
		want             bool
	}{
		{"matching", "owner/repo", "names.json", true},
		{"repository_changed", "other/repo", "names.json", false},
		{"file_changed", "owner/repo", "other.json", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s := config.Default()
			s.GitHubRepo, s.GitHubFile = tc.repo, tc.file
			if e := config.Save(filepath.Join(dir, "settings.json"), s); e != nil {
				t.Fatal(e)
			}
			plain, e := json.Marshal(protectedPAT{Format: 1, Repo: "owner/repo", File: "names.json", Token: "PRIVATE_BOUND_FIXTURE"})
			if e != nil {
				t.Fatal(e)
			}
			cipher, e := credential.Protect(plain)
			clear(plain)
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(dir, "github-pat.dpapi"), cipher, 0600); e != nil {
				t.Fatal(e)
			}
			a, e := Open(dir, true)
			if e != nil {
				t.Fatal(e)
			}
			defer a.Close()
			a.mu.Lock()
			set, token := a.features.PATSet, a.features.token
			a.mu.Unlock()
			if set != tc.want || set && token != "PRIVATE_BOUND_FIXTURE" || !set && token != "" {
				t.Fatal("PAT binding was not enforced")
			}
		})
	}
}
