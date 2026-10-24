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

const migration3 = `
CREATE TRIGGER store_origin_insert_guard BEFORE INSERT ON records WHEN NEW.kind='store-operation' BEGIN
 SELECT CASE WHEN coalesce(json_extract(NEW.payload,'$.Origin'),'') NOT IN ('','independent') OR
 (json_extract(NEW.payload,'$.Origin')='independent' AND coalesce(json_extract(NEW.payload,'$.Game'),'')<>'')
 THEN RAISE(ABORT,'invalid store origin') END;
END;
CREATE TRIGGER store_origin_update_guard BEFORE UPDATE ON records WHEN OLD.kind='store-operation' BEGIN
 SELECT CASE WHEN coalesce(json_extract(OLD.payload,'$.Origin'),'') IS NOT coalesce(json_extract(NEW.payload,'$.Origin'),'')
 THEN RAISE(ABORT,'store origin changed') END;
END;
PRAGMA user_version=3;
`

const migration4 = `
CREATE TABLE launch_events(id INTEGER PRIMARY KEY, device TEXT NOT NULL, user_id INTEGER NOT NULL, at INTEGER NOT NULL, track TEXT NOT NULL, fingerprint TEXT NOT NULL, payload BLOB NOT NULL CHECK(json_valid(payload)), UNIQUE(track,fingerprint));
CREATE INDEX launch_scope ON launch_events(device,user_id,at,id);
CREATE TRIGGER app_control_insert_guard BEFORE INSERT ON records WHEN NEW.kind='app-control' BEGIN
 SELECT CASE WHEN json_extract(NEW.payload,'$.Format') IS NOT 1 OR json_extract(NEW.payload,'$.ID') IS NOT NEW.key OR length(NEW.key)<>32 OR
 coalesce(json_extract(NEW.payload,'$.Device'),'')='' OR coalesce(json_extract(NEW.payload,'$.Session'),'')='' OR coalesce(json_extract(NEW.payload,'$.Package'),'')='' OR coalesce(json_extract(NEW.payload,'$.Install'),'')='' OR
 json_extract(NEW.payload,'$.User') IS NULL OR json_extract(NEW.payload,'$.User')<0 OR coalesce(json_extract(NEW.payload,'$.Original'),-1) NOT IN (0,1) OR json_extract(NEW.payload,'$.At') IS NULL OR
 coalesce(json_extract(NEW.payload,'$.Status'),'') NOT IN ('prepared','unknown','disabled','restoring','restored') THEN RAISE(ABORT,'invalid app control evidence') END;
END;
CREATE TRIGGER app_control_update_guard BEFORE UPDATE ON records WHEN OLD.kind='app-control' BEGIN
 SELECT CASE WHEN NEW.kind IS NOT OLD.kind OR NEW.key IS NOT OLD.key OR json_extract(NEW.payload,'$.Format') IS NOT json_extract(OLD.payload,'$.Format') OR
 json_extract(NEW.payload,'$.ID') IS NOT json_extract(OLD.payload,'$.ID') OR json_extract(NEW.payload,'$.Device') IS NOT json_extract(OLD.payload,'$.Device') OR
 json_extract(NEW.payload,'$.Session') IS NOT json_extract(OLD.payload,'$.Session') OR json_extract(NEW.payload,'$.Package') IS NOT json_extract(OLD.payload,'$.Package') OR
 json_extract(NEW.payload,'$.Install') IS NOT json_extract(OLD.payload,'$.Install') OR json_extract(NEW.payload,'$.User') IS NOT json_extract(OLD.payload,'$.User') OR
 json_extract(NEW.payload,'$.Original') IS NOT json_extract(OLD.payload,'$.Original') OR json_extract(NEW.payload,'$.At') IS NOT json_extract(OLD.payload,'$.At') OR
 coalesce(json_extract(NEW.payload,'$.Status'),'') NOT IN ('prepared','unknown','disabled','restoring','restored') THEN RAISE(ABORT,'app control evidence changed') END;
END;
CREATE TRIGGER app_control_delete_guard BEFORE DELETE ON records WHEN OLD.kind='app-control' AND json_extract(OLD.payload,'$.Status')<>'restored' BEGIN SELECT RAISE(ABORT,'app control evidence required'); END;
PRAGMA user_version=4;
`

