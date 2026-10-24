package tooling

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

var bridgeVersion = regexp.MustCompile(`(?m)^Android Debug Bridge version [0-9.]+\r?$`)
var bridgeBuild = regexp.MustCompile(`(?m)^Version ([0-9]+\.[0-9]+\.[0-9]+)-[A-Za-z0-9.-]+\r?$`)

// Version is shared by installation, manual selection and explicit detection.
// It never accepts a failing exit or exposes unrecognized tool output.
func Version(ctx context.Context, path, kind string, runner adb.Runner) (string, string, error) {
	if kind != "adb" {
		return "", "", fmt.Errorf("不支援的工具")
	}
	b, err := adb.VersionOutput(ctx, path, runner)
	if err != nil {
		return "", "", fmt.Errorf("工具版本查詢失敗：%w", err)
	}
	text := strings.TrimSpace(string(b))
	if text == "" {
		return "", "", fmt.Errorf("工具未提供版本資訊")
	}
	if bridgeVersion.MatchString(text) {
		if m := bridgeBuild.FindAllStringSubmatch(text, -1); len(m) == 1 {
			return "Android Debug Bridge · " + m[0][1], m[0][1], nil
		}
	}
	return "", "", fmt.Errorf("工具版本格式無法辨識")
}
