package app

import (
	"context"
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"time"
)

type Discovery struct {
	ID                             string
	Connecting                     bool
	ConnectEndpoint, ConnectDetail string
	Status, Detail                 string
	Services                       []adb.Service
}

func (a *Application) discoverServices() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.discoveryCancel != nil || a.serviceConnectCancel != nil {
		return fmt.Errorf("ADB 服務探索進行中")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	a.discoveryCancel = cancel
	id := playstore.NewID()
	a.discovery = Discovery{ID: id, Status: "running", Detail: "探索已公告的 ADB 服務，不掃描網段"}
	client := a.client
	a.discoveryClient = client
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		defer cancel()
		services, err := client.Discover(ctx)
		a.mu.Lock()
		a.discoveryCancel = nil
		a.discovery = Discovery{ID: id, Status: "complete", Services: services, Detail: "核對目標後可立即連線；配對服務須填入配對位址並輸入六位碼"}
		if err != nil {
			a.discovery.Status, a.discovery.Detail = "failed", err.Error()
		}
		if ctx.Err() != nil {
			a.discovery.Status, a.discovery.Detail = "canceled", "探索已取消，可手動輸入 IP:埠"
			if ctx.Err() == context.DeadlineExceeded {
				a.discovery.Status, a.discovery.Detail = "timeout", "探索逾時；請檢查 ADB 或手動輸入 IP:埠"
			}
		}
		if err == nil && len(services) == 0 {
			a.discovery.Detail = "未找到已公告服務；請開啟無線偵錯、確認網路未隔離，或手動輸入 IP:埠"
		}
		if a.client != client || a.closing != nil {
			a.discovery = Discovery{Status: "stale", Detail: "工具或程式狀態已變更，請重新探索"}
		}
		a.mu.Unlock()
		a.publish()
	}()
	return nil
}

func (a *Application) connectService(c Command) error {
	a.mu.Lock()
	found := false
	for _, s := range a.discovery.Services {
		found = found || (s.Kind == "connect" && s.Endpoint == c.Text && s.Name == c.Package)
	}
	if !found || c.RequestID == "" || c.RequestID != a.discovery.ID || a.discovery.Status != "complete" || a.discoveryClient != a.client || a.serviceConnectCancel != nil || a.closing != nil || a.ctx.Err() != nil {
		a.mu.Unlock()
		return fmt.Errorf("連線候選已失效或正在處理，請重新探索")
	}
	client, id := a.client, a.discovery.ID
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	a.serviceConnectCancel = cancel
	a.discovery.Connecting, a.discovery.ConnectEndpoint, a.discovery.ConnectDetail = true, c.Text, "正在連線"
	a.wg.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.wg.Done()
		defer cancel()
		err := client.Connect(ctx, c.Text)
		if err == nil {
			err = ctx.Err()
		}
		a.mu.Lock()
		a.serviceConnectCancel = nil
		if a.discovery.ID == id && a.client == client {
			a.discovery.Connecting = false
			a.discovery.ConnectDetail = "連線完成；請從裝置清單開啟標籤核對手機身分"
			if err != nil {
				a.discovery.ConnectDetail = "連線失敗：" + safeError(err)
			}
			if a.closing != nil || a.ctx.Err() != nil {
				a.discovery.Status, a.discovery.Services, a.discovery.ConnectDetail = "stale", nil, "連線工作已取消；請返回後重新探索"
			}
		}
		a.mu.Unlock()
		a.publish()
	}()
	return nil
}

func (a *Application) cancelDiscovery() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.discoveryCancel != nil {
		a.discoveryCancel()
	}
}
