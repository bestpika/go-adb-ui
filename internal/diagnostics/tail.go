package diagnostics

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// Tail reads only a bounded suffix of a regular file; it never follows a symlink.
func Tail(path string, limit int64) (string, bool, error) {
	if limit < 1 || limit > 64<<10 {
		return "", false, fmt.Errorf("日誌讀取上限無效")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", false, err
	}
	if !info.Mode().IsRegular() {
		return "", false, fmt.Errorf("日誌不是一般檔案")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return "", false, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return "", false, fmt.Errorf("日誌在讀取前已更換，請重新整理")
	}
	start := max(int64(0), opened.Size()-limit)
	if _, err = f.Seek(start, io.SeekStart); err != nil {
		return "", false, err
	}
	b, err := io.ReadAll(io.LimitReader(f, limit))
	if err != nil {
		return "", false, err
	}
	return strings.ToValidUTF8(string(b), "�"), start > 0, nil
}
