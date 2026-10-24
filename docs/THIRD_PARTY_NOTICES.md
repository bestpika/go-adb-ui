# 第三方來源與授權

適用 Go ADB UI `2026.294.1`，文件基準 2026-10-30。本專案供個人使用，未授予本專案原碼開源授權。以下第三方元件依各自授權使用；不因隨附原碼而取得本專案的額外散布授權。

## Go 相依與工具鏈

直接相依版本固定於 `go.mod`，來源完整性校驗資料保存於 `go.sum`：

| 元件 | 固定版本 | 來源 | 上游主要授權 |
| --- | --- | --- | --- |
| Gio | v0.10.3 | https://gioui.org/ | Unlicense 或 MIT，依上游原文 |
| Gio 官方擴充／explorer | v0.10.3 | https://gioui.org/x | Unlicense 或 MIT，依上游原文 |
| Go x/exp/shiny／Material Design 圖示 | v0.0.0-20250408133849-7e4ce0ab07d0 | https://go.googlesource.com/exp | Go 程式為 BSD 類；圖示子目錄另附 Apache 2.0 |
| Go x/net | v0.55.0 | https://go.googlesource.com/net | BSD 類授權與 PATENTS |
| Go x/sys | v0.48.0 | https://go.googlesource.com/sys | BSD 類授權與 PATENTS |
| modernc SQLite | v1.60.1 | https://modernc.org/sqlite | Go 包裝與內含 SQLite 各依隨附原文 |

間接相依包含 `golang.org/x/exp v0.0.0-20250408133849-7e4ce0ab07d0`、`golang.org/x/image v0.41.0`、`golang.org/x/text v0.37.0`；完整模組圖另包含 `x/crypto v0.51.0` 與 `x/term v0.43.0`。完整版本及來源依 go.mod／go.sum；交付索引隨封裝產生，流程見 [開發架構](DEVELOPMENT.md#92-封裝與交付核對)，產物狀態見 [驗證紀錄](VALIDATION.md#6-產物與未驗界線)。

上表為導覽，不取代完整授權、著作權與元件聲明。`scripts/Package.ps1` 下載固定模組原碼後，從完整模組清單及目前 Go 工具鏈遞迴複製 LICENSE／COPYING／NOTICE／COPYRIGHT／PATENTS／OFL 等原文，保留各自相對目錄。找不到授權檔、缺版本或含 replace 時拒絕封裝，不靜默漏掉。

交付包的 `third-party/INDEX.md` 列出每個模組版本及其授權資料夾；`BUILD-INFO.txt` 另列執行檔的實際 Go 模組資訊。索引包含跨平台及測試相依，不表示全部均連入 Windows 執行檔；原文不可因表格摘要而刪除。工具鏈採 Go 1.27.2，建置不需要另外安裝 C 編譯器。

## 芫荽字型

官方 [v1.020 發行](https://github.com/ButTaiwan/iansui/releases/tag/v1.020) 的 `iansui.zip`，內含未修改的單一字重 `Iansui-Regular.ttf`。封裝自算 SHA-256：`28d58aef9b7a21c137945a4fd14138d6284a8573c0c1b123f6e5b708423348a6`，不是官方獨立認證。Copyright 2025 The Iansui Project Authors，SIL Open Font License 1.1。

完整授權原文位於 [OFL.txt](../internal/ui/fonts/OFL.txt)，隨字型內嵌，可由關於的資訊圖示閱讀；封裝腳本另複製至 `third-party/iansui/OFL.txt` 並列入索引。本摘要不取代原文；字型不是 gioview 素材，不修改字型或單獨販售。

## ADB

- 使用 Google Android 官方工具；[Platform-Tools 說明](https://developer.android.com/tools/releases/platform-tools)及 [Google 工具條款](https://developer.android.com/studio/terms)。
- 按下載才查 Google SDK 最新穩定版，核對當次版本、來源、官方 SHA-1 及條款後確認下載；完整性校驗不是獨立簽章。失敗不退固定版本、不背景更新。

### 離線測試資料

下表為固定測試資料，不是應用程式選擇最新穩定版的依據或失敗退路。ADB 的 SHA-256 為封裝自算值，不冒稱 Google 官方另提供該值。

| 工具 | 固定版本 | 官方封裝 | SHA-256 |
| --- | --- | --- | --- |
| Android SDK Platform-Tools | 37.0.1 | https://dl.google.com/android/repository/platform-tools_r37.0.1-win.zip | `45f4d63113e895ebde0c90f194099a4676b6ac653bd28d54314a9e022bbc1a99` |

- 以上 SHA-256 由官方封裝計算並固定於離線測試資料；取得時另核對 SDK repository 公布的 SHA-1。這是完整性檢查，不是供應商獨立數位簽章。
- 封裝內含第三方元件，不可用單一授權摘要取代全部聲明；程式保留 ADB 封裝全部檔案、`NOTICE.txt` 及其餘授權資料，重新散布須另核對全部條件。
- 本專案交付包**不內附 ADB 或使用者 HTML 匯出資料**。使用者依 [首次設定](SETUP.md) 選擇既有工具或當次確認下載；不安裝手機 helper、Java、Studio 或 USB 驅動，不改 PATH 或覆寫舊工具。

## 介面參考

`oligo/gioview` 僅作配置與風格參考，來源及使用界線見 [介面設計](DESIGN.md)。未將其程式、素材或字型納入相依或交付包，也不需要本機 `gioview/` 才能建置。若日後實際移植程式片段，必須另記來源檔案、版本資訊及必要 MIT 著作權聲明，不能以目前的「未納入」說明代替。
