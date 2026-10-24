package ui

import (
	"fmt"

	"gioui.org/layout"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

func storeSearchAlias(pkg string) string {
	if pkg == playstore.Package {
		return " Google Play 商店 谷歌商店"
	}
	return ""
}

func (u *Window) updateStoreEntry() {
	if u.page != playStorePage {
		u.storeEntryKey = ""
		return
	}
	v := u.current()
	if !v.Opened || v.Connection == "" || v.Identity.ID == "" {
		return
	}
	key := fmt.Sprintf("%s/%s/%s/%d", v.Serial, v.Connection, v.Identity.Session, v.Identity.User)
	if u.storeEntryKey != key && !u.modalOpen() {
		if v.StoreLoading || u.send(application.Command{Kind: "store-status", Serial: v.Serial}) {
			u.storeEntryKey = key
		}
	}
}

func storeActionReason(v application.View) string {
	if !v.Opened || v.Connection == "" {
		return "請先連線核對裝置"
	}
	if v.StoreLoading {
		return "正在偵測商店狀態"
	}
	if v.StoreError != "" {
		return "偵測失敗，請重新偵測"
	}
	s := v.Store
	if s == nil {
		return "請先偵測商店狀態"
	}
	if s.Device != v.Identity.ID || s.User != v.Identity.User || s.Session != v.Identity.Session || s.Install == "" {
		return "商店身分不符，請重新偵測"
	}
	if !s.Installed || s.Hidden || s.Suspended || !s.ForegroundKnown || s.Foreground || !s.DefaultSupported || s.Enabled < 0 || s.Enabled > 4 {
		return "商店狀態或能力不足，請重新偵測"
	}
	return ""
}

func (u *Window) storeRows(v application.View) []layout.Widget {
	rows := []layout.Widget{u.helpHeading("independent-store", "手動控制 Google Play 商店", "不必開始 RAM 監測或遊戲。只處理目前使用者的 com.android.vending，不影響 Google Play 服務。不保證阻擋跳轉或讓遊戲保活。手動停用不因關閉標籤或程式而啟用。"), u.text("手動停用後僅手動啟用；會影響更新、內購、授權與領獎。")}
	if v.Serial == "" {
		return rows
	}
	rows = append(rows, u.note(fmt.Sprintf("裝置 %s · 使用者 %d", v.Serial, v.Identity.User)))
	if v.Store == nil {
		rows = append(rows, u.note("尚未核對商店狀態"))
	} else {
		state := map[int]string{0: "已啟用，預設狀態", 1: "已啟用", 2: "已停用", 3: "使用者停用", 4: "停用直到使用"}[v.Store.Enabled]
		if state == "" {
			state = "未知"
		}
		rows = append(rows, u.card(u.text("商店："+state), u.note("最後核對 "+v.StoreAt.Local().Format("01-02 15:04:05"))))
	}
	if v.StoreError != "" {
		rows = append(rows, u.text(v.StoreError))
	}
	if v.StoreLoading {
		rows = append(rows, u.note("正在核對商店狀態；尚未變更設定。"))
	}
	label := "停用商店"
	if v.Store != nil && v.Store.Enabled >= 2 {
		label = "啟用商店"
	}
	if v.Store != nil {
		for _, old := range u.snapshot.Pending {
			if old.Device == v.Identity.ID && old.User == v.Identity.User && old.Install != v.Store.Install {
				label = "核對安裝變更"
				rows = append(rows, u.text(playstore.InstallationDifference(old, *v.Store)), u.note("舊紀錄不能套用到目前安裝。可先確認結束舊責任，再重新確認啟停；本次核對不改手機。"))
			}
		}
	}
	reason := storeActionReason(v)
	if reason != "" {
		rows = append(rows, u.note(reason))
	}
	rows = append(rows, u.actions(func(gtx layout.Context) layout.Dimensions {
		if reason != "" {
			gtx = gtx.Disabled()
		}
		return u.safety(&u.independentStore, iconWarning, label, "核對狀態並取得當次確認，尚不變更")(gtx)
	}, func(gtx layout.Context) layout.Dimensions {
		if v.StoreLoading {
			gtx = gtx.Disabled()
		}
		return u.iconAction(&u.refreshStore, iconRefresh, "重新偵測", "重新偵測商店狀態，不變更設定", false, false)(gtx)
	}))
	return append(rows, u.recoveryRowsFor(v, true)...)
}
