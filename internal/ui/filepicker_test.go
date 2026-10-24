package ui

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/x/explorer"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

type pickedFile struct {
	path     string
	closed   bool
	closeErr error
}

func (f *pickedFile) Read([]byte) (int, error) { return 0, io.EOF }
func (f *pickedFile) Close() error             { f.closed = true; return f.closeErr }
func (f *pickedFile) Name() string             { return f.path }

func TestSelectedExecutableClosesEveryFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "中文 空白路徑")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "adb.exe")
	if err := os.WriteFile(path, []byte("not executable; never run"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path              string
		openErr, closeErr error
		valid             bool
	}{{path, nil, nil, true}, {path, explorer.ErrUserDecline, nil, false}, {path, errors.New("選檔錯誤"), nil, false}, {path, nil, errors.New("關閉錯誤"), false}, {dir, nil, nil, false}, {"adb.exe", nil, nil, false}, {filepath.Join(dir, "missing.exe"), nil, nil, false}} {
		f := &pickedFile{path: tc.path, closeErr: tc.closeErr}
		got, err := selectedExecutable(f, tc.openErr)
		if !f.closed || (err == nil) != tc.valid || (tc.valid && got != path) || (!tc.valid && got != "") {
			t.Fatal(tc, got, err, f.closed)
		}
	}
	if _, err := selectedExecutable(nil, explorer.ErrUserDecline); !errors.Is(err, explorer.ErrUserDecline) {
		t.Fatal(err)
	}
	if _, err := selectedExecutable(nil, nil); err == nil {
		t.Fatal("接受空檔案")
	}
}

func TestFileSelectionOnlyUpdatesTargetEditor(t *testing.T) {
	u := Window{pickResults: make(chan pickResult, 1)}
	u.adb.SetText("old adb")
	u.importLocalPath.SetText("old html")
	path := filepath.Join(t.TempDir(), "apps.html")
	// Service is nil: successful selection must not validate, save or execute.
	u.pickResults <- pickResult{tool: "html", path: path, original: "old html"}
	u.receiveFileSelection()
	if u.adb.Text() != "old adb" || u.importLocalPath.Text() != path {
		t.Fatal("改錯路徑")
	}
	u.pickResults <- pickResult{tool: "adb", path: filepath.Join(t.TempDir(), "adb.exe"), original: "before typing"}
	u.receiveFileSelection()
	if u.adb.Text() != "old adb" {
		t.Fatal("覆寫選檔期間已編輯欄位")
	}
	for _, r := range []pickResult{{tool: "adb", err: explorer.ErrUserDecline}, {tool: "adb", err: errors.New("失敗")}, {tool: "adb", path: path}} {
		u.pickResults <- r
		u.receiveFileSelection()
		if u.adb.Text() != "old adb" {
			t.Fatal("取消／錯誤仍改路徑")
		}
	}
	u.snapshot.Closing = &application.ClosingState{Phase: "restoring"}
	u.pickResults <- pickResult{tool: "adb", path: filepath.Join(t.TempDir(), "adb.exe")}
	u.receiveFileSelection()
	if u.adb.Text() != "old adb" {
		t.Fatal("關閉時套用晚到結果")
	}
}

func TestFileSelectionBoundedAndClosedResults(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	done := make(chan struct{})
	u := Window{pickDone: done, pickResults: make(chan pickResult, 1), pickFile: func() (string, error) { close(entered); <-release; return "", explorer.ErrUserDecline }}
	u.startFileSelection("adb")
	<-entered
	u.startFileSelection("html")
	if !u.pickBusy {
		t.Fatal("未限制選檔重入")
	}
	close(done)
	close(release)
	// An in-flight native dialog cannot mutate editors after the event loop exits.
	if u.adb.Text() != "" || u.importLocalPath.Text() != "" {
		t.Fatal("背景直接改 widgets")
	}
}
