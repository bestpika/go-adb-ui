package store

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"time"
)

// Additive guards avoid rebuilding or discarding legacy evidence. Existing
// records remain readable; all future inserts/updates must satisfy the guards.
const migration2 = `
CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied INTEGER NOT NULL, checksum TEXT NOT NULL);
CREATE INDEX events_decisions ON events(device,user_id,package,at);
CREATE INDEX events_pending ON events(kind,result,at);
CREATE TRIGGER samples_guard BEFORE INSERT ON samples BEGIN
 SELECT CASE WHEN NEW.user_id<0 OR NEW.total<0 OR NEW.value<0 OR length(NEW.device)=0 OR length(NEW.session)=0 OR length(NEW.status)=0 THEN RAISE(ABORT,'invalid sample') END;
END;
CREATE TRIGGER records_insert_guard BEFORE INSERT ON records BEGIN
 SELECT CASE WHEN length(NEW.kind)=0 OR length(NEW.key)=0 OR NOT json_valid(NEW.payload) THEN RAISE(ABORT,'invalid record') END;
 SELECT CASE WHEN NEW.kind='store-operation' AND (
 json_extract(NEW.payload,'$.ID') IS NOT NEW.key OR
 json_extract(NEW.payload,'$.Original') NOT IN (0,1) OR
 json_extract(NEW.payload,'$.Original') IS NULL OR
 json_extract(NEW.payload,'$.User') IS NULL OR
 json_extract(NEW.payload,'$.User')<0 OR
 coalesce(length(json_extract(NEW.payload,'$.Device')),0)=0 OR
 coalesce(length(json_extract(NEW.payload,'$.Install')),0)=0 OR
 coalesce(length(json_extract(NEW.payload,'$.Session')),0)=0 OR
 json_extract(NEW.payload,'$.Status') NOT IN ('prepared','unknown','disabled','restoring','restored','aborted') OR
 json_extract(NEW.payload,'$.Status') IS NULL)
 THEN RAISE(ABORT,'invalid store evidence') END;
 SELECT CASE WHEN NEW.kind='store-operation' AND json_extract(NEW.payload,'$.Status') NOT IN ('restored','aborted') AND EXISTS(
 SELECT 1 FROM records WHERE kind='store-operation' AND key<>NEW.key AND json_extract(payload,'$.Device')=json_extract(NEW.payload,'$.Device') AND json_extract(payload,'$.User')=json_extract(NEW.payload,'$.User') AND json_extract(payload,'$.Status') NOT IN ('restored','aborted')) THEN RAISE(ABORT,'pending store conflict') END;
END;
CREATE TRIGGER records_update_guard BEFORE UPDATE ON records BEGIN
 SELECT CASE WHEN NOT json_valid(NEW.payload) THEN RAISE(ABORT,'invalid record') END;
 SELECT CASE WHEN OLD.kind='store-operation' AND (
 json_extract(OLD.payload,'$.ID') IS NOT json_extract(NEW.payload,'$.ID') OR
 json_extract(OLD.payload,'$.Device') IS NOT json_extract(NEW.payload,'$.Device') OR
 json_extract(OLD.payload,'$.User') IS NOT json_extract(NEW.payload,'$.User') OR
 json_extract(OLD.payload,'$.Original') IS NOT json_extract(NEW.payload,'$.Original') OR
 json_extract(OLD.payload,'$.Install') IS NOT json_extract(NEW.payload,'$.Install') OR
 json_extract(OLD.payload,'$.Session') IS NOT json_extract(NEW.payload,'$.Session') OR
 json_extract(OLD.payload,'$.Game') IS NOT json_extract(NEW.payload,'$.Game') OR
 json_extract(OLD.payload,'$.At') IS NOT json_extract(NEW.payload,'$.At')) THEN RAISE(ABORT,'store identity changed') END;
END;
PRAGMA user_version=2;
`

func migrate(db *sql.DB, path string, fresh bool, space func(string) (uint64, error)) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == schema {
		return nil
	}
	if version != 1 {
		return fmt.Errorf("無可用的資料庫升級路徑")
	}
	if !fresh {
		// A single fixed backup per source schema bounds accumulation. A leftover
		// backup is never silently overwritten, including after an interrupted run.
		backup := path + ".migration-1.db"
		if _, err := os.Lstat(backup); !os.IsNotExist(err) {
			return fmt.Errorf("遷移備份已存在或無法檢查，保留原件並停止")
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		free, err := space(path)
		if err != nil {
			return err
		}
		if free < uint64(info.Size())*2+(16<<20) {
			return fmt.Errorf("資料庫升級備份空間不足")
		}
		if _, err = db.Exec("VACUUM INTO ?", backup); err != nil {
			return fmt.Errorf("建立遷移備份：%w", err)
		}
		f, err := os.OpenFile(backup, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		err = f.Sync()
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(migration2); err != nil {
		return err
	}
	checksum := fmt.Sprintf("%x", sha256.Sum256([]byte(migration2)))
	if _, err = tx.Exec("INSERT INTO schema_migrations VALUES(2,?,?,?)", "新增完整性防護與查詢索引", time.Now().UTC().UnixMilli(), checksum); err != nil {
		return err
	}
	return tx.Commit()
}
