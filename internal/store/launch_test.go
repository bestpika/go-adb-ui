package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLaunchHistoryQueryRetentionAndAppControlEvidence(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "history.db")
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	now := time.Now().UnixMilli()
	payload := func(source, uri string) json.RawMessage {
		b, _ := json.Marshal(map[string]any{"SourcePackage": source, "Candidates": []string{source}, "TargetPackage": "org.browser", "URI": uri})
		return b
	}
	items := []LaunchRecord{{Device: "one", User: 0, At: now, Track: "t", Fingerprint: "1", Payload: payload("org.source", "https://example.test/private")}, {Device: "one", User: 0, At: now, Track: "t", Fingerprint: "2", Payload: payload("org.other", "custom:private")}, {Device: "one", User: 10, At: now, Track: "u", Fingerprint: "3", Payload: payload("org.source", "https://example.test/other-user")}, {Device: "one", User: 0, At: time.Now().Add(-8 * 24 * time.Hour).UnixMilli(), Track: "old", Fingerprint: "4", Payload: payload("org.source", "old:record")}}
	if e = s.SaveLaunches(ctx, items); e != nil {
		t.Fatal(e)
	}
	if e = s.SaveLaunches(ctx, items); e != nil {
		t.Fatal(e)
	}
	rows, e := s.QueryLaunches(ctx, LaunchQuery{Device: "one", User: 0, Limit: 10, From: now - 1000, To: now + 1000, Text: "example.test", Packages: []string{"org.source"}})
	if e != nil || len(rows) != 1 {
		t.Fatal(rows, e)
	}
	if e = s.Cleanup(ctx, 7, 1<<30); e != nil {
		t.Fatal(e)
	}
	rows, e = s.Launches(ctx, "one", 0, 0, 10)
	if e != nil || len(rows) != 2 {
		t.Fatal("cleanup", len(rows), e)
	}
	op := map[string]any{"Format": 1, "ID": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "Device": "one", "Session": "s", "Package": "org.source", "Install": "i", "User": 0, "Original": 0, "At": time.Now().UTC(), "Status": "disabled"}
	if e = s.Put(ctx, "app-control", op["ID"].(string), op); e != nil {
		t.Fatal(e)
	}
	op["Original"] = 1
	if e = s.Put(ctx, "app-control", op["ID"].(string), op); e == nil {
		t.Fatal("original mutable")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	rows, e = s.Launches(ctx, "one", 0, 0, 10)
	if e != nil || len(rows) != 2 {
		t.Fatal("reopen", e)
	}
	if _, e = os.Stat(path); e != nil {
		t.Fatal(e)
	}
}

func TestSchema3UpgradeKeepsNamesAndCreatesSourceBackup(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "history.db")
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Put(ctx, "app_name", "old", map[string]any{"Package": "org.example.app", "Local": "原名", "Icon": []byte("not-name-data")}); e != nil {
		t.Fatal(e)
	}
	s.Close()
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`DROP TRIGGER store_installation_update_guard; DROP TRIGGER store_action_insert_guard; DROP TRIGGER store_action_update_guard; DROP TRIGGER store_delete_guard; DROP TABLE launch_events;DROP TRIGGER app_control_insert_guard;DROP TRIGGER app_control_update_guard;DROP TRIGGER app_control_delete_guard;DELETE FROM schema_migrations WHERE version>=4;PRAGMA user_version=3;`)
	db.Close()
	if e != nil {
		t.Fatal(e)
	}
	s, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if _, e = os.Stat(path + ".migration-3.db"); e != nil {
		t.Fatal(e)
	}
	names, e := s.NameRecords(ctx)
	if e != nil || len(names) != 1 {
		t.Fatal(names, e)
	}
	var n map[string]any
	if json.Unmarshal(names[0], &n) != nil || n["Local"] != "原名" || n["Icon"] != nil {
		t.Fatal("name metadata lost or icon leaked", n)
	}
	var version int
	if e = s.db.QueryRow(`PRAGMA user_version`).Scan(&version); e != nil || version != schema {
		t.Fatal(version, e)
	}
}

func TestAllScopeLaunchHistoryRetainsTargetsAndCursor(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	items := []LaunchRecord{{Device: "one", User: 0, At: 100, Track: "a", Fingerprint: "1", Payload: json.RawMessage(`{"URI":"custom:first"}`)}, {Device: "two", User: 10, At: 100, Track: "b", Fingerprint: "2", Payload: json.RawMessage(`{"URI":"custom:second"}`)}}
	if err = s.SaveLaunches(ctx, items); err != nil {
		t.Fatal(err)
	}
	q := LaunchQuery{AllScopes: true, From: 0, To: 200, Limit: 1}
	rows, err := s.QueryLaunches(ctx, q)
	if err != nil || len(rows) != 1 || rows[0].Device != "two" || rows[0].User != 10 {
		t.Fatal(rows, err)
	}
	q.Before = rows[0].ID
	rows, err = s.QueryLaunches(ctx, q)
	if err != nil || len(rows) != 1 || rows[0].Device != "one" || rows[0].User != 0 {
		t.Fatal(rows, err)
	}
	q.AllScopes = false
	if _, err = s.QueryLaunches(ctx, q); err == nil {
		t.Fatal("缺少範圍不可意外聚合")
	}
}

func TestSchema4UpgradeProtectsEnableEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`DROP TRIGGER store_installation_update_guard; DROP TRIGGER store_action_insert_guard; DROP TRIGGER store_action_update_guard; DROP TRIGGER store_delete_guard; DROP TRIGGER app_control_insert_guard; DROP TRIGGER app_control_update_guard; DROP TRIGGER app_control_delete_guard; DELETE FROM schema_migrations WHERE version>=5;` + migration4[strings.Index(migration4, "CREATE TRIGGER app_control_insert_guard"):])
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = os.Stat(path + ".migration-4.db"); err != nil {
		t.Fatal(err)
	}
	op := map[string]any{"Format": 1, "ID": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "Device": "d", "Session": "s", "Package": "org.example.app", "Install": "i", "User": 0, "Original": 3, "At": time.Now().UTC(), "Status": "unknown", "Action": "enable"}
	if err = s.Put(context.Background(), "app-control", op["ID"].(string), op); err != nil {
		t.Fatal(err)
	}
	op["Action"] = ""
	if err = s.Put(context.Background(), "app-control", op["ID"].(string), op); err == nil {
		t.Fatal("Action 不可改寫")
	}
	op["Action"], op["Status"] = "enable", "enabled"
	if err = s.Put(context.Background(), "app-control", op["ID"].(string), op); err != nil {
		t.Fatal(err)
	}
}

func TestSchema5UpgradeProtectsStoreEnableEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	oldInsert := migration2[strings.Index(migration2, "CREATE TRIGGER records_insert_guard"):strings.Index(migration2, "CREATE TRIGGER records_update_guard")]
	_, err = db.Exec(`DROP TRIGGER store_installation_update_guard; DROP TRIGGER store_action_insert_guard; DROP TRIGGER store_action_update_guard; DROP TRIGGER store_delete_guard; DROP TRIGGER records_insert_guard; DELETE FROM schema_migrations WHERE version>=6;` + oldInsert + `PRAGMA user_version=5;`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = os.Stat(path + ".migration-5.db"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	op := map[string]any{"Format": 1, "ID": "cccccccccccccccccccccccccccccccc", "Device": "d", "Session": "s", "Install": "i", "User": 0, "Original": 4, "At": time.Now().UTC(), "Origin": "independent", "Status": "unknown", "Action": "enable"}
	id := op["ID"].(string)
	if err = s.Put(ctx, "store-operation", id, op); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"Action", "Original", "Install"} {
		old := op[field]
		op[field] = "changed"
		if err = s.Put(ctx, "store-operation", id, op); err == nil {
			t.Fatal("固定證據不可改", field)
		}
		op[field] = old
	}
	other := "dddddddddddddddddddddddddddddddd"
	op["ID"] = other
	if err = s.Put(ctx, "store-operation", other, op); err == nil {
		t.Fatal("同範圍只能一筆未結案")
	}
	op["ID"], op["Status"] = id, "enabled"
	if err = s.Put(ctx, "store-operation", id, op); err != nil {
		t.Fatal(err)
	}
	op["ID"], op["Status"], op["Original"], op["Action"] = other, "prepared", 1, ""
	if err = s.Put(ctx, "store-operation", other, op); err != nil {
		t.Fatal("啟用已結案應可新增停用", err)
	}
}

func TestSchema6UpgradePreservesAndGuardsInstallationEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	id := "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	op := map[string]any{"Format": 1, "ID": id, "Device": "d", "Session": "s", "Install": "old", "User": 0, "Original": 0, "At": time.Now().UTC(), "Origin": "independent", "Status": "disabled"}
	if err := s.Put(ctx, "store-operation", id, op); err != nil {
		t.Fatal(err)
	}
	var original string
	if err := s.db.QueryRow("SELECT payload FROM records WHERE key=?", id).Scan(&original); err != nil {
		t.Fatal(err)
	}
	s.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("DROP TRIGGER store_installation_update_guard; DELETE FROM schema_migrations WHERE version=7; PRAGMA user_version=6;")
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := os.Stat(path + ".migration-6.db"); err != nil {
		t.Fatal(err)
	}
	var after string
	if err := s.db.QueryRow("SELECT payload FROM records WHERE key=?", id).Scan(&after); err != nil || after != original {
		t.Fatal("遷移不得補寫舊安裝資訊", after, original, err)
	}
	op["Installation"] = map[string]any{"CodePath": "path", "FirstInstallTime": "first", "Version": "1", "LastUpdateTime": "last", "UID": 10050}
	if err := s.Put(ctx, "store-operation", id, op); err == nil {
		t.Fatal("舊紀錄不得回填目前安裝資訊")
	}
	delete(op, "Installation")
	op["Status"], op["Detail"] = "aborted", "使用者確認安裝變更，僅結案不還原"
	if err := s.Put(ctx, "store-operation", id, op); err != nil {
		t.Fatal(err)
	}
	id = "ffffffffffffffffffffffffffffffff"
	op["ID"], op["Install"], op["Original"], op["Status"] = id, "new", 1, "prepared"
	op["Installation"] = map[string]any{"CodePath": "path", "FirstInstallTime": "first", "Version": "2", "LastUpdateTime": "last", "UID": 10050}
	if err := s.Put(ctx, "store-operation", id, op); err != nil {
		t.Fatal("新操作可存目前安裝資訊", err)
	}
	for _, change := range []any{nil, map[string]any{"CodePath": "changed"}} {
		op["Installation"] = change
		if err := s.Put(ctx, "store-operation", id, op); err == nil {
			t.Fatal("新紀錄安裝資訊不得刪除或改寫")
		}
	}
}