const migration5 = `
DROP TRIGGER app_control_insert_guard;
DROP TRIGGER app_control_update_guard;
DROP TRIGGER app_control_delete_guard;
CREATE TRIGGER app_control_insert_guard BEFORE INSERT ON records WHEN NEW.kind='app-control' BEGIN
 SELECT CASE WHEN json_extract(NEW.payload,'$.Format') IS NOT 1 OR json_extract(NEW.payload,'$.ID') IS NOT NEW.key OR length(NEW.key)<>32 OR
 coalesce(json_extract(NEW.payload,'$.Device'),'')='' OR coalesce(json_extract(NEW.payload,'$.Session'),'')='' OR coalesce(json_extract(NEW.payload,'$.Package'),'')='' OR coalesce(json_extract(NEW.payload,'$.Install'),'')='' OR
 json_extract(NEW.payload,'$.User') IS NULL OR json_extract(NEW.payload,'$.User')<0 OR json_extract(NEW.payload,'$.At') IS NULL OR
 NOT ((coalesce(json_extract(NEW.payload,'$.Action'),'')='' AND coalesce(json_extract(NEW.payload,'$.Original'),-1) IN (0,1) AND coalesce(json_extract(NEW.payload,'$.Status'),'') IN ('prepared','unknown','disabled','restoring','restored')) OR
 (coalesce(json_extract(NEW.payload,'$.Action'),'')='enable' AND coalesce(json_extract(NEW.payload,'$.Original'),-1) IN (2,3,4) AND coalesce(json_extract(NEW.payload,'$.Status'),'') IN ('prepared','unknown','enabled','aborted')))
 THEN RAISE(ABORT,'invalid app control evidence') END;
END;
CREATE TRIGGER app_control_update_guard BEFORE UPDATE ON records WHEN OLD.kind='app-control' BEGIN
 SELECT CASE WHEN NEW.kind IS NOT OLD.kind OR NEW.key IS NOT OLD.key OR json_extract(NEW.payload,'$.Format') IS NOT json_extract(OLD.payload,'$.Format') OR
 json_extract(NEW.payload,'$.ID') IS NOT json_extract(OLD.payload,'$.ID') OR json_extract(NEW.payload,'$.Device') IS NOT json_extract(OLD.payload,'$.Device') OR
 json_extract(NEW.payload,'$.Session') IS NOT json_extract(OLD.payload,'$.Session') OR json_extract(NEW.payload,'$.Package') IS NOT json_extract(OLD.payload,'$.Package') OR
 json_extract(NEW.payload,'$.Install') IS NOT json_extract(OLD.payload,'$.Install') OR json_extract(NEW.payload,'$.User') IS NOT json_extract(OLD.payload,'$.User') OR
 json_extract(NEW.payload,'$.Original') IS NOT json_extract(OLD.payload,'$.Original') OR json_extract(NEW.payload,'$.At') IS NOT json_extract(OLD.payload,'$.At') OR
 coalesce(json_extract(NEW.payload,'$.Action'),'') IS NOT coalesce(json_extract(OLD.payload,'$.Action'),'') OR
 NOT ((coalesce(json_extract(NEW.payload,'$.Action'),'')='' AND coalesce(json_extract(NEW.payload,'$.Status'),'') IN ('prepared','unknown','disabled','restoring','restored')) OR
 (coalesce(json_extract(NEW.payload,'$.Action'),'')='enable' AND coalesce(json_extract(NEW.payload,'$.Status'),'') IN ('prepared','unknown','enabled','aborted')))
 THEN RAISE(ABORT,'app control evidence changed') END;
END;
CREATE TRIGGER app_control_delete_guard BEFORE DELETE ON records WHEN OLD.kind='app-control' AND json_extract(OLD.payload,'$.Status') NOT IN ('restored','enabled','aborted') BEGIN SELECT RAISE(ABORT,'app control evidence required'); END;
PRAGMA user_version=5;
`

