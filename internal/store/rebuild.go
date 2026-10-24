package store

import (
	"fmt"
	"os"
)

// Rebuild clears the database and its sidecars without creating a backup.
// Every database handle must be closed before calling it.
func Rebuild(path string) error {
	var sources []string
	for _, suffix := range []string{"-wal", "-shm", "-journal", ""} {
		name := path + suffix
		info, err := os.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("資料庫或附檔不是一般檔案，無法重建：%s", name)
		}
		sources = append(sources, name)
	}
	for _, source := range sources {
		if err := os.Remove(source); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("無法清除資料庫檔案 %s：%w", source, err)
		}
	}
	db, err := Open(path)
	if err != nil {
		return fmt.Errorf("建立空白資料庫失敗：%w", err)
	}
	if err := db.Close(); err != nil {
		return fmt.Errorf("新庫關閉驗證失敗：%w", err)
	}
	return nil
}
