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
	if limit < 1 {
		return nil, fmt.Errorf("輸出限制無效")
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
		return nil, ctx.Err()
	}
	if out.overflow || errout.overflow {
		return nil, fmt.Errorf("輸出超過限制")
	}
	if err != nil {
		return nil, fmt.Errorf("外部工具失敗：%w", err)
	}
	return out.b.Bytes(), nil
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
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var out []byte
	err := c.withSlot(ctx, serial, func(ctx context.Context) error {
		if serial != "" {
			args = append([]string{"-s", serial}, args...)
		}
		var e error
		out, e = c.Runner.Run(ctx, c.Path, args, in, limit)
		return e
	})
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
	if !Endpoint(endpoint) {
		return fmt.Errorf("請輸入有效 IP:連接埠")
	}
	_, e := c.Run(ctx, "", []string{"connect", endpoint}, nil, 4096, 10*time.Second)
	return e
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
