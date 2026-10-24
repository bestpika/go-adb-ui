package adb

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"
	"unicode"
)

// Reads an existing export from the current user's shared storage only.
// Arguments are quoted data, never a caller-supplied shell program.
func (c *Client) ReadExportHTML(ctx context.Context, serial string, user int, file string) ([]byte, error) {
	if user < 0 || len(file) > 1024 || strings.IndexFunc(file, unicode.IsControl) >= 0 || path.Clean(file) != file || !strings.EqualFold(path.Ext(file), ".html") {
		return nil, fmt.Errorf("手機 HTML 路徑無效")
	}
	prefix := fmt.Sprintf("/storage/emulated/%d/", user)
	if strings.HasPrefix(file, "/sdcard/") {
		file = prefix + strings.TrimPrefix(file, "/sdcard/")
	}
	if !strings.HasPrefix(file, prefix) {
		return nil, fmt.Errorf("只讀取目前使用者共享儲存空間的 HTML")
	}
	q, err := Quote(file)
	if err != nil {
		return nil, err
	}
	return c.Run(WithNameRead(ctx), serial, []string{"exec-out", "cat", q}, nil, 32<<20, 30*time.Second)
}
