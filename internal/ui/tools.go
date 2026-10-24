package ui

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

func (u *Window) toolEditor(kind string) *widget.Editor {
	if kind == "adb" {
		return &u.adb
	}
	return &u.adb
}

func (u *Window) updateToolDownloads(gtx layout.Context) {
	for _, item := range []struct {
		button *widget.Clickable
		kind   string
	}{{&u.downloadADB, "adb"}} {
		if item.button.Clicked(gtx) {
			if !u.toolDownloadBusy() {
				u.send(application.Command{Kind: "prepare-tool", Text: item.kind})
			}
		}
	}
	if u.toolDownloadCancel.Clicked(gtx) {
		u.send(application.Command{Kind: "cancel-tool-download"})
	}
	for _, item := range []struct {
		button *widget.Clickable
		kind   string
	}{{&u.checkADB, "adb"}} {
		if item.button.Clicked(gtx) {
			u.send(application.Command{Kind: "check-tool", Package: item.kind, Text: u.toolEditor(item.kind).Text()})
		}
	}
}

func (u *Window) toolDownloadBusy() bool {
	d := u.snapshot.ToolDownload
	return d != nil && (d.Status == "running" || d.Status == "canceling")
}

func (u *Window) toolCheckButton(kind string) layout.Widget {
	b := &u.checkADB
	return func(gtx layout.Context) layout.Dimensions {
		if u.snapshot.ToolChecks[kind].Status == "running" {
			gtx = gtx.Disabled()
		}
		return u.iconAction(b, iconRefresh, "偵測工具狀態", "依目前欄位檢查檔案與版本，不保存或切換工具", false, false)(gtx)
	}
}

func (u *Window) toolCheckStatus(kind string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		c, ok := u.snapshot.ToolChecks[kind]
		if !ok {
			return layout.Dimensions{}
		}
		if c.Path != u.toolEditor(kind).Text() {
			return u.note("欄位路徑已變更，請重新偵測工具狀態")(gtx)
		}
		rows := []layout.Widget{u.text("偵測路徑：" + c.Path), u.text(c.Detail)}
		if c.Version != "" {
			rows = append(rows, u.text(c.Version))
		}
		if !c.At.IsZero() {
			rows = append(rows, u.note("最後偵測："+c.At.Format("2006-01-02 15:04:05")))
		}
		return u.stack(rows...)(gtx)
	}
}

// A completed download must not overwrite a draft edited while it was running.
func (u *Window) receiveToolDownload() {
	d := u.snapshot.ToolDownload
	if d == nil || !d.Activated || d.ID == u.toolReceivedID {
		return
	}
	u.toolReceivedID = d.ID
	if u.snapshot.Closing == nil && d.ID == u.toolDraftToken && d.Kind == u.toolDraftKind && u.toolEditor(d.Kind).Text() == u.toolDraftText {
		u.toolEditor(d.Kind).SetText(d.Path)
	}
}

func (u *Window) toolDownloadButton(kind string) layout.Widget {
	b, label := &u.downloadADB, "下載官方 ADB"
	return func(gtx layout.Context) layout.Dimensions {
		if u.toolDownloadBusy() {
			gtx = gtx.Disabled()
		}
		return u.iconAction(b, iconExport, label, "連線 Google 查最新穩定版；確認後才下載封裝", false, false)(gtx)
	}
}

func (u *Window) toolProgress(kind string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		d := u.snapshot.ToolDownload
		if d == nil || d.Kind != kind {
			return layout.Dimensions{}
		}
		rows := []layout.Widget{u.text(statusParts(strings.TrimSpace(d.Name+" "+d.Version), d.Phase))}
		if d.Status == "running" && d.Total > 0 {
			rows = append(rows, u.note(fmt.Sprintf("%s / %s", mib(d.Bytes), mib(d.Total))), material.ProgressBar(u.theme, min(1, float32(d.Bytes)/float32(d.Total))).Layout)
		}
		if d.Status == "running" {
			rows = append(rows, u.iconAction(&u.toolDownloadCancel, iconBack, "取消下載", "取消本次下載，不變更目前設定", false, false))
		}
		if d.Path != "" {
			rows = append(rows, u.text("已驗證工具："+d.Path))
		}
		if d.Detail != "" {
			rows = append(rows, u.text(d.Detail))
		}
		return u.stack(rows...)(gtx)
	}
}
