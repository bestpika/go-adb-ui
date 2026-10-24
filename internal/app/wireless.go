package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/store"
)

type WirelessConfirmation struct {
	Token, Serial, Device, Session, Boot, USB string
	User, Port                                int
	Expires                                   time.Time
}

func (a *Application) wirelessCheck(ctx context.Context, d *device.Android) (string, error) {
	if a.databaseFailed() || a.executor.Emergency.Load() {
		return "", fmt.Errorf("稽核故障或已緊急停用")
	}
	if err := a.stopGuardConsent(d, "", true); err != nil {
		return "", err
	}
	if err := d.Verify(ctx); err != nil {
		return "", err
	}
	b, err := d.Client.Shell(ctx, d.Serial, "getprop", "ro.build.version.sdk")
	if err != nil {
		return "", err
	}
	sdk, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || sdk < 26 || sdk > 29 {
		return "", fmt.Errorf("USB 轉 TCP/IP 僅提供 Android 8～10；Android 11 以上請使用無線偵錯配對")
	}
	b, err = d.Client.Run(ctx, d.Serial, []string{"get-devpath"}, nil, 4096, 5*time.Second)
	if err != nil {
		return "", err
	}
	usb := strings.TrimSpace(string(b))
	if !strings.HasPrefix(usb, "usb:") || len(usb) <= 4 || strings.ContainsAny(usb, "\r\n\x00") {
		return "", fmt.Errorf("無法可靠確認目前是 USB 連線，不切換 TCP/IP")
	}
	return usb, nil
}

func (a *Application) prepareWireless(c Command) error {
	a.mu.Lock()
	a.wirelessConfirmation = nil
	a.toolConfirmation = nil
	a.stopConfirmation = nil
	a.storeConfirmation = nil
	a.mu.Unlock()
	port, err := strconv.Atoi(c.Text)
	if err != nil || port < 1024 || port > 65535 {
		return fmt.Errorf("請輸入 1024～65535 的 TCP/IP 連接埠")
	}
	d, parent, err := a.stopTarget(c.Serial)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(adb.WithPriority(parent, adb.Safety), 15*time.Second)
	defer cancel()
	usb, err := a.wirelessCheck(ctx, d)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.wirelessConfirmation = &WirelessConfirmation{Token: playstore.NewID(), Serial: d.Serial, Device: d.Identity.ID, Session: d.Identity.Session, Boot: d.Identity.Boot, User: d.Identity.User, Port: port, USB: usb, Expires: time.Now().Add(30 * time.Second)}
	a.message = "尚未切換；請閱讀未加密網路偵錯風險並當次確認"
	a.mu.Unlock()
	return nil
}

func (a *Application) confirmWireless(c Command) error {
	a.mu.Lock()
	p := a.wirelessConfirmation
	a.wirelessConfirmation = nil
	a.mu.Unlock()
	if p == nil || !c.Confirmed || c.Text != p.Token || !time.Now().Before(p.Expires) {
		return fmt.Errorf("TCP/IP 當次確認失效")
	}
	d, parent, err := a.stopTarget(p.Serial)
	if err != nil {
		return err
	}
	if d.Identity.ID != p.Device || d.Identity.Session != p.Session || d.Identity.User != p.User || d.Identity.Boot != p.Boot {
		return fmt.Errorf("裝置身分已變更")
	}
	ctx, cancel := context.WithTimeout(adb.WithPriority(parent, adb.Safety), 20*time.Second)
	defer cancel()
	usb, err := a.wirelessCheck(ctx, d)
	if err != nil || usb != p.USB {
		return fmt.Errorf("USB 來源或安全狀態已變更，未切換：%v", err)
	}
	id, err := a.db.Audit(ctx, store.Event{At: time.Now(), Device: p.Device, User: p.User, Session: p.Session, Kind: "tcpip", Result: "prepared", Detail: fmt.Sprintf("當次同意舊版網路偵錯；連接埠 %d；不自動連線或重送", p.Port)})
	if err != nil {
		a.databaseFault(err)
		return err
	}
	usb, err = a.wirelessCheck(ctx, d)
	if err == nil && usb != p.USB {
		err = fmt.Errorf("USB 來源已變更")
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		if e := a.executorFinishWireless(ctx, id, "aborted", err.Error()); e != nil {
			return e
		}
		return err
	}
	_, err = d.Client.Run(ctx, d.Serial, []string{"tcpip", strconv.Itoa(p.Port)}, nil, 4096, 10*time.Second)
	result := "success"
	if err != nil {
		result = "unknown"
	}
	finishErr := a.executorFinishWireless(ctx, id, result, "已嘗試切換；不重送，請重新掃描並在可信任網路手動連線")
	// A host transport restart invalidates every grant for this connection, even on timeout.
	a.mu.Lock()
	if w, ok := a.workers[p.Serial]; ok && a.views[p.Serial].Identity == d.Identity {
		w.cancel()
		delete(a.workers, p.Serial)
	}
	v := a.views[p.Serial]
	v.Selected = false
	v.Root = nil
	v.AutomationMode = "observe"
	v.Error = "TCP/IP 切換已嘗試；舊連線已失效，請重新掃描與手動連線"
	a.views[p.Serial] = v
	a.storeAuthorizations = make(map[string]bool)
	a.resumeBlocked = true
	a.message = v.Error
	a.mu.Unlock()
	if finishErr != nil {
		return finishErr
	}
	return err
}

func (a *Application) executorFinishWireless(ctx context.Context, id int64, result, detail string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err := a.db.Finish(ctx, id, result, detail)
	if err != nil {
		a.databaseFault(err)
	}
	return err
}
