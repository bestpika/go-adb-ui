package adb

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

var disconnectService = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,255}\._adb(?:-tls-connect)?\._tcp\.?$`)

func DisconnectService(serial string) bool { return disconnectService.MatchString(serial) }

// ResolveDisconnectEndpoint never uses a service name as an IP or device ID.
// Only an exact announced connection service can supply a numeric endpoint.
func (c *Client) ResolveDisconnectEndpoint(ctx context.Context, serial string) (string, error) {
	services, err := c.Discover(ctx)
	if err != nil {
		return "", err
	}
	endpoint := ""
	for _, s := range services {
		if s.Kind != "connect" {
			continue
		}
		name := strings.TrimSuffix(s.Name, ".")
		if strings.TrimSuffix(serial, ".") != name+"._adb-tls-connect._tcp" && strings.TrimSuffix(serial, ".") != name+"._adb._tcp" {
			continue
		}
		if endpoint != "" && endpoint != s.Endpoint {
			return "", fmt.Errorf("服務公告端點衝突")
		}
		endpoint = s.Endpoint
	}
	if endpoint == "" {
		return "", fmt.Errorf("找不到此連線的明確 IP:埠公告，未中斷")
	}
	return endpoint, nil
}

type Service struct{ Name, Kind, Endpoint string }

func ParseServices(output string) ([]Service, error) {
	var result []Service
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		p := strings.Fields(line)
		if len(p) == 0 || strings.HasPrefix(line, "List of discovered mdns services") {
			continue
		}
		if len(p) != 3 {
			return nil, fmt.Errorf("ADB 服務清單格式不支援，請手動輸入位址")
		}
		kind := ""
		switch strings.TrimSuffix(p[1], ".") {
		case "_adb-tls-pairing._tcp":
			kind = "pair"
		case "_adb-tls-connect._tcp", "_adb._tcp":
			kind = "connect"
		default:
			continue
		}
		endpoint, err := CanonicalEndpoint(p[2])
		if err != nil {
			continue
		}
		if len(p[0]) > 256 || len(result) >= 128 {
			return nil, fmt.Errorf("ADB 服務清單超過上限")
		}
		key := p[0] + "/" + kind + "/" + endpoint
		if !seen[key] {
			seen[key] = true
			result = append(result, Service{Name: p[0], Kind: kind, Endpoint: endpoint})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Kind+result[i].Endpoint < result[j].Kind+result[j].Endpoint })
	return result, nil
}

func (c *Client) Discover(ctx context.Context) ([]Service, error) {
	b, err := c.Run(ctx, "", []string{"mdns", "check"}, nil, 4096, 5*time.Second)
	if err != nil {
		return nil, fmt.Errorf("ADB 服務探索不可用：%w", err)
	}
	if !strings.Contains(strings.ToLower(string(b)), "mdns daemon version") {
		return nil, fmt.Errorf("ADB 未提供可用的 mDNS 後端，請手動輸入位址")
	}
	b, err = c.Run(ctx, "", []string{"mdns", "services"}, nil, 64<<10, 5*time.Second)
	if err != nil {
		return nil, err
	}
	return ParseServices(string(b))
}
