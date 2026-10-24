package adb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// VersionOutput is the only local query that combines stdout and stderr.
// Version responses may use either stream. Nonzero exits still fail.
func VersionOutput(ctx context.Context, path string, runner Runner) ([]byte, error) {
	if runner == nil {
		runner = Exec{}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if r, ok := runner.(OutputRunner); ok {
		out, err := r.RunOutput(ctx, path, []string{"version"}, nil, 4096)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return bytes.Join([][]byte{out.Stdout, out.Stderr}, []byte("\n")), nil
	}
	return runner.Run(ctx, path, []string{"version"}, nil, 4096)
}

// PackageManagerHelp accepts Android's help-only exit 255, never a failed write.
// No other shell command uses this compatibility exception.
func (c *Client) PackageManagerHelp(ctx context.Context, serial string) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return c.withSlot(ctx, serial, func(ctx context.Context) error {
		args := []string{"-s", serial, "shell", "'pm' 'help'"}
		var out Output
		var err error
		if r, ok := c.Runner.(OutputRunner); ok {
			out, err = r.RunOutput(ctx, c.Path, args, nil, 64<<10)
		} else {
			out.Stdout, err = c.Runner.Run(ctx, c.Path, args, nil, 64<<10)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			var exit interface{ ExitCode() int }
			if !errors.As(err, &exit) || exit.ExitCode() != 255 {
				return err
			}
		}
		if len(bytes.TrimSpace(out.Stderr)) != 0 {
			return fmt.Errorf("套件管理說明含錯誤輸出，無法確認商店還原能力")
		}
		text := strings.ReplaceAll(string(out.Stdout), "\r\n", "\n")
		if !strings.HasPrefix(strings.TrimSpace(text), "Package manager (package) commands:\n") {
			return fmt.Errorf("套件管理說明格式無法辨識")
		}
		for _, command := range []string{"enable", "disable-user", "default-state"} {
			pattern := `(?m)^\s+` + command + ` \[--user USER_ID\] PACKAGE_OR_COMPONENT\s*$`
			if !regexp.MustCompile(pattern).MatchString(text) {
				return fmt.Errorf("無法確認商店指令能力：%s", command)
			}
		}
		return nil
	})
}
