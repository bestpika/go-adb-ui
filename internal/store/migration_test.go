package store

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func legacyDatabase(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "舊資料 # 1.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`DROP TRIGGER store_installation_update_guard; DROP TRIGGER store_action_insert_guard; DROP TRIGGER store_action_update_guard; DROP TRIGGER store_delete_guard; DROP TRIGGER samples_guard; DROP TRIGGER records_insert_guard; DROP TRIGGER records_update_guard; DROP TRIGGER store_origin_insert_guard; DROP TRIGGER store_origin_update_guard; DROP TRIGGER app_control_insert_guard; DROP TRIGGER app_control_update_guard; DROP TRIGGER app_control_delete_guard; DROP TABLE launch_events; DROP TABLE schema_migrations; DROP INDEX events_decisions; DROP INDEX events_pending; PRAGMA user_version=1; INSERT INTO records VALUES('legacy','proof','{"original":0}');`)
	if err != nil {
		t.Fatal(err)
	}
	return db, path
}

func TestMigrationBackupAndGuards(t *testing.T) {
	db, path := legacyDatabase(t)
	if err := migrate(db, path, false, func(string) (uint64, error) { return 1 << 40, nil }); err != nil {
		t.Fatal(err)
	}
	backup, err := sql.Open("sqlite", path+".migration-1.db")
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	var version int
	if err = backup.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 1 {
		t.Fatalf("backup version %d: %v", version, err)
	}
	var payload string
	if err = backup.QueryRow("SELECT payload FROM records WHERE kind='legacy'").Scan(&payload); err != nil || payload != `{"original":0}` {
		t.Fatal(payload, err)
	}
	for _, q := range []string{
		`INSERT INTO samples VALUES(1,'d',-1,'s','',0,0,NULL,NULL,'error')`,
		`INSERT INTO samples VALUES(1,'d',0,'s','',0,0,NULL,-1,'valid')`,
		`INSERT INTO records VALUES('x','bad','not-json')`,
		`INSERT INTO records VALUES('store-operation','bad','{}')`,
	} {
		if _, err = db.Exec(q); err == nil {
			t.Fatalf("accepted %s", q)
		}
	}
	if _, err = db.Exec(`INSERT INTO samples VALUES(1,'d',0,'s','',0,0,NULL,NULL,'error')`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO records VALUES('store-operation','a','{"ID":"a","Device":"d","User":0,"Original":0,"Install":"i","Session":"s","Status":"unknown"}')`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO records VALUES('store-operation','b','{"ID":"b","Device":"d","User":0,"Original":1,"Install":"i","Session":"s","Status":"prepared"}')`); err == nil {
		t.Fatal("accepted duplicate pending")
	}
	if _, err = db.Exec(`UPDATE records SET payload=json_set(payload,'$.Original',1) WHERE key='a'`); err == nil {
		t.Fatal("changed original")
	}
	if err = migrate(db, path, false, func(string) (uint64, error) { t.Fatal("repeat space probe"); return 0, nil }); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationPreflightAndRollback(t *testing.T) {
	for _, scenario := range []string{"space", "existing", "ddl"} {
		t.Run(scenario, func(t *testing.T) {
			db, path := legacyDatabase(t)
			free := uint64(1 << 40)
			switch scenario {
			case "space":
				free = 0
			case "existing":
				if err := os.WriteFile(path+".migration-1.db", []byte("user proof"), 0600); err != nil {
					t.Fatal(err)
				}
			case "ddl":
				if _, err := db.Exec("CREATE TABLE schema_migrations(x)"); err != nil {
					t.Fatal(err)
				}
			}
			if err := migrate(db, path, false, func(string) (uint64, error) { return free, nil }); err == nil {
				t.Fatal("migration unexpectedly succeeded")
			}
			var version int
			if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 1 {
				t.Fatal(version, err)
			}
			var payload string
			if err := db.QueryRow("SELECT payload FROM records WHERE kind='legacy'").Scan(&payload); err != nil {
				t.Fatal(err)
			}
			if scenario == "existing" {
				b, _ := os.ReadFile(path + ".migration-1.db")
				if string(b) != "user proof" {
					t.Fatal("backup overwritten")
				}
			}
		})
	}
}

func TestNewerSchemaNotDowngraded(t *testing.T) {
	db, path := legacyDatabase(t)
	if _, err := db.Exec("PRAGMA user_version=999"); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(path); err == nil {
		s.Close()
		t.Fatal("newer schema opened")
	}
	var version int
	if err := db.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&version); err != nil || version != 999 {
		t.Fatal(version, err)
	}
}

func TestSchema2UpgradePreservesLegacyAndPinsIndependentOrigin(t *testing.T) {
	db, path := legacyDatabase(t)
	if _, err := db.Exec(migration2); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO records VALUES('store-operation','old','{"ID":"old","Device":"old-device","User":0,"Original":0,"Install":"i","Session":"s","Game":"org.game","Status":"unknown"}')`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(db, path, false, func(string) (uint64, error) { return 1 << 40, nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".migration-2.db"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE records SET payload=json_set(payload,'$.Status','restored') WHERE key='old'`); err != nil {
		t.Fatal("舊紀錄仍可精確結案", err)
	}
	if _, err := db.Exec(`INSERT INTO records VALUES('store-operation','new','{"ID":"new","Device":"d","User":0,"Original":0,"Install":"i","Session":"s","Game":"","Origin":"independent","Status":"unknown"}')`); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`UPDATE records SET payload=json_remove(payload,'$.Origin') WHERE key='new'`,
		`UPDATE records SET payload=json_set(payload,'$.Origin','independent') WHERE key='old'`,
		`INSERT INTO records VALUES('store-operation','bad','{"ID":"bad","Device":"x","User":0,"Original":0,"Install":"i","Session":"s","Game":"org.game","Origin":"independent","Status":"prepared"}')`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Fatal("接受變更來源證據", q)
		}
	}
}
