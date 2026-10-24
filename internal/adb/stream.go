package adb

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

type StreamRunner interface {
	Stream(context.Context, string, []string, io.Writer, int64) error
}

type boundWriter struct {
	target    io.Writer
	remaining int64
}

func (w *boundWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.remaining {
		return 0, fmt.Errorf("APK 傳輸超出上限")
	}
	n, e := w.target.Write(p)
	w.remaining -= int64(n)
	return n, e
}
func (Exec) Stream(ctx context.Context, path string, args []string, target io.Writer, max int64) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	hide(cmd)
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdout = &cancelWriter{writer: &boundWriter{target: target, remaining: max}, cancel: cancel}
	stderr := &limited{max: 4096}
	cmd.Stderr = stderr
	if e := cmd.Run(); e != nil {
		return fmt.Errorf("APK 串流失敗：%w", e)
	}
	if stderr.overflow {
		return fmt.Errorf("APK 串流錯誤輸出過大")
	}
	return ctx.Err()
}

type cancelWriter struct {
	writer io.Writer
	cancel context.CancelFunc
}

func (w *cancelWriter) Write(p []byte) (int, error) {
	n, e := w.writer.Write(p)
	if e != nil {
		w.cancel()
	}
	return n, e
}

func APKPath(s string) bool {
	return strings.HasPrefix(s, "/data/app/") && strings.HasSuffix(s, ".apk") && !strings.Contains(s, "/../") && !strings.ContainsAny(s, "\x00\r\n") && len(s) <= 4096 ||
		(strings.HasPrefix(s, "/system/") || strings.HasPrefix(s, "/product/") || strings.HasPrefix(s, "/vendor/") || strings.HasPrefix(s, "/system_ext/")) && strings.HasSuffix(s, ".apk") && !strings.Contains(s, "/../") && !strings.ContainsAny(s, "\x00\r\n") && len(s) <= 4096
}

// PullAPK shares the command slots and writes only into a caller-owned temporary file.
func (c *Client) PullAPK(ctx context.Context, serial, path string, target io.Writer, max int64) error {
	if !APKPath(path) || max < 1 || max > 2<<30 {
		return fmt.Errorf("APK 路徑或傳輸上限無效")
	}
	q, e := Quote(path)
	if e != nil {
		return e
	}
	r, ok := c.Runner.(StreamRunner)
	if !ok {
		return fmt.Errorf("ADB 執行器不支援有界串流")
	}
	return c.withSlot(ctx, serial, func(ctx context.Context) error {
		return r.Stream(ctx, c.Path, []string{"-s", serial, "exec-out", "cat " + q}, target, max)
	})
}
