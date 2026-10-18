# Go ADB UI

以 Go 與 Gio 開發的 Windows 桌面工具，供個人透過 ADB 同時監測多台 Android 裝置的 RAM，追蹤 App 記憶體用量，並在明確授權及安全限制下停止 App。

> **目前狀態：規劃與開發文件已建立，程式尚未實作。** 本儲存庫目前沒有 `go.mod`、可執行程式或已通過的程式測試；下列功能與操作說明均為實作目標。

## 支援範圍

- Windows x64、臺灣正體中文介面，使用原生 Gio 視窗，不使用 Web UI。
- Android 8 以上，同時監測 2～4 台裝置，支援 USB 與 Wi-Fi。
- 非 root 裝置具備主要功能；root 僅用於使用者同意後的補充監測。
- RAM 總覽、App PSS 排行、指定 App 持續追蹤、趨勢與本機歷史。
- 手動停止 App，以及「App PSS 過高」和「全機可用 RAM 過低」兩類自動停止規則。
- App 名稱採本機 APK 解析優先、Google Play 選用補足，並支援自訂中文別名。

本次不包含儲存空間清理、清除 App 資料、APK 安裝、任意 Shell、root 殺程序、系統服務或其他桌面平台。

## 重要安全原則

- 自動停止預設僅觀察，允許清單為空白；必須逐一加入非系統 App 並明確啟用。
- 前景 App 一律不自動停止；無法可靠判斷前景、身分、權限或資料新鮮度時，也不執行。
- 系統 App、桌面、輸入法及已知關鍵元件不得加入自動停止允許清單。
- 程式重開、裝置重連或 Android 使用者切換後，必須重新啟用自動停止。
- 停止 App 可能中斷通知、下載、播放及未儲存工作，不保證裝置加速或釋放固定 RAM。
- ADB 與 Android Studio 等工具可能共用伺服器，本工具不任意執行 `kill-server`。
- 不內附、不自動下載 ADB，也不在未經同意下安裝或升級執行環境。

完整行為與防護條件以 [專案規格](SPEC.md) 為準。

## 規劃預設

下列為可調整的規劃預設，不代表已完成實作。

| 項目 | 預設 |
| --- | --- |
| 裝置 RAM 總覽 | 每 5 秒 |
| 全 App 記憶體排行 | 每 30 秒 |
| 指定 App 追蹤 | 每 10 秒 |
| 歷史內容 | 裝置總覽與指定 App，不保存每次全 App 排行 |
| 歷史保留期限 | 7 天 |
| 資料庫容量上限 | 建議 1 GiB，可設定 |
| Google Play 名稱查詢 | 關閉，取得使用者同意後才可使用 |
| 自動停止 | 觀察模式，未啟用實際停止 |
| 最小化／關閉視窗 | 最小化繼續監測；關閉即停止工作並離開 |

## 開發與編譯需求

規劃查證日期：2026-10-18。實作時須固定相依版本並提交 `go.mod`、`go.sum`，不可把 `latest` 當作固定版本。

| 元件 | 規劃基準 | 說明 |
| --- | --- | --- |
| Go | 1.27.2 | 已確認本機版本可符合下列相依需求 |
| Gio | `gioui.org v0.10.3` | 官方 `widget/material` 與 `layout`；模組要求 Go 1.24.0 以上 |
| SQLite 驅動 | `modernc.org/sqlite v1.60.1` | 純 Go；模組要求 Go 1.26.0 以上 |
| ADB | 使用者安裝的 Android SDK Platform-Tools | 首次引導設定 `adb.exe` 路徑；無線配對須確認版本能力 |
| 作業系統 | Windows x64 | 正式交付的建置及實機驗收環境 |

上述 Gio Windows 建置及純 Go SQLite 方案預設不需要額外 C 編譯器。若後續工具或競態測試需要額外工具鏈，必須先取得同意，不可自行安裝。

### 實作完成後的預定檢查方式

以下命令供未來程式碼建立後使用，目前不能作為本儲存庫已可建置的證明。請在 PowerShell 的專案根目錄執行。

```powershell
go fmt ./...
go vet ./...
go test ./...
```

預定的 Windows GUI 建置命令：

```powershell
New-Item -ItemType Directory -Path .\dist -Force | Out-Null
go build -trimpath -ldflags="-H windowsgui" -o .\dist\GoAdbUI.exe .\cmd\go-adb-ui
```

`-H windowsgui` 用於隱藏主控台。正式驗收仍須實際啟動視窗、檢查中文顯示並連接測試裝置。

## 首次使用的預定流程

1. 自行安裝 [Android SDK Platform-Tools](https://developer.android.com/tools/releases/platform-tools)。找不到 ADB 時，程式提供官方說明與路徑設定，不自動下載。
2. 啟動程式並確認 ADB 路徑及版本。USB 連線需在手機開啟 USB 偵錯並同意 RSA 授權。
3. Android 11 以上可使用系統無線偵錯，分別輸入配對與連線連接埠；舊版需先經 USB，確認風險後切換 TCP/IP。
4. 選取裝置與追蹤 App。App 中文名稱無法取得時，保留原名或套件名稱，不自動翻譯。
5. 如需自動停止，先設定規則與允許清單，在觀察模式確認判斷，再明確啟用實際停止。

無線 ADB 僅應用於可信任網路。Google Play 查詢會將套件名稱傳送至 Google，未同意時不得執行背景查詢。

## 開發文件

| 文件 | 用途 |
| --- | --- |
| [SPEC.md](SPEC.md) | 功能範圍、資料定義、自動停止規則與驗收目標 |
| [docs/DESIGN.md](docs/DESIGN.md) | 頁面、互動、狀態呈現及 Gio 元件使用原則 |
| [docs/DB_SPEC.md](docs/DB_SPEC.md) | SQLite 資料模型、歷史保留、名稱快取與稽核 |
| [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) | 架構、ADB 邊界、排程、測試與交付要求 |
| [docs/PLAN.md](docs/PLAN.md) | 同一次完整交付的未完成待辦 |
| [docs/MEMORY.md](docs/MEMORY.md) | 跨開發工作階段的決策與現況交接 |
| [CHANGELOG.md](CHANGELOG.md) | 依日期整理的變更紀錄 |

文件使用臺灣正體中文、UTF-8 無 BOM 與 Windows 換行；Go 程式碼依 `gofmt` 格式。程式碼與文件分開提交，先程式碼、後文件，提交訊息採臺灣正體中文約定式提交且不含版號。