const storeActionValidation = `
 SELECT CASE WHEN json_extract(NEW.payload,'$.ID') IS NOT NEW.key OR
 json_extract(NEW.payload,'$.User') IS NULL OR json_extract(NEW.payload,'$.User')<0 OR
 coalesce(length(json_extract(NEW.payload,'$.Device')),0)=0 OR
 coalesce(length(json_extract(NEW.payload,'$.Install')),0)=0 OR
 coalesce(length(json_extract(NEW.payload,'$.Session')),0)=0 OR
 NOT ((coalesce(json_extract(NEW.payload,'$.Action'),'')='' AND coalesce(json_extract(NEW.payload,'$.Original'),-1) IN (0,1) AND coalesce(json_extract(NEW.payload,'$.Status'),'') IN ('prepared','unknown','disabled','restoring','restored','aborted')) OR
 (coalesce(json_extract(NEW.payload,'$.Action'),'')='enable' AND coalesce(json_extract(NEW.payload,'$.Origin'),'')='independent' AND coalesce(json_extract(NEW.payload,'$.Original'),-1) IN (2,3,4) AND coalesce(json_extract(NEW.payload,'$.Status'),'') IN ('prepared','unknown','enabled','aborted')))
 THEN RAISE(ABORT,'invalid store evidence') END;
 SELECT CASE WHEN json_extract(NEW.payload,'$.Status') NOT IN ('restored','enabled','aborted') AND EXISTS(
 SELECT 1 FROM records WHERE kind='store-operation' AND key<>NEW.key AND json_extract(payload,'$.Device')=json_extract(NEW.payload,'$.Device') AND json_extract(payload,'$.User')=json_extract(NEW.payload,'$.User') AND json_extract(payload,'$.Status') NOT IN ('restored','enabled','aborted')) THEN RAISE(ABORT,'pending store conflict') END;
`

const migration6 = `
DROP TRIGGER records_insert_guard;
CREATE TRIGGER records_insert_guard BEFORE INSERT ON records BEGIN
 SELECT CASE WHEN length(NEW.kind)=0 OR length(NEW.key)=0 OR NOT json_valid(NEW.payload) THEN RAISE(ABORT,'invalid record') END;
END;
CREATE TRIGGER store_action_insert_guard BEFORE INSERT ON records WHEN NEW.kind='store-operation' BEGIN
` + storeActionValidation + `END;
CREATE TRIGGER store_action_update_guard BEFORE UPDATE ON records WHEN OLD.kind='store-operation' BEGIN
 SELECT CASE WHEN NEW.kind IS NOT OLD.kind OR NEW.key IS NOT OLD.key OR coalesce(json_extract(NEW.payload,'$.Action'),'') IS NOT coalesce(json_extract(OLD.payload,'$.Action'),'') THEN RAISE(ABORT,'store action changed') END;
` + storeActionValidation + `END;
CREATE TRIGGER store_delete_guard BEFORE DELETE ON records WHEN OLD.kind='store-operation' AND json_extract(OLD.payload,'$.Status') NOT IN ('restored','enabled','aborted') BEGIN SELECT RAISE(ABORT,'store evidence required'); END;
PRAGMA user_version=6;
`

const migration7 = `
CREATE TRIGGER store_installation_update_guard BEFORE UPDATE ON records WHEN OLD.kind='store-operation' BEGIN
 SELECT CASE WHEN json_extract(OLD.payload,'$.Installation') IS NOT json_extract(NEW.payload,'$.Installation') THEN RAISE(ABORT,'store installation evidence changed') END;
END;
PRAGMA user_version=7;
`

func migrate(db *sql.DB, path string, fresh bool, space func(string) (uint64, error)) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == schema {
		return nil
	}
	if version < 1 || version > 6 {
		return fmt.Errorf("無可用的資料庫升級路徑")
	}
	if !fresh {
		// A single fixed backup per source schema bounds accumulation. A leftover
		// backup is never silently overwritten, including after an interrupted run.
		backup := fmt.Sprintf("%s.migration-%d.db", path, version)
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
	for _, step := range []struct {
		version   int
		name, sql string
	}{{2, "新增完整性防護與查詢索引", migration2}, {3, "保護商店操作來源證據", migration3}, {4, "外部開啟紀錄與查詢索引", migration4}, {5, "區分明確啟用與原值還原證據", migration5}, {6, "保護商店明確啟用與共用操作證據", migration6}, {7, "保護商店可讀安裝證據", migration7}} {
		if step.version <= version {
			continue
		}
		if _, err = tx.Exec(step.sql); err != nil {
			return err
		}
		checksum := fmt.Sprintf("%x", sha256.Sum256([]byte(step.sql)))
		if _, err = tx.Exec("INSERT INTO schema_migrations VALUES(?,?,?,?)", step.version, step.name, time.Now().UTC().UnixMilli(), checksum); err != nil {
			return err
		}
	}
	return tx.Commit()
}
