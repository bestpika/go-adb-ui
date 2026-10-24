package diagnostics

import (
	"fmt"
	"os"
	"strconv"
	"sync"
)

// Log owns only path and its numbered backups. It never enumerates/deletes a directory.
type Log struct {
	mu        sync.Mutex
	path      string
	max, size int64
	backups   int
	file      *os.File
}

func OpenLog(path string, max int64, backups int) (*Log, error) {
	if max < 1024 || backups < 1 || backups > 10 {
		return nil, fmt.Errorf("日誌限額無效")
	}
	l := &Log{path: path, max: max, backups: backups}
	if err := l.open(); err != nil {
		return nil, err
	}
	return l, nil
}
func (l *Log) open() error {
	if info, err := os.Lstat(l.path); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("日誌路徑不是一般檔案")
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.file, l.size = f, info.Size()
	return nil
}
func (l *Log) rotate() error {
	if err := l.file.Sync(); err != nil {
		return err
	}
	if err := l.file.Close(); err != nil {
		return err
	}
	l.file = nil
	// Validate all owned destinations before removing anything.
	for i := 1; i <= l.backups; i++ {
		p := l.path + "." + strconv.Itoa(i)
		if info, err := os.Lstat(p); err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("日誌備份不是一般檔案：%s", p)
		} else if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.Remove(l.path + "." + strconv.Itoa(l.backups)); err != nil && !os.IsNotExist(err) {
		return err
	}
	for i := l.backups - 1; i >= 1; i-- {
		if err := os.Rename(l.path+"."+strconv.Itoa(i), l.path+"."+strconv.Itoa(i+1)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.Rename(l.path, l.path+".1"); err != nil {
		return err
	}
	return l.open()
}
func (l *Log) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return 0, fmt.Errorf("日誌已關閉或輪替失敗")
	}
	if int64(len(p)) > l.max {
		return 0, fmt.Errorf("單筆日誌超過限額")
	}
	if l.size+int64(len(p)) > l.max {
		if err := l.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := l.file.Write(p)
	l.size += int64(n)
	return n, err
}
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}
