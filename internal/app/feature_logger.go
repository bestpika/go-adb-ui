package app

import (
	"context"
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/device"
	"strconv"
	"strings"
)

func traceLogger(ctx context.Context, target *device.Android) (string, error) {
	raw, e := target.Client.Shell(ctx, target.Serial, "pidof", "system_server")
	if e != nil {
		return "", fmt.Errorf("核對 logcat 系統來源失敗：%w", e)
	}
	fields := strings.Fields(string(raw))
	if len(fields) != 1 {
		return "", fmt.Errorf("無法唯一確認 logcat 系統來源")
	}
	pid, e := strconv.ParseInt(fields[0], 10, 32)
	if e != nil || pid <= 0 {
		return "", fmt.Errorf("logcat 系統來源 PID 無效")
	}
	return strconv.FormatInt(pid, 10), nil
}
