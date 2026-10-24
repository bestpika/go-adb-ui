package device

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// VerifyBatch retains the full identity proof at each boundary while using one
// fixed read-only shell command instead of four separate ADB round trips.
func (a *Android) VerifyBatch(ctx context.Context) error {
	b, err := a.Client.Shell(ctx, a.Serial, "sh", "-c", "getprop sys.boot_completed && getprop ro.serialno && cat /proc/sys/kernel/random/boot_id && am get-current-user")
	if err != nil {
		return fmt.Errorf("讀取可靠裝置身分失敗：%w", err)
	}
	v, err := parseIdentityBatch(string(b), a.Serial, a.Identity.Session)
	if err != nil {
		return err
	}
	if v.ID != a.Identity.ID || v.Boot != a.Identity.Boot || v.User != a.Identity.User {
		return fmt.Errorf("裝置或使用者已變更，請重新連線")
	}
	return nil
}

func parseIdentityBatch(text, serial, session string) (Identity, error) {
	v := Identity{Serial: serial, Session: session}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
	if len(lines) != 4 {
		return v, fmt.Errorf("裝置身分回應格式無效")
	}
	if lines[0] != "1" {
		return v, fmt.Errorf("Android 尚未完成開機")
	}
	hardware := lines[1]
	if hardware == "" || len(hardware) > 256 || strings.EqualFold(hardware, "unknown") || strings.ContainsAny(hardware, " \t\r\n\x00") {
		return v, fmt.Errorf("無法可靠識別裝置")
	}
	if !bootIdentity.MatchString(lines[2]) || lines[2] == "00000000-0000-0000-0000-000000000000" {
		return v, fmt.Errorf("缺少開機識別")
	}
	for _, r := range lines[3] {
		if r < '0' || r > '9' {
			return v, fmt.Errorf("無法識別目前使用者")
		}
	}
	user, err := strconv.Atoi(lines[3])
	if err != nil || user < 0 {
		return v, fmt.Errorf("無法識別目前使用者")
	}
	hash := sha256.Sum256([]byte(hardware))
	v.ID, v.Boot, v.User = hex.EncodeToString(hash[:16]), lines[2], user
	return v, nil
}
