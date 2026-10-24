# 開發架構與驗證設計

## 1. 用途與技術基準

本文件定義 Go ADB UI `2026.294.1` 的架構、開發與驗證契約，文件基準為 2026-10-30。功能與安全要求見 [專案規格](../SPEC.md)，已驗證內容與限制見 [驗證紀錄](VALIDATION.md)。功能已實作，完整實機、競態及作業系統操作仍待驗收。根目錄 `gioview/` 僅為外部參考，不計入實作或建置需求。

本工具以 RAM 觀察、安全停止及遊戲重啟診斷為目的，不承諾 Android 保活或改善。主要使用情境見專案規格；裝置診斷與測試結果只記於驗證紀錄，手機操作須取得當次同意。

| 領域 | 技術 |
| --- | --- |
| 語言 | Go 1.27.2 |
| 桌面 UI | `gioui.org v0.10.3`、官方 Material widgets 與 layout |
| 原生選檔 | `gioui.org/x/explorer v0.10.3`，背景執行、容量一結果通道回主 UI；Windows 補查原生取消／錯誤 |
| 資料庫 | `database/sql`、`modernc.org/sqlite v1.60.1` |
| 外部程序 | `os/exec`、context 取消、逾時及有限輸出 |
| 日誌 | `log/slog`，搭配有界輪替與敏感資料遮蔽 |
| 測試 | Go 標準測試、假 ADB、解析 fixtures、暫存 SQLite |
| 名稱與圖示 | 本機／ADB 共享路徑的 HTML 純資料匯入，Play 僅補查缺名 |

名稱及圖示不讀取 APK、不安裝手機 helper。HTML 來源只取套件、名稱及內嵌 PNG，Play 查詢須同意；自動補查須另行開啟並符合正 PSS 缺名條件，來源優先序依專案規格。

Windows 的 Gio 與上述 SQLite 方案預設不需要 C 編譯器。必要套件採官方來源、固定版本、最小安裝範圍；新增或升級 runtime 須另徵同意，不擅自變更其他環境。不得把未執行的測試寫成通過。

### 1.1 gioview 介面參考契約

