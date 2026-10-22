# 第三方來源與授權

本專案目前供個人使用，未替本專案原碼新增開源授權。以下第三方元件仍依各自授權使用；不因隨附原碼而取得本專案的額外散布授權。

## Go 相依與工具鏈

直接相依固定於 `go.mod`，來源雜湊固定於 `go.sum`：

| 元件 | 固定版本 | 來源 | 上游主要授權 |
| --- | --- | --- | --- |
| Gio | v0.10.3 | https://gioui.org/ | Unlicense 或 MIT，依上游原文 |
| Gio 官方擴充／explorer | v0.10.3 | https://gioui.org/x | Unlicense 或 MIT，依上游原文 |
| Go x/net | v0.48.0 | https://go.googlesource.com/net | BSD 類授權與 PATENTS |
| Go x/sys | v0.48.0 | https://go.googlesource.com/sys | BSD 類授權與 PATENTS |
| modernc SQLite | v1.60.1 | https://modernc.org/sqlite | Go 包裝與內含 SQLite 各依隨附原文 |

上表為導覽，不取代完整授權、著作權與元件聲明。`scripts/Package.ps1` 下載固定模組原碼後，從完整模組清單及目前 Go 工具鏈遞迴複製 LICENSE／COPYING／NOTICE／COPYRIGHT／PATENTS／OFL 等原文，保留各自相對目錄。找不到授權檔、缺版本或含 replace 時拒絕封裝，不靜默漏掉。

交付包的 `third-party/INDEX.md` 列出每個模組版本及其授權資料夾；`BUILD-INFO.txt` 另列執行檔的實際 Go 模組資訊。索引包含跨平台及測試相依，不表示全部均連入 Windows 執行檔；原文不可因表格摘要而刪除。工具鏈採目前既有的 Go 1.27.2，不另外安裝 C 編譯器。

## AAPT2

- 使用 Google Android 官方工具；[官方說明](https://developer.android.com/tools/aapt2)。
- 安裝腳本固定 Google Maven `com.android.tools.build:aapt2:9.4.1-15978811` 的 Windows 封裝，並檢查同來源 SHA-1；這是傳輸完整性檢查，不是獨立供應鏈簽章。
- 官方封裝內含第三方元件，不可只用「Apache 2.0」一語取代全部聲明；安裝時一併保留原始 `NOTICE`／`LICENSE`。重新散布 AAPT2 時須另核對該封裝全部條件。
- 本專案交付包**不內附 AAPT2 或 ADB**。使用者選擇既有工具，或依 [首次設定](SETUP.md) 明確執行官方來源安裝流程；不安裝手機 helper。

## 介面參考

`oligo/gioview` 僅作固定提交的配置與風格參考，來源及提交見 [介面設計](DESIGN.md)。未將其程式、素材或字型納入相依或交付包，也不需要本機 `gioview/` 才能建置。若日後實際移植程式片段，必須另記來源、提交及必要 MIT 著作權聲明，不能以目前的「未納入」說明代替。
