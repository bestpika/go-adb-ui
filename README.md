# Go ADB UI

以 Go 與 Gio 開發的 Windows 桌面工具，透過 ADB 監測 Android RAM、追蹤 App 用量，並在明確授權下管理 App 與 Google Play 商店。主要用途是觀察遊戲看廣告、跳商店後返回重啟的情況；不修改 Android 回收機制、不強制保活，也不保證改善或補發獎勵。

**產品版號：`2026.294.1`；文件基準：2026-10-30。** 現有執行檔為開發驗證產物，完整驗收、正式交付 ZIP 與公開發佈尚未完成。有效證據與產物狀態見 [驗證紀錄](docs/VALIDATION.md)，未完成工作見 [待辦](docs/PLAN.md)。

## 功能與範圍

- USB、Android 無線偵錯、ADB mDNS 探索與連線位址記憶；各裝置標籤獨立操作。
- 已安裝 App 清單、RAM／PSS 排行、指定 App 追蹤、趨勢、本機歷史與比較；未知值不當作零。
- 手動停止、預設僅觀察的自動規則、遊戲保護與診斷。
- 一般及非核心系統 App 手動／批次啟停，列表標示系統／一般／未知；核心、UID、桌面、輸入法及前景等防護保留。停止與自動規則仍排除系統 App。
- Google Play 商店專屬控制、原值復原與安裝變更唯讀核對；批次與商店頁共用證據。
- HTML 名稱／PNG 匯入、全手機共用自訂名、選用 Play 補查及 GitHub 名稱同步。
- 外部啟動請求追蹤與本機歷史，網址預設遮蔽；不保證捕捉所有跳轉或實際啟動成功。

支援目標為 Windows 10 22H2／Windows 11 x64、Android 8 以上及 2～4 台裝置。非 root 具備主要功能；其他機型、版本及多裝置效果不得由單機或假資料推定通過。功能、安全規則與預設值以 [專案規格](SPEC.md) 為準。

## 快速開始

1. 使用可信任的 Android SDK Platform-Tools，在「設定與診斷 → 工具」驗證保存 ADB；程式不內附 ADB，官方下載須另行確認。
2. 在連線頁核對 USB 授權，或依 Android 無線偵錯流程配對及連線；只在可信任網路使用，配對埠通常不等於連線埠。
3. 從首頁開啟裝置標籤瀏覽 App，再手動開始 RAM 監測；需要持續歷史時另選追蹤 App。
4. 依需求設定遊戲保護、手動啟停或觀察規則。選取清單不等於授權，風險操作均須固定目標並當次確認。

完整操作、遊戲診斷及隱私設定見 [設定指引](docs/SETUP.md)。本機資料位於 `%LOCALAPPDATA%\GoAdbUI`；搬動 exe 不搬移資料。手動停用保持至主動啟用，關程式不自動恢復；商店遊戲連動另依授權復原。斷線、當機或重開不保證復原，請保留原值證據，遇到異常依 [復原指引](docs/RECOVERY.md) 處理，不刪資料目錄或一律 enable。

## 開發與建置

| 元件 | 基準 |
| --- | --- |
| Go | 1.27.2 |
| Gio／Gio x | 0.10.3，使用官方元件與 layout |
| SQLite | `modernc.org/sqlite v1.60.1`，純 Go |
| 平台 | Windows x64／PowerShell |

完整相依固定於 `go.mod`、`go.sum`。一般建置不需額外 C 編譯器；安裝或升級工具鏈須先取得同意。`gioview/` 只是忽略的本機介面參考，不是建置相依，不修改或封入交付包。

在專案根目錄執行：

```powershell
go fmt ./...
go vet ./...
go test -p 1 -count=1 ./...
.\scripts\Build.ps1
```

輸出為 `dist/GoAdbUI.exe`，使用無主控台 GUI 旗標。建置唯讀驗證並嵌入 `VERSION`，不升版。產品版號只在使用者明確要求時變更，且不等於授權標籤、推送或公開發佈。隔離啟動、選用測試及封裝方式見 [開發架構](docs/DEVELOPMENT.md#9-格式建置與交付)，已知限制見驗證紀錄；真手機與外部服務操作須另取當次同意。

## 文件入口

| 文件 | 用途 |
| --- | --- |
| [README.md](README.md) | 簡介、快速開始與開發入口 |
| [CHANGELOG.md](CHANGELOG.md) | 目前版號的功能與限制摘要 |
| [SPEC.md](SPEC.md) | 功能、安全、資料語意與驗收需求 |
| [docs/DB_SPEC.md](docs/DB_SPEC.md) | 資料模型、格式相容、耐久與保留政策 |
| [docs/DESIGN.md](docs/DESIGN.md) | 頁面、視覺、互動與介面一致性 |
| [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) | 實作架構、並行、測試、版號及封裝流程 |
| [docs/MEMORY.md](docs/MEMORY.md) | 開發交接與容易誤改的維護界線 |
| [docs/PLAN.md](docs/PLAN.md) | 尚未完成的驗收與交付 TODO |
| [docs/RECOVERY.md](docs/RECOVERY.md) | 原值復原、安裝衝突與故障處理 |
| [docs/SETUP.md](docs/SETUP.md) | 設定、日常操作及遊戲診斷 |
| [docs/THIRD_PARTY_NOTICES.md](docs/THIRD_PARTY_NOTICES.md) | 第三方來源、完整授權及使用界線 |
| [docs/VALIDATION.md](docs/VALIDATION.md) | 有效證據、產物狀態及未驗限制 |

文件使用臺灣正體中文、UTF-8 無 BOM／CRLF；Go 依 `gofmt`。程式碼與文件分開提交，先程式碼、後文件；純文件工作只提交文件，提交訊息使用不含版號的臺灣正體中文約定式提交。