- [oligo/gioview](https://github.com/oligo/gioview) 的 `example/basic/` 與截圖作為結構及外觀參考；根目錄 `gioview/` 為本機參考來源，不作本專案建置對象。上游內容可能隨時間更新，變更參考基準前須核對版本與 API。
- 介面實作先閱讀 `app.go`、`home.go`、`navi.go`、`view.go` 與 `file-explorer.go`，依 [介面設計](DESIGN.md) 第 1.1 節對應到本專案需求；比對範例的配置、視覺層次、字級、間距、配色及互動方式，不以參考範例取代產品安全契約。
- 參考基準的 `go.mod` 使用 Go `1.25.5`、`gioui.org v0.9.0` 與 `gioui.org/x v0.9.0`，本專案使用 Gio `v0.10.3`。範例 API 不視為直接相容；實作前逐一核對，優先使用官方元件，不因參考而自行升降版或新增 `gioview` 相依。若確有需要採用第三方元件，先說明原因與相依影響並取得使用者同意，再驗證及鎖定版本。
- 共用佈景須支援淺色／深色切換，主要版面驗證基準為 1920×1080、Windows 縮放 125%；以實際可用邏輯尺寸配置，兩種主題皆須保留可辨識的中文、焦點、狀態與安全入口。切換只改呈現，不變更裝置選取或操作授權，細節依介面設計第 1.2 節。
- 非同步選檔、查詢與背景結果仍須透過有界通道回到 UI 事件迴圈；不能照搬示範中背景直接修改畫面欄位、略過錯誤或直接結束程序的流程。選檔取消、錯誤與資源釋放須處理，正常關閉依第 3 節保留復原及稽核生命週期。
- 根目錄 `.gitignore` 以 `/gioview/` 排除整個本機參考資料夾，包含其巢狀 Git 資料；不修改、刪除或提交範例，不加入子模組，也不以 `replace`、本機路徑或相對素材讀取將其接入本專案。建置、測試與執行均不得依賴此資料夾存在。
- 文件提供上游專案入口與範例路徑，不以被忽略資料夾作為必要的相對連結目的地。更新參考基準須重新核對來源版本與 API 差異，不擅自改動使用者提供的來源。
- 上游採 MIT 授權，原文見上游專案的 `LICENSE`。若實際移植程式片段，須記錄來源檔案與版本資訊，保留必要的著作權及授權聲明；不因主程式授權就推定圖片或字型素材可直接散布。本專案未複製其程式碼或素材。

## 2. 目錄與責任

目錄責任如下，採樣協調由 `internal/app/` 負責。測試資料由各套件測試內建或在暫存目錄建立。

```text
cmd/go-adb-ui/          程式進入點
cmd/versiontool/        產品版號驗證、升版與耐久稽核
internal/app/          組裝、採樣排程、不可變快照、生命週期與關閉
internal/buildinfo/    建置嵌入的產品版號與開發版標示
internal/ui/           Gio 頁面、狀態呈現與集中封裝的圖表
internal/adb/          程序執行、固定命令模板、參數驗證與取消
internal/device/       裝置識別、transport、使用者、連線與能力
internal/memory/       記憶體模型、解析、程序與套件歸屬
internal/automation/   規則判斷、防護、仲裁與停止執行佇列
internal/store/        SQLite、migration、歷史查詢、保留與稽核
internal/config/       設定、資料路徑與驗證
internal/diagnostics/  有界日誌與本機診斷
internal/appname/      HTML 純資料解析、PNG 正規化、Play 查詢與名稱快取
internal/catalog/      App ID、語系、原名變體及全域別名合併
internal/githubsync/   固定 GitHub Contents API、驗證與 SHA 條件同步
internal/credential/   Windows 帳號 DPAPI 憑證保護
internal/external/     logcat 外部啟動事件、來源欄位與有界去重
internal/appcontrol/   一般 App 持續停用、雙份原值證據及手動還原
internal/tooling/      官方穩定版查詢、確認後下載、校驗與安全解壓
internal/game/         遊戲保護、觀察工作階段、程序與重啟診斷
internal/playstore/    固定商店狀態、當次同意、耐久復原紀錄與還原
scripts/               建置、隔離開關、封裝與升版入口
docs/                  開發文件
```

### 2.1 相依邊界

- UI 呼叫應用服務，不拼接 ADB 命令、不直接讀寫資料庫。
- ADB 執行層不決定自動規則；解析器為可獨立測試的純資料轉換。
- 規則引擎只依有效快照產生「停止意圖」，統一執行器重查防護後才可發命令。
- 資料庫提供明確的「稽核已提交」結果，不能以已入佇列冒充已落盤。
- 名稱模組只影響顯示，不影響裝置、使用者、套件與規則身分。
- 遊戲保護在統一停止執行器強制檢查，不能只由 UI 隱藏按鈕或規則候選篩選實現；保護排除優先於允許清單。
- 商店狀態服務與 RAM 停止引擎分開，只接受固定 `com.android.vending` 的當次授權操作及可信既有操作的精確還原，不提供任意套件停用 API。
- 獨立復原讀取器不依賴 SQLite 可開啟，供啟動診斷及資料庫故障時的有限復原；不執行復原檔內的任意文字命令。

### 2.2 介面實作分工與隔離測試

介面採「資訊密度適中、排版優先」，`internal/ui/` 使用應用服務命令與官方 Gio 元件，分工如下：

| 檔案 | 責任 |
| --- | --- |
| `window.go` | 視窗生命週期、不可變快照接收、widget 狀態與意圖派送；追蹤／規則／遊戲草稿分開 |
| `shell.go`、`components.go` | 固定安全頂列、寬窄導覽、內容捲動、集中佈景與官方 Gio 元件組合 |
| `actions.go`、`theme.go` | 官方圖示按鈕、安全短文字、根層滑鼠／鍵盤提示、三態主題選項 |
| `help.go` | 區標資訊圖示、中央可捲動說明與焦點；不派發裝置命令 |
| `pages.go` | 裝置功能資訊順序、卡片、任務套件選取及最多八項比較 |
| `app_picker.go`、`external_page.go`、`memory_unit.go` | 共用 App 草稿選取與分區排序、外部追蹤／歷史分頁及個別詳情、數字／KB／MB 分欄 |
| `stores.go`、`features.go`、`settings_page.go`、`catalog_page.go`、`language.go` | 獨立商店、外部紀錄、設定獨立頁、官方名稱表格與共用別名彈窗；唯一別名與各種草稿分離 |
| `device_tabs.go`、`navigation_style.go`、`installed.go`、`desktop.go` | 右工作區裝置分頁、獨立 deviceUI、低彩圖示導覽；固定表頭、緊湊工具列／底部狀態、大字用量與固定套件操作 |
| `control_page.go`、`app_dialog.go` | 持久批次成員與本次勾選分離、逐項結果；App ⋯ 的名稱／程序詳情、重試與次要捷徑，不直接操作 ADB |
| `popup.go` | App／單位／歷史範圍的官方浮動選單、觸發位置、視埠邊界、鍵盤與焦點捲動、透明背景隔離及暫時選單撤銷 |
| `field_toolbar.go` | 共用單行標籤、固定 40 dp 控制區、時間單位與官方 Editor；整欄換列及浮動選單標籤偏移 |
| `action_bar.go`、`subfunction.go` | 主要動作常駐／次要溢出貼附選單、沿用停用條件及焦點；採樣、追蹤、root、準備、程序與事件詳情的單層原頁彈窗 |
| `ranking.go`、`history.go` | 可靠套件資料列、程序／事件詳情入口、趨勢刻度與區間讀值；維持缺值／尖峰／工作階段語意 |
| `confirmations.go`、`modal.go` | 原頁置中確認、內容區遮罩、安全頂列例外、取消預設焦點、背景隔離、同意重設、過期與防重送；不取代後端核對 |
| `tools.go`、`tool_license_*.go` | 工具下載意圖、官方進度、取消與草稿保護；當次點擊才以預設瀏覽器開啟固定官方條款網址 |
| `connection_tool.go` | 連線頁與無裝置首頁主動要求生效 ADB 狀態，失敗才提供工具頁跳轉；不讀草稿或直接執行工具 |
| `settings.go`、`events.go`、`endpoints.go`、`diagnostics.go` | 分組設定與草稿驗證、凍結範圍的稽核查詢、手動連線記憶及本機診斷 |
| `layout_test.go` | 假資料快照、Gio 輸入路由與排版矩陣、選用 GPU 渲染截圖，不建立真實裝置服務 |

`serviceActions` 以 `Send`、`Emergency`、`CancelMaintenance` 為 UI 的應用服務邊界，測試可替換為意圖記錄器，正式 `Run` 使用 Application。UI 不直接存取 ADB、資料庫或由背景工作修改 widget；單 token 入列成功後防重送，佇列滿可重試。切換裝置不帶入別台套件草稿或規則／root 同意。

`editor` 集中組合永久短標籤與官方 `material.Editor` placeholder，維持單位及輸入，不把格式範例寫入草稿；IP:PORT 與配對碼均明碼。共用位址由碼空／非空選擇連線／配對，成功回報核對請求識別碼後才清除未變更的原碼草稿，不讓舊成功清掉新請求，不自動 connect；配對候選／記憶回填會清碼。`helpHeading`／`helpRow` 重用官方資訊圖示；停留只提示查看說明，點擊／鍵盤開中央說明，不派發裝置命令。測試涵蓋標籤、placeholder、說明焦點與背景隔離，以及錯誤、未保存、待復原及確認風險仍明示。

設定內容 `material.List` 使用完整可用寬度；`components.settingWidth` 只將一般文字及編輯器限制為 920 dp，同時收斂最小約束，維持窄窗與縮放下合法尺寸。清單及官方捲軸不套閱讀寬度上限。

探索中的 connect 列直接送 `connect-service`，固定 Discovery.ID、服務名、端點及原 Client；不讀或改配對／位址草稿。pair 列只回填並清碼。工作背景限時十秒、防重送，換工具／撤權／關閉取消；`Client.Connect` 只接受指定端點的 `connected to`／`already connected to`，不能將 exit 0 的失敗文字當成功。開標籤另核對可靠身分。

主題模式由 `internal/config/theme.go` 驗證及解析，`Theme` 為 `system`／`light`／`dark`，`Dark` 保存有效色；載入時若只有 `Dark` 欄位而無 `Theme`，解析為對應的固定偏好。`Application.Open` 唯讀讀取一次 Windows `HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize\AppsUseLightTheme`，於應用層快取；選回系統不重新讀取，沒有系統事件監聽或登錄寫入。`theme` 命令明確傳模式，成功不撤權，保存失敗則撤權。官方圖示來源為固定版本 `x/exp/shiny/materialdesign/icons`，提示與換行使用 Gio x 的官方組合，不依賴本機 `gioview/`。

一般測試不需要 GPU 截圖；明確設定以下環境變數才執行官方 Gio headless 渲染，輸出測試快照，不讀使用者資料或連接手機。未設定會明列跳過截圖案例，指定後渲染失敗則測試失敗，不安裝額外 runtime：

```powershell
$env:GO_ADB_UI_SCREENSHOTS = Join-Path $env:LOCALAPPDATA 'Temp\opencode\go-adb-ui-screenshots'
go test -p 1 -count=1 ./internal/ui -run '^TestLayoutScreenshots$' -v
Remove-Item Env:GO_ADB_UI_SCREENSHOTS
```

導航為單層安全頂列、左側 212 dp 功能導覽、右側工作區的 44 dp 裝置分頁與內容：首頁、八個裝置子頁、六個設定／診斷獨立頁及全域名稱／離線歷史。`navigationItems` 裝置路由為 `0、9、10、15／4、3／2、11`，全域為 `11、12／5、6、7、13、14、8`。route 1／9 為 App、10 批次、15 獨立 Play、11 外部、12 名稱，裝置預設 9。矩陣為首頁加 0～15、三尺寸、四縮放、兩主題，共 408 組。`showSettings` 直接導向，不自動保存；連線與空裝置首頁主動偵測生效 ADB，商店頁進入／換裝置唯讀偵測一次，進入全域外部頁僅查本機歷史。`frozenBody` 凍結 Disabled 背景的導覽／工具列／所有表格雙軸及閱讀錨點、丟棄排隊點擊、不安排名稱工作；模態及浮動選單共用此隔離，安全頂列不遮。取消只撤未送確認，footer 固定，關閉回可見觸發控件；切換頁面／裝置關閉暫時選單。Windows DPI／焦點／可及性仍須人工驗收。

所有頁面按桌面寬度分群，正文 16 sp、次要 14 sp；`desktopContent` 使用官方 component.Table 的 44 dp 表頭與 72 dp 列、雙軸捲動、頁首／條件工具列及固定底部狀態。App 名稱 18 sp、PSS 22 sp 靠右 MiB、不畫長條；標準 1920×1000／125% 合成情境至少六筆完整 App。右側停止／停用或恢復／⋯ 使用穩定套件 widget 與 Connection 防過期，⋯ 先開分組選單再進獨立詳情，不混入其他未知 UID。條件改變回頂，單純資料更新按首可見套件保錨點。共用 App picker 桌面左右分區，窄窗上下，已選不受搜尋隱藏。一般區段用細分隔線，風險／復原保留卡片；普通操作透明短文字或對應圖示，主要實底、危險紅框，保留 40 dp 圖示目標。

`fieldToolbar` 經 `actionsAligned(layout.End)` 使用官方 FlowWrap，普通 `actions` 維持 Middle；錨點鏡像同步各自垂直對齊偏移。`toolbarItem` 以固定欄寬、單行 14 sp 標籤、6 dp 間距及 40 dp 控制區組合，窄窗整欄換列；`toolbarEditor` 保官方 Editor 與永久語意名稱。單位錨點加上標籤高度及間距，時間欄為「最近時段」加輸入旁的「小時」。`shortButton` 最小高度最多保留 40 dp，避免清掉工具列約束或隨 72 dp 資料列撐高。`toolbarCheck` 使用官方 CheckBox，清除傳給內部文字的最小高度，以圖示及官方留白形成完整 40 dp 點擊區，避免只有外框對齊而文字靠上。幾何回歸須量控制真實高度／底緣與字形，不以文字的無界語意 viewport 冒充字高。

`actionBar` 將必要動作與可收納的次要動作分開，依官方文字量測及控件留白預留寬度；穩定 key 綁 activeTab／用途，選單開啟時凍結 hidden 列表，選前再驗 owner／page／Serial／Connection 及原停用條件。選取只轉交原 Clickable 的單次意圖，不繞過工具工作狀態或應用服務；全域安全及 App 右三不收納。焦點項停用時重設選單焦點，官方事件標籤恢復可用後才完成 focusPending，避免焦點指向尚未登錄的控制。`content`、`stack`、`section` 與名稱表格同步 List First／Offset、內距和累計高度，讓貼附選單使用真實錨點而不是舊滑鼠位置。

`subfunctionDialog` 使用共用 modalOverlay／dialogFrame、獨立 List、固定關閉與最大 880×640 dp，依內容縮高。開啟固定 owner、完整 Identity／Connection／Serial 及 pkg；每次更新先驗目標，派發採固定 pkg，不讀變動後的背景 editor。從追蹤子功能轉入匯入／別名／風險確認會替換原視窗，返回原可見觸發，錯誤及結果仍可見。靜態稽核／歷史詳情保存原紀錄的 Device／User，不綁另一手機；長原因在視窗內捲動，背景列數與閱讀位置不增加。root、準備及停止仍走原準備／確認及後端 guards，子功能開窗本身不授權。

`editor` 在持續設定頁以 `formRow` 組合：420 dp 以上左標籤占 25%、右控制占 75%，不足時完整重排為上標籤；13 項採樣／保存／安全欄位使用最小 480 dp 分欄。模態來源與選取維持 Top label，篩選採 fieldToolbar；`frozenBody` 以 `renderingBackground` 保留原設定欄位排列，不能因前景已有彈窗就讓背景改為 Top label。這些用途差異由介面矩陣明定，保留原 inline 驗錯、未保存、焦點、語意及保存撤權。所有基本控制仍為官方 Gio 元件，不導入 gioview 相依。

`popup.go` 使用官方 Menu／MenuItem，以前一幀觸發控件的內容區位置記錄錨點；工具列依 FlowWrap 排列校正座標，表格依官方欄寬與雙軸偏移定位，鍵盤開啟不取舊滑鼠位置。選單按內容量測、翻轉或內縮至視埠，Stack 的 Expanded 背景只使用 Stacked 量測後的 Min 大小，不能以 Max 撐滿。上下／Home／End 配合 List.ScrollTo 讓焦點可見，範圍搜尋 Down 回第一項。透明攔截層僅覆內容，外點不穿透，目標或 Connection 改變關閉；加入批次仍重核候選。說明／別名／App 詳情依內容縮高且有用途上限，footer 固定且長文獨立捲動；選取使用大型雙清單。用途彈窗的 `dialogBackground` 與浮動選單不同：固定寬度須使用 Max.X，compact 高度取 Min.Y，其餘取 Max.Y，並依實際尺寸繪製圓角，確保填色覆蓋完整面板。此層僅負責呈現，不變更資料庫、採樣與副作用授權。

表格的水平 `Dimensioner` 必須使用回呼的 `constraint`，即 Gio `Occupy` 預留直向捲軸後的視埠，不以外層 `Max.X` 計算或硬扣固定捲軸常數。`desktopColumn` 宣告最小 dp 寬及伸展權重，累計比例分配像素餘數以保持總寬精確；外部頁固定時間／裝置／操作，其餘依 1：1：2 伸展。名稱表格同樣依回呼視埠，以累計百分比邊界分欄，編輯操作按內容寬配置。正常桌面總寬不溢出，窄窗仍能捲到右側，放大後由官方 Grid 正規化位置；回歸測試須檢查真實視埠及操作邊界，不能只驗最外層尺寸。

`presentation.go` 只接非空欄位並翻譯內部狀態；原始名稱、URL、action、日誌及真錯誤不改寫。一般說明每區用圈ⓘ點開，hover 五百毫秒僅短名稱；焦點保留框線／鍵盤功能，不自動顯示底部 tooltip。無裝置不列整段空能力，錯誤、未保存、品質及當次確認風險仍直接見。語系選單用既有官方 `component.Menu`／`MenuItem` 組合，選取或 Esc 收合後回到控制焦點，不自動保存。

`ui/fonts.go` 內嵌芫荽及 OFL，`ui/help.go` 管理中央說明且不阻擋安全頂列。`adb/mdns.go` 沿共用排程探索，`app/discovery.go` 提供限時取消，探索總上限十二秒；工具查詢與取得的責任見下節。

裝置瀏覽由 `app/browsing.go` 獨立 browser context 核對身分，`device/catalog.go` 以目前使用者的全部及系統套件輸出交叉驗證，刷新上限三十秒、可取消，失敗保留舊清單；核實使用者／手機改變則不沿用舊清單與名稱。只有 monitor 明確啟動採樣；記憶選擇不恢復標籤或監測。`ui/device_tabs.go` 每個標籤持有獨立 Gio widget 實例，不複製使用中的 editor；切換當幀停止處理舊表單事件，名稱晚到結果按原 browser／worker 指標與 Session 拒絕。設定／ADB 變更、睡眠及可靠身分衝突會取消舊瀏覽並使關閉確認失效，舊 transport 別名不導向已關閉標籤。

`app/tab_closing.go` 以一分鐘單次確認固定完整 Identity／serial／Target／Endpoint；Target 為數字端點或精確 mDNS connect 名稱，Endpoint 為公告中核對的數字位址。Verify 與 disconnect 使用原始連線，不以公告 IP 替代 transport；mDNS disconnect 前重查可信 devices 清單中的精確已連線名稱，拒配對服務、任意 hostname 及全體目標。停止該裝置工作後共用三十秒期限等候、必要復原及遊戲結束，再斷線；公告解析在背景進行、不阻塞急停。失敗不移除標籤。獨立商店／一般 App 控制與手動停止可用已核實 browser，各自須專用確認；遊戲連動、自動規則及準備仍要求監測及原授權。

`stopping.go` 的 `manualStopTarget`／手動 guard 固定當前 Client、Connection、Opened 與完整 Identity，確認前後驗 context、安裝、前景及保護同意，先耐久稽核才送 force-stop；監測不是手動停止前置條件。共用 `stopTarget` 仍只取 RAM worker，禁止直接加入 browser fallback 以放寬其他路由。

關閉快照含步驟與實因，失敗重建同身分的最小唯讀 browser，不重開 sampler 或授權。端點驗證／斷線失敗，或 mDNS 缺公告時，只有成功且格式可信的 `devices -l` 回應再次確認原 serial 及指定 endpoint 都不存在，才允許已離線的冪等完成；offline 列、逾時或任意文字不可當證據。

`app/rebuild.go`／`store/rebuild.go` 在資料庫故障及單次確認後清空重建。先取消工作、關閉原 Store，確認四個資料庫路徑中已存在的項目均為一般檔案，再刪除已存在的 WAL／SHM／journal 與主檔，建立並關閉驗證空白新庫；不留備份、不熱換執行中的依賴。設定、獨立復原及其他檔案不動。完成或失敗均進入 `restartRequired`，`RequestClose` 可直接進入 `ready`，由下一次啟動載入新庫或重試故障處理。使用新庫時依一般流程取得監測及操作授權。完整契約見資料庫規格第 5.4 節。

`appname/html.go` 以 tokenizer 純資料解析，最多 32 MiB／2000 筆；不執行 script／事件或讀取外部資產。`icons.go` 只接受 PNG，輸入最多 1 MiB、每邊 2048／四百萬像素，正規化 64×64。UI 最多快取 128 張，不由可見列啟動名稱網路工作，不抓 Play 圖片。`app/name_import.go` 負責來源證明、預覽及原子保存；`ui/name_import.go` 負責本機與手機來源草稿，選檔不直接匯入。

子功能採原頁對話框、快捷採貼附選單，資料表／圖表及常用篩選留在主頁。`double_confirm.go` 為共通 500 毫秒 gate：同 proof 與 Command 的第二次完整點擊才授權，首擊僅提示；每幀觀察目標／選項變更並重設，token 新建丟舊排隊確認，送入佇列才鎖定。鍵盤完整按放產生 click，長按不當第二擊；別名與 picker 各自持有 gate，取消仍一次。風險文字直接列出，前景／保護例外只映射當次 proof；實質選取及 Play 隱私雙開關不移除。

`ui/name_import.go` 使用獨立來源清單與焦點，原頁不導航；來源、讀取與 Feature 預覽共用 `modalOverlay`，Back 撤 token 回來源，Cancel 關閉回觸發。`ImportRevision` 為請求回覆界線、`ImportBusy` 表示讀取，取消／新工作會呼 `importCancel`，失敗恢復來源且顯示錯誤。`app/action_confirmation.go` 為 root、規則啟用與整理資料庫準備單次 proof；root／rule 在函式邊界再核完整 Client／Identity／Connection，rule 比規則指紋。監測條件、root 限頻、急停、資料庫與規則防護均須成立。

### 2.3 官方工具取得

- ADB 管理與手動草稿偵測集中於工具頁。`config/tools.go` 以 os.Executable 推導 tools；根目錄改變不搬工具或資料。`tooling/latest.go` 有界解析官方穩定版，`app/tool_query.go` 非阻塞查詢後建立固定版本／校驗／根目錄確認快照，Installer 使用該快照，不重新查詢或換版。SDK 清單上限 8 MiB、hash 1 KiB，查詢三十秒；未知工具直接拒絕，不連網或執行。
- `internal/tooling.Latest` 只查 Google 官方穩定版，取得實際 SHA-1／SHA-256；`Lookup` 僅供固定離線測試，不是失敗退路。不接受自訂下載網址，僅 HTTPS／`dl.google.com`、最多兩次重新導向、單請求五分鐘／整項十分鐘；下載 64 MiB，解壓 128 MiB／512 項，拒絕不安全 Windows 路徑、重複與特殊檔案。保留完整內容／授權，校驗成功才有界執行 `version`，不送其他 ADB 命令。
- `adb.Exec.RunOutput` 保留分離且有界的兩個輸出；一般 Run 仍僅 stdout 且非零失敗。唯讀 `VersionOutput` 固定 version／五秒／每通道 4096，僅此查詢合併正常輸出；`tooling.Version` 共用於 ADB 下載、手動保存及偵測，下載須核對完整版本及精確 build。回傳僅可顯示的版本摘要，不洩漏任意工具輸出。
- `app/tool_check.go` 依命令傳入的欄位草稿檢查一般檔案，背景五秒、每工具防重送；快照深拷貝 ToolChecks，UI 比 Path 才顯示結果。偵測不保存、不換 Client、不掃 PATH 或執行手機命令，結果不影響下載入口。
- `app/active_adb.go` 以實際 Client 固定生效路徑，快照另帶 ActiveADB／ActiveADBKey，不共用草稿 ToolChecks；Client 更換取消舊偵測並更新識別，五秒背景結果須同 Client／key／ID，關閉取消、不執行手機命令。UI 每次進入連線頁或顯示無裝置首頁派發一次 `check-active-adb`，重繪不重送，只有 failed 顯示工具頁跳轉，切頁不清草稿或取消下載。Smoke 命令只回 skipped，即使注入 probe 也不執行。
- `internal/app/tools.go` 管理五分鐘短效單用確認、單項背景 worker 與不可變快照。進度經 `publish`，結果回應用迴圈決定是否保存／啟用，不阻塞命令、取消或關閉復原；Close 等待 worker，取消只清理本次唯一暫存目錄。
- 完整工具以同磁碟重新命名到新版本目錄，不覆寫既有目錄；先保存設定才更新記憶／client。原路徑改變或 ADB 遇遊戲／待復原則只保留檔案。新 ADB 停止 workers、撤銷確認及商店授權、阻擋自動重監。UI 僅在當次草稿未修改時同步新路徑。
- 一般測試注入 HTTP transport／Runner，不外連或執行真 ADB。選用 `GO_ADB_UI_TOOL_ARCHIVES` 指向含官方 `platform-tools.zip` 的本機資料夾，可驗內建雜湊與真實 ZIP 內容；版本命令使用假 Runner。這不等同真下載 GUI 或手機驗收。

## 3. 執行與 UI 模型

1. 主執行流程建立 Gio 視窗及事件迴圈，處理 `app.FrameEvent`、`app.DestroyEvent` 與重繪。
2. 背景工作負責裝置發現、採樣、解析、名稱、資料庫寫入及歷史查詢。
3. 背景工作產生不可變快照／事件，透過有界通道交給 UI；只有 UI 迴圈修改 widgets。
4. 快照帶裝置 ID、連線工作階段、Android 使用者與序號，舊工作結果不得覆蓋新連線狀態。
5. 頻繁快照可合併為最新狀態，不能因此丟棄停止稽核、錯誤或必要缺口事件。
6. 正常關閉先禁止新停止／停用意圖並取消一般工作，再有界核對及復原遊戲連動來源，完成稽核後離開；已確認手動停用維持停用。必要復原的 ADB context 與儲存須保持可用，不能先取消連線再宣稱已還原。
7. 已送出的 ADB 指令可能已生效；關閉或取消後仍須將不確定結果記為不明，不自動重送。
8. 同一 Windows 使用者以單一執行個體鎖保護；第二份程式只提示既有執行個體，不啟動第二套自動操作。
9. 異常結束、拔線或手機重開不能保證還原。啟動時即掃描本工具的復原紀錄；有未結案操作先提示核對，不自動再封鎖或跨裝置重送。
10. 全域緊急停用阻擋新的停止／停用，不阻擋經驗證的既有商店還原；復原失敗仍保留可見警告與耐久紀錄，不做無 UI 服務。

設定快照由 `config.Settings.Clone` 複製所有巢狀 map／slice，帳本由 `catalog.Document.Clone` 複製項目、別名指標、變體與待選值；保留 nil／非 nil 空集合、格式、順序及空字串清除標記。複製只隔離可變資料，不執行驗證或格式轉換；名稱帳本初始化使用空 Format 2，外部讀入與更新經正規化邊界。裝置身分、連線及副作用派發前的重新核對屬必要安全狀態檢查，與輸入驗證各自獨立。

外部追蹤在事件轉為本機紀錄時序列化已知型別並處理錯誤；任一事件編碼失敗，該輪不寫入資料庫，顯示編碼階段及可能缺口，不部分保存或自動重送。

## 4. ADB 執行契約

### 4.1 命令種類

以下僅說明固定模板，不應由 UI 執行任意輸入。實作前先確認 Android 版本與命令能力。

| 用途 | 模板／方式 |
| --- | --- |
| 列出裝置 | `adb devices -l` |
| 裝置總覽 | `adb -s <serial> shell cat /proc/meminfo` |
| App 排行 | `adb -s <serial> shell dumpsys meminfo --oom`，只讀含 PID 的 PSS 列 |
| App 明細 | `adb -s <serial> shell dumpsys meminfo <package-or-pid>`，按能力處理使用者與程序範圍 |
| 停止 App | `adb -s <serial> shell am force-stop --user <user> <package>` |
| 商店狀態 | `adb -s <serial> shell dumpsys package com.android.vending`，解析目標使用者區段、原始啟用值及有效可用狀態，不只看全域欄位 |
| 商店暫時停用 | `adb -s <serial> shell pm disable-user --user <user> com.android.vending`，獨立確認與復原紀錄完成後才可執行 |
| 商店恢復預設值 | 原始值為 `default` 時使用 `adb -s <serial> shell pm default-state --user <user> com.android.vending`，事先確認能力 |
| 商店恢復或明確啟用 | 原始值為 `enabled` 時使用 `adb -s <serial> shell pm enable --user <user> com.android.vending`；無紀錄的外部停用須另確認明確設 1，不作無條件通用還原 |
| 一般 App 停用／還原 | 合法固定套件及使用者，以 `pm disable-user`／原值 `default-state` 或 `enable`；雙份證據與派發前後核對，商店維持專屬政策 |
| 外部開啟紀錄 | 固定 `logcat -d -b system -v epoch -t 2000 ActivityTaskManager:I ActivityManager:I *:S`；前後 `pidof system_server` 核對 logger PID，不用來源 App PID 篩掉系統訊息 |
| 無線配對 | `adb pair <ip:pair-port>`，配對碼以可避免日誌與程序參數洩漏的方式送入 |
| 無線連線 | `adb connect <ip:connect-port>` |
| Android 8～10 TCP/IP | 指定 USB 目標，經當次確認後使用 `tcpip` |
| HTML 匯出檔讀取 | `adb/export.go` 固定 exec-out cat 與單一跳脫絕對路徑，只允目前使用者共享儲存區，輸出 32 MiB／單命令三十秒 |

- 裝置清單、配對與連線等主機操作本身不使用裝置 `-s`；所有裝置內操作必須綁定明確目標。
- 同時存在多個 transport 時，綁定可確認的 transport／serial 與工作階段；斷線後舊意圖失效，不改送新的同 IP 裝置。
- 套件、數字 PID／使用者、IP／連接埠及遠端路徑採各自驗證規則；不可只用一個寬鬆字元過濾器。
- 不經本機 Shell 不等於沒有遠端 Shell 語意；仍需安全跳脫，測試空白、引號、控制字元與注入字串。
- 使用者路徑都視為不可信資料。HTML 手機路徑須 clean、無控制字元且為目前使用者共享目錄；`/sdcard/` 映射至明確 user。讀取前後及確認時 VerifyBatch，固定 Client／Identity／Connection；不允任意 Shell、私有目錄或覆寫手機／本機來源檔。

### 4.2 逾時、輸出與錯誤

- 每項命令有 context、逾時、輸出大小上限、取消與明確錯誤分類。
- ReadIdentity 將查詢失敗與查得 boot_completed 非 1 分開，保留原錯誤鏈及取消／逾時；找不到 transport 不冒充 Android 未開機。
- 查詢可依失敗類型退避重試，但不能無限重試或累積過期工作。
- `force-stop` 等有副作用命令不因逾時自動重送，結果不明須停用並提示。
- 日誌記錄模板識別、耗時、退出狀態與已遮蔽的必要資訊，不保留配對碼或完整裝置診斷輸出。
- 操作／資料庫／排行／關閉錯誤經 `safeError` 去除控制字、遮蔽六位數字並限制 768 字元後，寫入獨立 2 MiB／三份備份輪替日誌；不以 SQLite 寫日誌。Exec 失敗只將 stderr 匹配為固定錯誤分類，不直接輸出任意內容、參數或 stdin。
- root 探測必須由使用者主動觸發，不執行 `adb root`、重啟 adbd 或提權修改；拒絕後回到一般監測。
- 商店停用／還原逾時後先重查實際狀態並保留未知，不盲目重送；還原失敗不切換成解除更新、解除安裝、資料清除、`suspend` 或 root。

## 5. 排程、品質與資源控制

### 5.1 排程

- 每台一個 ADB 工作槽，全域兩個，監測、遊戲診斷、HTML 取檔、停止前檢查及商店狀態變更／還原共用，避免隱藏並行超量。Play HTTP 不占 ADB 槽。
- 正常結束商店還原及停止前檢查為 Safety 優先；名稱用 `adb.WithNameRead` 保持 Background，另設 queuedReadKey 以 caller 的整輪 deadline 約束排隊，取得槽位後才起算單指令期限，保留排隊／執行錯誤分類。已執行的有界單命令不被普通 Monitoring 反覆取消，Safety 仍可取消。名稱整輪與單命令期限須符合規格，並共用全域／每台槽位，不保證採樣毫無延遲；其他背景工作仍可被較高優先取消。
- 外部追蹤使用 `adb.WithQueuedRead` 與監測同級 FIFO，不作可被採樣取消的 Background。唯讀單命令期限在取得槽位後開始，父整輪必須有 deadline，排隊仍受整輪約束；錯誤保留排隊／執行分類與原錯誤鏈。一般命令及所有副作用仍沿用原含排隊期限，不延長安全收尾。
- 預設 5／30／10 秒；不重疊執行同項工作，已錯過的 tick 丟棄，不補跑一長串舊採樣。
- 各 lane 首輪立即；排行 `rankRefresh` 為容量一的通知通道，手動更新合併至同 lane、可在本輪結束後觸發，不另起重疊查詢或自動開始監測。
- 查詢逾時依命令類型設定；慢裝置採退避或降頻，UI 顯示實際週期。
- 歷史查詢、圖表降採樣、清理及 HTML／PNG 解析各有有界工作量，取消頁面查詢時釋放資源。

### 5.2 新鮮度與連續成立

- 保存查詢開始／完成時間，以開始時間保守評估資料年齡；畫面另顯示最後成功更新。
- 以該資料設定週期的兩倍為過期上限，例如總覽 10 秒、指定 App 20 秒；裝置降頻不自動放寬可停止的安全上限。
- 前景及身分須在執行前重新查詢，綁定同一工作階段；重查後若有其他長工作插入或狀態變更，重新檢查。
- 規則持續成立只計有效且時間連續的資料；失敗、過期、缺口、條件不成立或工作階段變更都重置持續時間。
- 至少 30 秒且至少 3 筆只是兩個同時成立的下限；不能看到 3 筆就省略時間條件。
- 使用單調時間處理執行期間間隔，偵測系統時鐘跳動；重開後透過稽核保守恢復近期限次，時間不可信時不得放寬限制。

### 5.3 解析與程序歸屬

- 按 Android／廠牌能力選 parser，保留已知輸出 fixtures，遇到新格式回報不支援而非猜值。
- `dumpsys activity processes` 以行首 `*APP*`／`*PERS*` 標頭分隔程序，常駐程序沿用相同 PID／UID／明確套件核對，不跳過或合併至前一程序。短 UID 與標頭數字 UID 必須相符，複合 `u0a591i1` 的實際 UID 為 99001、不是套件的 10591；支援 app zygote 負隔離偏移並驗範圍。隔離／共享仍未知或另列，不放寬 AppMemory／停止歸屬；缺失／重複 packageList、重複 PID 及格式錯誤均使本輪失敗。
- package、UID、Android 使用者、PID 與程序名稱共同驗證；只看程序名稱前綴不足以做安全停止歸屬。
- 前景來源依能力選取並交叉確認；多視窗或來源不一致視為受保護／未知。單一「top PID」不可當所有版本的保證。
- `dumpsys procstats` 是系統累積統計，不能冒充本工具定時採樣歷史。
- 即時決策使用未降採樣資料；避免把 UI 的快取或排序快照當成停止的權威來源。
- 排行整輪最多 45 秒／512 程序；前後生命週期採每批 32 正數 PID、固定 `sh -c` 模板與位置參數，最多三十二次生命週期 ADB 往返。單 Shell 仍 8 秒，停止／商店／關閉期限不隨排行放寬。`meminfo --oom` 的 OOM 群組總計不算程序；parser 亦相容一般 process 區段、存在時優先只取該段，拒重複 PID。嚴格核對 marker、PID 集合、重複及數量；缺／拒讀 stat 保留未知，不用逐 PID 慢速 fallback、不以名稱猜套件。UID／使用者／明確 packageList／start／安裝前後及裝置證據仍全部核對。
- App 用量篩選僅在 UI 比較既有 PSS bytes；數字及 KB／MB 單位分欄，預設 MB、切單位不換數字。先驗證十進位非負整數及所選單位的 int64 乘算上限，無效時明示且不放寬條件。各 deviceUI 獨立，不改排程、樣本品質、套件歸屬或授權。

## 6. 遊戲觀察與商店狀態契約

### 6.1 遊戲保護與診斷

- 保護身分為裝置＋Android 使用者＋套件，不以目前前景推測保護是否結束；保護名單可保存，但遊戲工作階段與有副作用授權不跨重連延用。
- 遊戲由使用者明確選取，不硬編碼遊戲清單、不以 Unity 作為功能條件或原因分類；使用者提供的 4 GB 是裝置背景，不硬編碼為採樣的 `MemTotal`，仍依裝置讀取並保存來源。
- 遊戲前準備只呈現允許清單與可靠背景候選，停止逐一經過確認、保護與稽核，不提供能避開防護的快速清理路徑。
- 遊戲期間配合總覽的 5 秒排程安排輕量前景／程序查詢，PSS 仍為 10 秒；能合併的資料重用，其他查詢序列共用工作槽，避免每輪完整傾印或不受限提高頻率。
- 使用可取得的程序啟動線索辨識 PID 重用與多程序變動；來源不足時只回報觀察，不推斷確定重啟或原因。遊戲內廣告不一定造成前景套件變動，提供手動標記而非保證自動偵測。
- Android 11 以上僅在能力及身分範圍可確認時取得系統退出原因；不支援或未回報低記憶體原因不代表一定非 RAM 問題，缺證據保留未知。
- 使用者回報、輪詢程序觀察及系統退出原因分開保存。輪詢可能漏峰值、短暫商店跳轉或快速重啟，診斷不能宣稱完整重現 Android 內部生命週期。
- 提供開發人員選項／背景及省電限制的人工檢查，不自動寫入 Android 設定、改回收優先序或修改遊戲。

### 6.2 固定商店停用與精確還原

裝置獨立「Google Play 商店」頁使用已驗證 browser，不必 RAM 或遊戲；Origin=independent／Game 空為不可變雙份證據。僅 Origin 空且 Game 非空的 `GameLinked()` 屬遊戲連動，停止／結束、領獎異常及正常收尾可依同意自動精確復原；所有自動路徑略過手動來源。手動啟用另用當次單次 token／原操作 ID／安裝／原值核對。`RequiresRecovery()` 將已確認 Independent disabled 排除退出阻擋，但不改 Closed 或刪證據；未知及未完成仍待處理，無來源舊證據不猜成遊戲。連線撤權與共同三十秒期限照安全契約處理。

商店頁與批次的商店項目共用 `prepareManualStore`／`runManualStore`，固定 Client／Connection／完整身分、State 與原值；派發前再核，雙份證據僅在商店服務保存。商店頁每次進入／換裝置唯讀偵測一次，重繪不重送；動態單一主按鈕與重新偵測分離，未知／載入／失敗／身分不符不可操作。`refreshStore` 核 Client／Connection／身分並拒晚到。

商店 `Enable` 只在外部停用 2～4、無未結案紀錄且當次確認下明確設 1；先雙份保存 `Action=enable`／原停用值，再查、派發及讀回。`CheckEnable` 只連續兩次唯讀：現 1 記 enabled、原值記 aborted，其他拒，禁止自動重送。enable 紀錄不可交給 Restore 還原成停用。schema 7 保護 Action／原始證據、可讀安裝資訊及唯一未結案 scope；來源 schema 1～6 先一致備份，既有 migration 與空 Action checksum 不變。

`ParsePackage` 計算 Install hash 並投影可比較的值型別 `Installation`，包含 CodePath／FirstInstallTime／Version／LastUpdateTime／UID。商店 Operation 末尾使用 `json:",omitzero"`，零值不序列化以維持缺欄位紀錄的 checksum 相容，不能把目前資料補進舊紀錄。`sameEvidence` 與 SQL 均固定此原始證據，格式及 migration 相容契約見 [資料庫規格](DB_SPEC.md#6-資料格式與開啟防護)。`InstallationDifference` 只顯示可得差異及可能原因，不能憑 UID／時間推定可信更新來源。

安裝不符時產生 `ResolveInstall` proof，保留舊 Operation／Install／Original，State 固定目前完整安裝與狀態；`runManualStore` 使用同一 Client／Connection guard 後呼叫 `ResolveInstallation`，不呼叫 Set。服務對帳後要求同 scope 唯一可信未結案紀錄，兩次 Inspect 完整 State 相同且等於確認值、同裝置／使用者、已安裝而 Install 不同，才存 aborted 與原因；舊證據不動，也不冒稱 restored。手動／遊戲／enable 皆可唯讀結案，該筆不再自動還原；後續啟停另取確認。批次 prepare 遇 ResolveInstall 直接指引回商店頁，不把結案作為批次執行項目。

`Client.PackageManagerHelp` 在同一排程槽唯讀執行固定 pm help／八秒／stdout 64 KiB、stderr 4096。只在完整標頭與 enable／disable-user／default-state 語法齊全、stderr 空時接受退出 0 或 Android 相容的 255；取消、超限及其他退出拒絕。StoreBackend.Inspect 逐步包裝身分／套件／前景／還原能力錯誤並保留錯誤鏈；真正停用與還原仍非零即失敗，不重送未知變更。

1. 以唯讀查詢確認套件、目前使用者、可用能力、原始啟用設定與實際可用狀態；商店須非前景、未隱藏／暫停，且能還原原值。`default-state` 等命令不支援時不以明確 `enable` 冒充相同狀態。
2. 固定目標僅 `com.android.vending`。原始 `default` 與 `enabled` 分別保存；已停用或已有待復原項目不重複建立操作，也不碰 `com.google.android.gms`。
3. 當次確認後，先耐久保存資料庫稽核與獨立復原檔，再重查目標並派發停用；紀錄需涵蓋命令可能在任意時點已生效的中斷情況。格式及對帳契約見 [資料庫規格](DB_SPEC.md)。
4. 送出前及完成後均重查；結果不明停止後續有副作用流程並保留復原責任，不憑退出碼或工作階段結束就刪除紀錄。
5. 遊戲連動正常結束可用當次同意復原，手動頁停用僅主動啟用並確認才處理；重開／重連須重新同意。只在原裝置、原使用者、安裝及現值可信且無外改疑慮時精確恢復原值並讀回。
6. 查到已為原值時核對結案；狀態與原值／預期值都不符、原使用者不再是目前使用者或安裝身分變更時，改提示人工核對，不自動覆蓋。
7. SQLite 失效時只允許依完整獨立紀錄、先記錄嘗試及當次確認精確還原；不能以救援模式重新停用或啟用任意套件。兩種儲存皆不可用時提供人工指引，不再派發程式修改。
8. 預設關閉，不把記憶體規則、Play 網頁名稱查詢同意或保存的復原紀錄當成停用授權；系統拒絕時安全失敗，不解除更新、卸載、清資料或提權。

以正常領獎為優先；使用者回報停用商店影響領獎時，禁止該遊戲工作階段的新停用，依身分核對、原值精確還原及未知保留流程處理，保留監測與遊戲保護，該遊戲後續不使用商店阻擋且不自動重試。獎勵是否取得通常不能由 ADB 可靠判斷，回報以人工事件保存，不承諾自動偵測、判定因果或補發獎勵，不自動重播廣告或操作遊戲。

獨立紀錄的安全替換、同步落盤、截斷／損毀辨識與 Windows 強制結束情境須實際測試；SQLite 與 ADB、獨立檔案之間不存在跨系統原子交易。人工復原模板見 [商店復原指引](RECOVERY.md)。

獨立商店的手機端手動啟用由 `CheckIndependentEnabled` 處理，與 `Restore` 的精確原值還原分開。當次確認固定舊操作、Connection 及觀察到的 enabled 0／1；服務對帳 canonical 證據後兩次 Inspect，要求可靠目標／安裝相同且兩次完整 State 一致，從不 Set。等原值記 restored；不同原值記 aborted 加外部啟用結案 Detail，不將它解讀為「從未派發」。保留原始證據；無 DB 時僅可依可信獨立檔保存唯讀結案。重新停用僅接受唯一同範圍 Independent 舊紀錄，以 PreviousOperation 在新風險確認中明示先結舊、成功後另建新 ID 並以目前值為 Original；任一核對或保存失敗不派新停用。此流程不接管遊戲來源，未知不重送，取消為預設，確認限當次單次使用並受期限約束。

### 6.3 App 批次停用與啟用

- 批次候選及單列啟停允許一般與更新系統 App，不另設進階開關。`device.AppControlCritical` 共用靜態核心清單，供候選、加入及操作原因使用；App、選取視窗及批次列表從目前安裝清單與 SystemPackages 顯示系統／一般／未知，不猜缺少分類。Google Play／商店別名只用於搜尋，不取代名稱帳本或安裝證據。商店在協調層分流，`AppControlBackend` 仍拒商店及其他關鍵套件。混合確認列商店風險，商店完成同步 Pending／讀回；`controlGuard` 以 `RequiresRecovery()` 阻擋未知責任，允許有意手動 disabled 後續一般 App。
- `appcontrol.Service` 的 package 原值證據與商店服務分離，`device.AppControlBackend` 不以 System 旗標單獨拒絕，只用固定命令並核對核心套件、核心／共用 UID、桌面、輸入法、前景、隱藏／暫停及安裝狀態；UID 須屬目前使用者，appId 10000～19999 且唯一歸屬。活動遊戲、保護名單及商店責任也阻擋新停用。HOME 使用 `resolve-activity --components`，與輸入法共用嚴格的單一元件解析；套件或 activity 缺失、多行或額外文字均拒絕，不從最後一個字詞猜測。Android 拒絕時保留錯誤，不重送或改用 root、卸載及清資料。停止、自動規則與遊戲前準備仍排除系統 App。
- 一批 1～128 個套件，固定 Client、Connection、可靠身分、安裝指紋及原值；popup 列完整目標。先 SQL `app-control` 與 checksum 獨立檔耐久，再重查送出，讀回 3 才標 disabled。一般 App 不解除安裝、不清資料、不以 root 繞過政策。
- disabled 是持續目標，不納商店 Pending、不擋正常關閉。手動新確認才精確還原原值 0／1，急停及保護名單不阻擋可信還原；DB、身分、安裝、能力及前後讀回仍核對。每項三十秒，逐項結果；任一錯誤暫停其餘，未知不重送、不自動回滾，連線／工具變更與關閉取消剩餘工作。
- 雙份都一致不重寫；缺份或進度不一致才對帳，原始證據不同拒絕。SQL 防改／未結案防刪、獨立檔有界讀取；重開對帳不是自動啟用。
- `control-list` 僅在可靠開啟標籤與同 Connection 保存 Settings.ControlLists，以 ID／User 為 scope，成員排序去重、先保存再發布；每 scope 128、最多 1000、整份設定 1 MiB。清單與當次 checkbox／操作授權分離，不查 ADB、不因保存而停用。
- `prepare-app-enable` 優先 Restore 本工具原值，其他已停用 2／3／4 則確認明確 Enable 至 1。Operation.Action=enable 與 Original 雙份不可改，Action 空以 omitempty 相容既有 checksum；SQL 驗證狀態與結案。未知再次確認走 `CheckEnable` 兩次 Inspect、不 Set，現為 1 結案 enabled、仍原值結案 aborted，其他拒；aborted 後另新確認才可重試。逐項已符合可跳過，錯誤仍停後續。

## 7. 名稱解析與網路邊界

- HTML／PNG 全部視為不可信資料，限制輸入、筆數、單圖位元組及像素，不執行腳本或外部載入。重複套件／欄位、無效 UTF-8、缺圖或格式錯誤拒絕整次匯入。
- 預覽含新增／更新／缺名統計與實際名稱圖示；五分鐘單次確認才寫入 `name-import/all`，取消／過期／換裝置不套用。snapshot 及圖示複製避免 UI 修改 private proof。
- Play 頁面解析只接受結構化 App 名稱或同套件 canonical 配合 og:title；拒驗證頁、非 App 頁、其他套件重新導向，不以一般 title 猜名。
- Google Play 請求只允許必要的 HTTPS 商店來源與安全重新導向，不接受任意使用者提供 URL 作為查詢目的地。
- 同意狀態在派發 HTTP 工作前重新確認；撤回同意取消尚未送出的工作，已送出的請求無法撤回。
- 解析失敗、限流及無商品頁均有負面快取與退避，網路或名稱失敗不得影響 RAM 監測與規則身分。
- 完成或失敗後只清理本工具建立的暫存檔；不遞迴刪除使用者指定的廣泛路徑。

### 7.1 名稱帳本與 GitHub

- 帳本 Format 2 的 Entries 以 ID／canonical locale 去重並保留原名變體，Aliases 以 App ID 保存全手機唯一名稱，空字串為清除標記；未知原名語系 und。啟動 `importLegacyAliases` 收集所有手機 Settings.Aliases／LocalizedAliases 與 Format 1 Entry.Alias，相同值合併、不同保 LegacyAliases 待選，已有 canonical 值含清除標記不回灌。DB 保存成功才發布，原舊設定不刪；損壞帳本拒絕覆寫。舊 app_name 只投影文字至帳本，成功後才精確刪該 kind 與圖示；不動其他紀錄。
- `catalog.SetAlias` 統一保存及清除；`alias` 與 `catalog-alias` 共用 catalogWrite 串列鎖及持久化路徑。`Name.Choice` 依唯一自訂名、HTML und、帳本繁中／英文／und、Play、ID；UI 與確認原名退路一致。名稱表格只列非空自訂名／待決項，每 ID 一列，匯入入口另提供全量預覽。
- `app/names.go` 每兩秒選最久未嘗試的正 PSS 缺名候選，不依 UI 可見列。PlayConsent 與 AutoPlayNames 皆需明確開啟；手動可查單筆。單項十五秒、HTTP 十秒、每兩秒最多一項，Play 快取與負退避持久保存。nameChecks 最多一萬，晚到依 generation／consent／worker／Session／Connection 拒絕；撤回、清除或匯入取消舊工作。Play 結果僅存有界快取、不寫入長期帳本，避免繞過清除。注意 Play 持久化會取得 app.mu，不可反向在 app.mu 下取得 Play.mu。
- Repo／File 為非秘密設定；PAT 只在 `github-pat.dpapi` 以當前 Windows 帳號保護，Snapshot 只 PATSet，不回填明碼。密文綁定 Repo／File，讀取上限 64 KiB；設定不符或格式無效就拒用。一般設定保存失敗回復原密文／原生效設定，回復失敗撤銷目前工作階段憑證並提示；成功變更設定取消舊 generation 並清除 running，不能把已送出的 PUT 當成已撤回。DPAPI 不保證抵抗同帳號惡意程式。
- `githubsync.Client` 只固定 HTTPS api.github.com、不跟重新導向；驗 owner/repo、相對路徑、預設分支及有界 JSON，Authorization 只 header。啟動背景只讀合併；手動先讀最新，再 popup 固定 branch／SHA／本機快照與衝突選擇。每 App 使用官方 Enum／RadioButton 單選保留本機或一個遠端值，backend 在建 worker 前拒同 App 多選；未決舊別名須先回名稱頁選定。revision 以完整本機 document 計算，含待決值；SHA 條件更新、不強制覆蓋，語意相同不 PUT，未知更新最多讀回核對而不盲重送。
- 可讀 Format 1，Wire 只輸出 Format 2 的 ID／locale／name／原名變體及全域 Aliases，不含 Source 或本機 LegacyAliases；未決多值拒輸出、空字串保清除意義。不含手機識別、安裝歸屬、URL、logcat、圖示或 PAT。公開 repo 與 Git 歷史風險永久明示。假 HTTP 由 githubFactory 注入；一般單元與 Smoke 不真外連。

### 7.2 外部啟動紀錄

- `external` 純解析 ActivityManager／ActivityTaskManager START，來源是 payload `from uid`，目標使用者是 START u；metadata PID 必須是前後一致的 system_server，不能靠 tag 或時間接近猜來源。單一 owner 才歸套件，共用 UID 候選另列，請求不標成功。
- 全部或多選來源；Connection／Client／ID／Boot／User 固定、獨立於 RAM worker。每輪完成後等三秒，單次 logcat 八秒／512 KiB／2000 行，整輪四十五秒含排隊、前後身分、套件清單與保存；與監測同級且不可互相預占。`VerifyBatch` 用固定唯讀 sh 模板合併四項身分查詢、嚴格四行解析，每輪七趟並完整核對前後證據。失敗顯示當前階段；首批只建基準，不回抓／清手機 log，真正失效仍停止、不自動續抓。
- 游標區分重讀與同時戳真正多筆，時鐘回退停止、buffer 缺口明示。只留解析後匹配事件，SQL commit 才顯保存；畫面最近 500，URI 預設遮蔽、明確展開，SQLite 未加密、不自動開網址、不寫一般日誌或傳 GitHub。系統截斷 URL、WebView／代理／跳轉等限制不可補造。
- `launch_events` 隨歷史設定清理，參數化查詢每頁 200、接收時段 1～8760 小時、文字／來源與 ID 游標。歷史一律用 `TraceHistoryKey`，與 serial 的即時狀態分開，追蹤進行中可完全本機查詢；queryID／DB 指標／scope／關閉核對拒晚到覆寫，續頁另驗相同時段及來源，指定來源空值不放寬成全部。UI 分頁分離草稿／捲動／結果，個別詳情開啟重設 URI 遮蔽。`stop-trace`／取消確認在資料庫故障時仍可派發。
- 全域頁嚴格以 activeTab 空判定，僅歷史、預設 `history:all`，不借殘留 current 裝置；裝置頁只自己的 live／history。只有 `LaunchQuery.AllScopes=true` 允空裝置，SQL 回真正 device／user_id／id，載入 Event.RecordDevice／RecordUser／RecordID 而不寫入 payload。跨 scope 用全域 ID 降冪 keyset、首頁凍結時間窗，指定範圍失效拒絕；表格及詳情保留每筆所屬裝置，不混另一手機 Names。

## 8. 測試矩陣

| 類別 | 必要情境 | 驗證重點 |
| --- | --- | --- |
| 記憶體解析 | Android 8 起、不同廠牌、缺欄、空輸出、格式改變、逾時 | 單位、NULL、品質、未執行與失敗區別 |
| 歸屬 | 多程序、PID 重用、共用 UID、多使用者、工作設定檔 | 不重複彙總、不跨使用者停止 |
| 排程 | 2～4 台、慢裝置、很多追蹤、取消、HTML 取檔與 Play 補查 | 並行上限、無過期堆積、UI 不凍結 |
| 規則 | 持續時間、樣本數、恢復門檻、冷卻、限次、多規則同時成立 | 不提前觸發、不繞過裝置限制 |
| 防護 | 前景、分割畫面、未知前景、系統 App、空允許清單 | 不發停止命令 |
| 遊戲保護 | 遊戲在背景、超過 PSS、與允許清單衝突、跳商店、追蹤依賴刪除 | 遊戲不被自動停止，保護優先，手動追蹤不誤刪 |
| 遊戲診斷 | PID 重用、程序重建、僅畫面重載、缺口、退出原因缺失、手動標記 | 來源／未知分開，不誤判低記憶體、不宣稱抓到所有廣告 |
| 商店停用 | 當次同意、固定套件、原本停用／暫停、前景、能力不足、稽核或復原檔失敗 | 不越權、不解除更新、不動 Play 服務、前置失敗不發命令 |
| 商店復原 | 原值 default／enabled、逾時、各中斷點、斷線、重開、使用者切換、外部修改 | 精確還原、先讀回、不盲目重送、不跨使用者、未知保留待復原 |
| 領獎優先 | 使用者回報異常、還原成功／未知／失敗、停止該遊戲阻擋 | 精確還原、不再派發新停用、保留監測及保護、不假判領獎或補發 |
| 復原儲存 | SQLite 損毀、獨立紀錄損毀、雙份不一致、滿碟、歷史清理、對帳 | 可有限救援、不執行任意指令、不刪未結案、不重複記錄 |
| 路由 | 斷線重連、相同 IP 換裝置、使用者切換、雙 transport | serial／transport、使用者、套件與工作階段正確 |
| 有副作用命令 | 逾時、程序取消、稽核失敗、執行後落盤失敗、關閉 | 不自動重送、結果不明、解除啟用 |
| 資料庫 | migration、重開、WAL、滿碟、7 天／1 GiB 預設、修改保留設定、較新 schema | 含附檔容量、非硬性配額、不覆蓋使用者資料、不丟必要稽核與待復原資料 |
| 名稱 | 本機／ADB HTML、PNG 邊界、預覽來源失效、缺名、同名 App、更新、多語原名與相容資料 | 純資料解析、單次確認、原子保存、來源優先序、自訂名及既有資料保留 |
| Play 名稱 | 未同意、撤回、下架、地區限制、改版、限流、斷網 | 不偷查、不影響監測、退回套件，與商店停用同意獨立 |
| Windows UI | 1920×1080／125%、其他常見 DPI、淺色／深色切換、中文／空白路徑、中文字型、最小化、關閉、第二執行個體 | 中文／長名稱與卡片不因縮放遮擋、兩種主題狀態清楚、切換不改目標或授權、回應與安全生命週期 |
| 介面範例整合 | 固定範例的外觀比對、側邊導覽、分頁、確認視窗、選單、選檔取消、鍵盤與焦點 | 配置／層次／字級／間距／配色風格接近範例、官方元件優先、全域停用與待復原可到達、目標不誤切換、無背景直接改 UI |
| 本機參考隔離 | 不含 `gioview/` 的乾淨檢出版本、來源歸屬及授權檢查 | 本專案可獨立建置／測試，不讀取參考素材、不依賴本機 `replace`，移植片段保留聲明 |
| 產品版號 | 未要求升版、同日多次、跨日／跨年、閏年、不同本機時區、日期倒退、重複或無效版號 | 只有明確要求才變更、固定臺灣日期、數值比較、異常停止且不覆寫 |
| 版號建置 | 多次建置、缺少或無效 VERSION、跨日建置、不同啟動目錄、獨立資料格式版本 | 不改寫版號、正式建置拒絕缺值或無效值、執行檔／關於／日誌一致，不連動資料結構版本 |

### 8.1 自動測試安全

- 測試預設注入假 ADB 與假時鐘，不依賴 PATH 中的真實 ADB。
- 使用測試專用資料庫及暫存目錄，不碰使用者歷史、配對金鑰與設定。
- fixtures 去識別化；HTML 使用小型合成匯出資料與 PNG，不提交使用者完整匯出檔或手機輸出。真 HTML 僅由 GO_ADB_UI_IMPORT_HTML 明確指定後唯讀驗證。
- 真實停止驗收使用專用非系統測試 App，須取得當次裝置及操作同意。
- 商店狀態命令預設只送假 ADB；真實停用、還原、斷線及重開驗收另取得當次同意，事前確認可用的復原方式，不因文件或自動測試操作手機。

### 8.2 實機驗收紀錄

至少記錄以下情境的裝置、版本、日期與結果；無可用硬體者標為未驗證及其限制。

主要實機驗收設備為使用者提供的 Nokia 8.1／Android 11／4 GB RAM；規格容量不等於當次系統可用 RAM，須另記實際系統與指令證據。已取得的有限唯讀資料及端到端未驗範圍統一見驗證紀錄。多裝置、其他機型、Android 版本及 root 情境仍在驗證範圍內；缺設備或未執行的項目逐項標示未驗證，不以假 ADB、fixtures 或單機結果代替。取得設備與當次同意前不操作手機，設備不足不代表縮減功能或完成驗收。

- 2～4 台同時監測及不同裝置的採樣延遲。
- Android 8 傳統 USB 轉 Wi-Fi，以及 Android 11 以上系統配對／連線。
- USB 未授權、離線、斷線重連及雙 transport 身分。
- 非 root 主要功能、root 拒絕後降級；額外 root 指標需另行標記實測範圍。
- 測試 App 的手動停止、觀察模式、自動停止、前景保護與緊急停用。
- 重開仍能查歷史但不會自動重新啟用停止。
- 以使用者提供的 Nokia 8.1／Android 11／4 GB RAM 為主要情境，實測時核對系統／韌體、RAM 來源、當次遊戲套件／版本及背景設定；不限定固定遊戲或引擎。比較相近條件的遊戲內廣告、跳商店、返回流程，記錄正常恢復次數、程序重建、使用者回報重啟及人工確認的領獎結果。
- 分別記錄未停用與選用停用商店的結果、瀏覽器退路、內購／授權／更新影響；效果未改善也如實記錄，不以 RAM 差值代替使用結果。
- 領獎異常時以還原及不再對該遊戲使用阻擋為優先，不為了取得比較資料持續阻擋；記錄人工回報、還原核對結果與保留的監測／保護，不能把還原成功當成已補發獎勵。
- 商店版本、資料及更新未被移除；正常結束、緊急停用、拔線、手機／程式重開、原值精確還原及人工復原流程。
- 實際 Android 不支援精確還原時，驗證只有商店封鎖不可用，基本監測及遊戲保護仍可使用。

## 9. 格式、建置與交付

- 文件：臺灣正體中文、UTF-8 無 BOM、CRLF；Go 程式碼依 `gofmt`。
- 程式修改後執行 `go fmt ./...`、`go vet ./...`、`go test -p 1 -count=1 ./...`，確認 `go.mod` 與 `go.sum` 固定版本；一秒期限案例的並行負載限制見驗證紀錄。
- Windows GUI 開發建置命令見 [README](../README.md#開發與建置)；正式交付另須依第 9.1 節驗證並嵌入產品版號，再依第 9.2 節封裝核對，建置後必須實際啟動，不能只驗證編譯成功。
- `go test -race` 僅在現有環境支援時執行；缺 C 工具鏈須先徵求同意，否則列出未執行原因。
- 文件變更檢查 Markdown 結構、相對連結、空白、編碼、換行與 Git 差異；純文件整理不冒稱重新驗證程式。程式及工具變更執行對應測試／vet，結果依領域更新驗證紀錄；不自行操作手機或執行外部範例。
- 交付原始碼、鎖定相依、Windows x64 無主控台執行檔、設定／診斷／商店復原說明及實測紀錄；不內附 ADB 或未確認授權的資源。
- 每次修改同步更新相關文件與 `docs/MEMORY.md`；已完成的大項目自 `docs/PLAN.md` 移除。
- 程式碼及文件分開提交，先程式碼、後文件；純文件工作只建立文件提交。使用臺灣正體中文約定式提交，訊息不含版號。

### 9.1 產品版號與升版流程

正式規則以 [專案規格](../SPEC.md#12-產品版號與升版規則) 為準。建置唯讀驗證並嵌入 `VERSION`，產品版號與交付狀態見 [驗證紀錄](VALIDATION.md#6-產物與未驗界線)。以下定義建置與升版操作，不表示已授權執行。

#### 版號來源與建置

- 根目錄 `VERSION` 為唯一產品版號來源，使用 UTF-8 無 BOM，內容為單一版號與檔尾換行；版號本身不含 `v` 前綴、額外空白或其他文字。
- 首次建立或後續改寫 `VERSION` 都須先取得使用者明確升版要求。一般修改、提交、開發／正式建置、測試、啟動、換日或公開發佈都不得觸發升版，也不得在缺檔時依當天日期補號。
- `scripts/Build.ps1` 透過 `cmd/versiontool -check` 唯讀驗證 `VERSION` 及既有稽核紀錄，以 Go 連結旗標 `-X github.com/bestpika/go-adb-ui/internal/buildinfo.Version` 嵌入版號。開發建置使用 `-allow-missing`；正式建置不允許缺號。即使開發建置，已存在的 BOM、錯誤換行／格式、非一般檔案或未完成稽核仍會拒絕。
- 執行檔不在啟動時讀取工作目錄的 `VERSION` 或依目前日期重算版號；設定頁「關於」及啟動日誌統一使用已嵌入的資訊，避免執行檔與外部檔案或不同啟動目錄造成差異。
- 尚未建立 `VERSION` 的開發建置允許顯示「開發版，未指定版號」，不得捏造日期版號。已存在但無效的 `VERSION` 必須回報錯誤；正式交付建置遇到缺檔、空值或無效格式均應失敗，不以開發版替代。
- 產品版號不作為 SQLite migration 或獨立復原檔格式的版本號；三者各自驗證、比較及管理，不因產品升版而自動修改資料結構。

#### 明確要求後的升版操作

1. 確認使用者確實要求升版，而非僅要求修改文件、提交或建置；沒有要求就保留既有版號。升版不自行附帶 Git 標籤、建置或公開發佈。
2. 讀取最後已採用的產品版號；僅在尚無版號時視為首次升版。既有資料格式錯誤不可當成首次處理。
3. 在執行該次升版時一次取得 UTC+8 日期，以西元曆計算年與日序，不使用建置電腦的本機時區。當日首次為 1，同日後續依最後次數加 1；換日或跨年才重新從 1 計算。
4. 驗證四碼年、日序與該年閏年規則、正整數次數及不補零格式；逐段作數值比較，例如次數 10 必須大於 9。日期早於最後版號日期、候選版號重複或資料不一致時停止並請使用者確認，不改寫既有紀錄。
5. 驗證成功才更新 `VERSION`、必要的變更紀錄與交接文件；區分指定版號與實際發佈，不將升版成功當成已公開發佈或已通過建置驗收。
6. 版號測試使用假時鐘與測試專用檔案，涵蓋臺灣午夜前後、平年／閏年的年末、跨年、其他本機時區、異常輸入及未授權不變更；測試不得改寫根目錄實際版號。

#### 實作工具與中斷處理

- 入口為 `scripts/Bump-Version.ps1 -Expected <目前版號或 missing> -Confirmed`；只有取得本次明確升版要求後才可使用。腳本不接受沒有確認或沒有預期舊值的操作；第一次使用 `missing`，不能以空檔／錯誤檔當作首次。
- `.version.lock` 以獨佔建立防止兩個工具同時升版；工具只移除自己建立的鎖。既有鎖不會自動刪除或接管，異常結束的鎖須先核對沒有其他工作執行。
- `VERSION.history.json` 格式 1 保存前後版號、一次取得的 UTC 時間及完成狀態；其用途是稽核與拒絕重複，不取代 `VERSION` 作為建置來源。採 UTF-8 無 BOM／CRLF，最多一萬筆與 1 MiB，超限停止而不自動刪除歷史。
- 順序為耐久寫入未完成候選、耐久替換 `VERSION`、耐久標記完成；使用同目錄暫存、flush 與 Windows 安全替換。兩檔無跨檔原子交易，中斷可能留未完成紀錄，後續升版及建置均會拒絕，不猜測、不自動重送或回滾。
- 發生未完成／不一致時保留兩個原件及錯誤資訊，核對使用者當次要求、前後版號與最後實際執行階段，再由使用者決定修復；不能直接刪稽核紀錄重新使用候選。沒有要求升版時也不執行修復。稽核與 VERSION 隨已確認操作保存，`.version.lock` 僅操作期間存在，成功後由持有者移除。

### 9.2 封裝與交付核對

取得封裝授權後，使用既有 PowerShell 7、Go 與 Git，在專案根目錄的乾淨工作樹執行：

```powershell
pwsh -File scripts/Package.ps1
```

輸出至 `dist/`，檔名以完成訊息為準，既有檔案拒絕覆寫。流程下載固定模組來源以彙集完整授權，來源不完整或相依清單變動時停止；不包含未提交內容。建置唯讀驗證 `VERSION` 與稽核並嵌入版號；`-Release` 不代表完整驗收、簽章或公開發佈，也不升版。封裝、標籤、推送與公開發佈各須明確授權。

| 內容 | 核對重點 |
| --- | --- |
| `GoAdbUI.exe` | 同來源的 Windows x64 無主控台 GUI，版號與原碼一致 |
| `source.zip` | Git archive 匯出同一來源原碼與固定相依清單，不含忽略的 `gioview/`、`.tools/` 或 `dist/` |
| 根目錄文件與 `docs/` | 功能、設定、遊戲診斷、復原及驗證限制一致 |
| `third-party/` | 完整模組與 Go 工具鏈授權、索引及 `iansui/OFL.txt`，依 [第三方聲明](THIRD_PARTY_NOTICES.md) 核對 |
| `MANIFEST.json` | 來源、建置 UTC 時間及執行檔／原碼完整性資訊；產品版號仍以 VERSION 為準 |
| `BUILD-INFO.txt` 與校驗清單 | 實際 Go 建置資訊與逐檔完整性資料 |

包內不得含 ADB、使用者 HTML、手機 APK、帳號、金鑰或歷史資料庫。交付前解壓核對內容及校驗清單，確認原碼可建置、exe 可啟動、關於與日誌版號一致；合成畫面或開發 exe 不取代同來源封裝核對。可攜使用與資料位置見 [設定指引](SETUP.md#windows-與資料位置)，目前產物與未完成驗收見 [驗證紀錄](VALIDATION.md#6-產物與未驗界線)。

## 10. 查證來源

以下為官方介面與參考來源，使用時仍須依固定相依版本及實際裝置能力核對。

- [Gio Windows 建置](https://gioui.org/doc/install/windows)
- [Gio 佈景與元件](https://gioui.org/doc/architecture/theme)
- [Gio 視窗與事件](https://gioui.org/doc/architecture/window)
- [Gio 文字與系統字型](https://pkg.go.dev/gioui.org/text@v0.10.3)
- [Gio 模組需求](https://proxy.golang.org/gioui.org/@v/v0.10.3.mod)
- [gioview 上游專案](https://github.com/oligo/gioview)：查閱 `example/basic/`、`go.mod` 與 `LICENSE`；僅作介面參考，不列為相依
- [純 Go SQLite 模組需求](https://proxy.golang.org/modernc.org/sqlite/@v/v1.60.1.mod)
- [Android ADB 官方文件](https://developer.android.com/tools/adb)
- [Android dumpsys 與記憶體指標](https://developer.android.com/tools/dumpsys)
- [Android 程序與 App 生命週期](https://developer.android.com/guide/components/activities/process-lifecycle)
- [Android 開發人員選項與背景限制](https://developer.android.com/studio/debug/dev-options)
- [Android 程序退出資訊](https://developer.android.com/reference/android/app/ApplicationExitInfo)
- [Android 9 套件管理命令原始碼](https://android.googlesource.com/platform/frameworks/base/+/android-9.0.0_r1/services/core/java/com/android/server/pm/PackageManagerShellCommand.java)
- [Android 11 套件管理命令原始碼](https://android.googlesource.com/platform/frameworks/base/+/android-11.0.0_r1/services/core/java/com/android/server/pm/PackageManagerShellCommand.java)
- [Nokia 8.1 官方規格](https://www.hmd.com/en_int/nokia-8-1/specs)；僅供型號背景，實際版本與 RAM 仍以裝置為準
- [Google Play 商品頁連結](https://developer.android.com/distribute/marketing-tools/linking-to-google-play)
- [Google Play Developer API 商品資訊與授權](https://developers.google.com/android-publisher/api-ref/rest/v3/edits.listings/get)
