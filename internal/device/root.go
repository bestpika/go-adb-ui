package device

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type RootProcess struct {
	PID       int
	RSS, Swap *int64
}
type RootReading struct {
	Package, Status, Detail                string
	At                                     time.Time
	Processes                              []RootProcess
	ZRAMOriginal, ZRAMCompressed, ZRAMUsed *int64
}

// Missing memory fields remain nil, rather than becoming evidence of zero use.
func ParseRootStatus(text string, pid, uid int) (RootProcess, error) {
	r := RootProcess{PID: pid}
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		key := f[0]
		if key != "Pid:" && key != "Uid:" && key != "VmRSS:" && key != "VmSwap:" {
			continue
		}
		if seen[key] {
			return r, fmt.Errorf("root 程序欄位重複")
		}
		seen[key] = true
		switch key {
		case "Pid:":
			if len(f) != 2 || f[1] != strconv.Itoa(pid) {
				return r, fmt.Errorf("root PID 不符")
			}
		case "Uid:":
			if len(f) != 5 {
				return r, fmt.Errorf("root UID 格式不明")
			}
			for _, v := range f[1:] {
				if v != strconv.Itoa(uid) {
					return r, fmt.Errorf("root UID 不符")
				}
			}
		default:
			if len(f) != 3 || f[2] != "kB" {
				return r, fmt.Errorf("root 記憶體單位不明")
			}
			n, err := strconv.ParseInt(f[1], 10, 64)
			if err != nil || n < 0 || n > (1<<60)/1024 {
				return r, fmt.Errorf("root 記憶體數值無效")
			}
			n *= 1024
			if key == "VmRSS:" {
				r.RSS = &n
			} else {
				r.Swap = &n
			}
		}
	}
	if !seen["Pid:"] || !seen["Uid:"] {
		return r, fmt.Errorf("缺少 root 程序身分")
	}
	return r, nil
}

func ParseZRAM(text string) (int64, int64, int64, error) {
	f := strings.Fields(text)
	if len(f) < 7 || len(f) > 16 {
		return 0, 0, 0, fmt.Errorf("zRAM 格式不明")
	}
	values := make([]int64, len(f))
	for i, v := range f {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 || n > 1<<60 {
			return 0, 0, 0, fmt.Errorf("zRAM 數值無效")
		}
		values[i] = n
	}
	return values[0], values[1], values[2], nil
}

// RootMemory never changes Android configuration. The only su templates are
// id -u and cat of fixed paths containing validated numeric PIDs.
func (a *Android) RootMemory(ctx context.Context, pkg string) RootReading {
	r := RootReading{Package: pkg, At: time.Now(), Status: "unavailable"}
	fail := func(err error) RootReading {
		r.Detail = err.Error()
		r.Processes = nil
		r.ZRAMOriginal, r.ZRAMCompressed, r.ZRAMUsed = nil, nil, nil
		return r
	}
	reading := a.AppMemory(ctx, pkg)
	if reading.Status != "valid" {
		return fail(fmt.Errorf("先決套件／程序證據不可用：%s", reading.Detail))
	}
	b, err := a.Client.Shell(ctx, a.Serial, "su", "-c", "id -u")
	if err != nil || strings.TrimSpace(string(b)) != "0" {
		return fail(fmt.Errorf("root 未授權、逾時或 su 格式不支援；未變更裝置設定"))
	}
	stat := func(p AppProcess) error {
		b, e := a.Client.Shell(ctx, a.Serial, "su", "-c", fmt.Sprintf("cat /proc/%d/stat", p.PID))
		if e != nil {
			return e
		}
		token, e := ProcessStart(string(b), p.PID, p.UID)
		if e != nil || token != p.Start {
			return fmt.Errorf("root 查詢期間程序已變更")
		}
		return nil
	}
	for _, p := range reading.Processes {
		if err = stat(p); err != nil {
			return fail(err)
		}
		b, err = a.Client.Shell(ctx, a.Serial, "su", "-c", fmt.Sprintf("cat /proc/%d/status", p.PID))
		if err != nil {
			return fail(err)
		}
		value, e := ParseRootStatus(string(b), p.PID, p.UID)
		if e != nil {
			return fail(e)
		}
		if err = stat(p); err != nil {
			return fail(err)
		}
		r.Processes = append(r.Processes, value)
	}
	if err = a.Verify(ctx); err != nil {
		return fail(err)
	}
	b, err = a.Client.Shell(ctx, a.Serial, "su", "-c", "cat /sys/block/zram0/mm_stat")
	if err == nil {
		original, compressed, used, e := ParseZRAM(string(b))
		if e == nil {
			r.ZRAMOriginal, r.ZRAMCompressed, r.ZRAMUsed = &original, &compressed, &used
		} else {
			r.Detail = e.Error()
		}
	} else {
		r.Detail = "zRAM0 不支援或無讀取權限；不是 0"
	}
	if err = a.Verify(ctx); err != nil {
		return fail(err)
	}
	r.Status = "valid"
	return r
}
