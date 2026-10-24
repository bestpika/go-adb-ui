package adb

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Runner interface {
	Run(context.Context, string, []string, io.Reader, int) ([]byte, error)
}
type Exec struct{}

// OutputRunner preserves separate, bounded streams for narrowly scoped queries.
// Ordinary ADB parsers must continue using Runner.Run, which returns stdout only.
type Output struct{ Stdout, Stderr []byte }
type OutputRunner interface {
	RunOutput(context.Context, string, []string, io.Reader, int) (Output, error)
}
type limited struct {
	b        bytes.Buffer
	max      int
	overflow bool
}

func (w *limited) Write(p []byte) (int, error) {
	n := len(p)
	space := w.max - w.b.Len()
	if space < len(p) {
		w.overflow = true
		p = p[:max(0, space)]
	}
	w.b.Write(p)
	return n, nil
}
func (Exec) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	out, err := (Exec{}).RunOutput(ctx, path, args, in, limit)
	if err != nil {
		return nil, err
	}
	return out.Stdout, nil
}

func (Exec) RunOutput(ctx context.Context, path string, args []string, in io.Reader, limit int) (Output, error) {
	if limit < 1 {
		return Output{}, fmt.Errorf("輸出限制無效")
	}
	cmd := exec.CommandContext(ctx, path, args...)
	hide(cmd)
	cmd.Stdin = in
	cmd.WaitDelay = 2 * time.Second
	out := &limited{max: limit}
	errout := &limited{max: 4096}
	cmd.Stdout = out
	cmd.Stderr = errout
	err := cmd.Run()
	if ctx.Err() != nil {
		return Output{}, ctx.Err()
	}
	if out.overflow || errout.overflow {
		return Output{}, fmt.Errorf("輸出超過限制")
	}
	output := Output{Stdout: out.b.Bytes(), Stderr: errout.b.Bytes()}
	if err != nil {
		category := "請檢查工具路徑及日誌"
		text := strings.ToLower(errout.b.String())
		for _, item := range []struct{ match, label string }{{"unauthorized", "手機尚未授權"}, {"offline", "裝置離線"}, {"permission denied", "存取權限不足"}, {"cannot connect", "無法連到指定端點"}, {"connection refused", "端點拒絕連線，請核對連線埠"}, {"no devices", "找不到已連線裝置"}, {"not found", "找不到裝置或工具"}} {
			if strings.Contains(text, item.match) {
				category = item.label
				break
			}
		}
		return output, fmt.Errorf("外部工具失敗［%s］：%w", category, err)
	}
	return output, nil
}

var packagePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z0-9_]+)+$`)

func Package(s string) bool { return len(s) <= 255 && packagePattern.MatchString(s) }
func Endpoint(s string) bool {
	_, err := CanonicalEndpoint(s)
	return err == nil
}
func CanonicalEndpoint(s string) (string, error) {
	if len(s) > 128 {
		return "", fmt.Errorf("連線端點太長")
	}
	h, p, e := net.SplitHostPort(s)
	if e != nil || net.ParseIP(h) == nil {
		return "", fmt.Errorf("請輸入有效 IP:連接埠，不接受主機名稱")
	}
	if p == "" {
		return "", fmt.Errorf("缺少連接埠")
	}
	for _, r := range p {
		if r < '0' || r > '9' {
			return "", fmt.Errorf("連接埠必須為數字")
		}
	}
	n, e := strconv.Atoi(p)
	if e != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("連接埠超出允許範圍")
	}
	return net.JoinHostPort(net.ParseIP(h).String(), strconv.Itoa(n)), nil
}
func Quote(s string) (string, error) {
	if strings.ContainsAny(s, "\x00\r\n") {
		return "", fmt.Errorf("參數含控制字元")
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'", nil
}

type Client struct {
	Path     string
	Runner   Runner
	mu       sync.Mutex
	queue    []*job
	active   []*job
	physical map[string]string
}

func New(path string, r Runner) *Client {
	if r == nil {
		r = Exec{}
	}
	return &Client{Path: path, Runner: r}
}
func (c *Client) Run(ctx context.Context, serial string, args []string, in io.Reader, limit int, timeout time.Duration) ([]byte, error) {
	queued, _ := ctx.Value(queuedReadKey{}).(bool)
	if queued {
		if _, bounded := ctx.Deadline(); !bounded {
			return nil, fmt.Errorf("唯讀排隊工作缺少整輪期限")
		}
	} else {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	var out []byte
	started := false
	err := c.withSlot(ctx, serial, func(ctx context.Context) error {
		started = true
		if queued {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		}
		if serial != "" {
			args = append([]string{"-s", serial}, args...)
		}
		var e error
		out, e = c.Runner.Run(ctx, c.Path, args, in, limit)
		return e
	})
	if queued && err != nil {
		if !started {
			return out, fmt.Errorf("等待 ADB 排程失敗：%w", err)
		}
		return out, fmt.Errorf("執行 ADB 唯讀查詢失敗：%w", err)
	}
	return out, err
}
func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	b, e := c.Run(ctx, "", []string{"devices", "-l"}, nil, 1<<20, 5*time.Second)
	if e != nil {
		return nil, e
	}
	return ParseDevices(string(b)), nil
}
func (c *Client) Shell(ctx context.Context, serial string, args ...string) ([]byte, error) {
	var q []string
	for _, a := range args {
		s, e := Quote(a)
		if e != nil {
			return nil, e
		}
		q = append(q, s)
	}
	return c.Run(ctx, serial, []string{"shell", strings.Join(q, " ")}, nil, 8<<20, 8*time.Second)
}
func (c *Client) Connect(ctx context.Context, endpoint string) error {
	canonical, err := CanonicalEndpoint(endpoint)
	if err != nil {
		return fmt.Errorf("請輸入有效 IP:連接埠")
	}
	b, err := c.Run(ctx, "", []string{"connect", canonical}, nil, 4096, 10*time.Second)
	if err != nil {
		return err
	}
	text := strings.TrimSpace(string(b))
	if text != "connected to "+canonical && text != "already connected to "+canonical {
		return fmt.Errorf("未取得指定端點的連線成功確認，請核對連線埠及配對狀態")
	}
	return nil
}
func (c *Client) Pair(ctx context.Context, endpoint, code string) error {
	if !Endpoint(endpoint) || len(code) != 6 {
		return fmt.Errorf("配對資訊無效")
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return fmt.Errorf("配對碼無效")
		}
	}
	_, e := c.Run(ctx, "", []string{"pair", endpoint}, strings.NewReader(code+"\n"), 4096, 15*time.Second)
	return e
}

// Disconnect accepts one numeric endpoint or an exact, currently connected mDNS
// connection serial. It never resolves a name to a different transport.
func (c *Client) Disconnect(ctx context.Context, endpoint string) error {
	canonical, err := CanonicalEndpoint(endpoint)
	if err != nil {
		if !DisconnectService(endpoint) {
			return fmt.Errorf("請指定數字端點或已連線的精確 mDNS 連線名稱")
		}
		list, e := c.Run(ctx, "", []string{"devices", "-l"}, nil, 1<<20, 5*time.Second)
		if e != nil {
			return e
		}
		header, _, _ := strings.Cut(strings.TrimSpace(string(list)), "\n")
		if strings.TrimSuffix(header, "\r") != "List of devices attached" {
			return fmt.Errorf("無法確認 ADB 連線清單")
		}
		found := false
		for _, d := range ParseDevices(string(list)) {
			found = found || (d.Serial == endpoint && d.State == "device")
		}
		if !found {
			return fmt.Errorf("指定 mDNS 連線不在已連線清單中")
		}
		canonical = endpoint
	}
	b, err := c.Run(ctx, "", []string{"disconnect", canonical}, nil, 4096, 8*time.Second)
	if err != nil {
		return err
	}
	text := strings.TrimSpace(string(b))
	if text != "disconnected "+canonical {
		return fmt.Errorf("未取得指定端點的斷線確認，保留標籤：%s", text)
	}
	return nil
}

// Absence is accepted only after a successful, recognizable devices response.
// A timeout, malformed response, offline entry or missing mDNS advertisement is
// not evidence that a transport has gone away.
func (c *Client) ConnectionAbsent(ctx context.Context, serial, endpoint string) error {
	b, err := c.Run(ctx, "", []string{"devices", "-l"}, nil, 1<<20, 5*time.Second)
	if err != nil {
		return err
	}
	text := strings.TrimSpace(string(b))
	lines := strings.Split(text, "\n")
	if strings.TrimSpace(lines[0]) != "List of devices attached" {
		return fmt.Errorf("無法確認 ADB 連線清單")
	}
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		p := strings.Fields(line)
		if len(p) < 2 {
			return fmt.Errorf("ADB 連線清單格式無效")
		}
		if p[0] == serial || endpoint != "" && p[0] == endpoint {
			return fmt.Errorf("原連線仍在 ADB 清單中，未視為已中斷")
		}
	}
	return nil
}

type Device struct{ Serial, State, Model string }

func ParseDevices(s string) []Device {
	var result []Device
	for _, line := range strings.Split(s, "\n") {
		p := strings.Fields(line)
		if len(p) < 2 || p[0] == "List" || strings.HasPrefix(p[0], "*") {
			continue
		}
		d := Device{Serial: p[0], State: p[1]}
		for _, v := range p[2:] {
			if strings.HasPrefix(v, "model:") {
				d.Model = strings.TrimPrefix(v, "model:")
			}
		}
		result = append(result, d)
	}
	return result
}
