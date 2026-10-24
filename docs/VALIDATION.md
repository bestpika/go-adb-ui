# 驗證紀錄

產品版號 `2026.294.1`，文件基準 2026-10-30。功能已實作，完整驗收、正式封裝與公開發佈尚未完成。本文件集中記錄有效證據與未驗界線；假資料、合成畫面及隔離啟動不代替真手機或 Windows 人工操作。

## 1. 自動檢查與適用範圍

驗證環境為 Windows 10.0.19045／Go 1.27.2。以下依檢查領域列出有效證據；每項只適用於記錄日期及範圍，不能推定其他日期的渲染、啟動或手機操作也已驗證。

| 領域 | 證據日期 | 命令／案例 | 結果與界線 |
| --- | --- | --- | --- |
| 格式與靜態檢查 | 2026-10-30 | `go fmt ./...`、`go vet ./...` | 通過 |
| 套件測試 | 2026-10-30 | `go test -p 1 -count=1 ./...` 的非 UI 套件，另執行 `go test -p 1 -count=1 ./internal/ui` | 目前程式的非 UI 與完整 UI 分輪通過；Application 145.914 秒、商店 13.920 秒、資料庫 72.885 秒、UI 83.707 秒，含 408 組 UI 配置。不宣稱有目前程式的單輪全專案通過紀錄；未啟用 GPU、外部 HTML、官方離線包或 Smoke |
| 複製隔離專例 | 2026-10-27 | `go test -p 1 -count=1 ./internal/config ./internal/catalog ./internal/app -run 'TestSettingsClone\|TestDocumentClone\|TestPublishCopiesSettingsCatalogAndPackageMaps'` | 通過；核對所有設定／帳本欄位、nil／空集合、巢狀資料、清除標記與多次快照隔離 |
| Windows 建置 | 2026-10-30 | `scripts/Build.ps1` | Windows x64 建置通過，嵌入產品版號；未啟動 GUI，不是正式交付封裝 |
| UI 與 GPU | 2026-10-26 | `go test -p 1 -count=1 -timeout=8m ./internal/ui`，設定 `GO_ADB_UI_SCREENSHOTS` | 通過，主介面 272 張＋工具 12 張；涵蓋空名稱顯示、同 Connection 身分變更、真指標開窗／返回焦點、背景表單、安全頂列幾何、500 毫秒與工具列。渲染及抽查範圍見第 3 節 |
| 外部 HTML | 2026-10-26 | `TestOptionalExternalHTMLExport`，設定 `GO_ADB_UI_IMPORT_HTML` | 唯讀解析 491 個唯一套件、87 筆缺名，491 張內嵌 PNG 完整解碼／正規化通過；原檔未改、未匯入真資料庫、未納入 fixture 或提交 |
| 模組完整性 | 2026-10-24 | `go mod verify` | 超過 180 秒中止，未完成，不列通過 |
| 競態檢查 | 2026-10-24 | `go test -race` | 缺 C 工具鏈，未執行，不自行安裝 |

2026-10-27 與 2026-10-30 本機檢查以 `GOTOOLCHAIN=local`、`GOPROXY=off`、`GOSUMDB=off`、`GOVCS=*:off` 使用現有工具與相依快取；未安裝或下載相依，未連真手機、外網或啟動 GUI。選用的 `GO_ADB_UI_IMPORT_HTML`、`GO_ADB_UI_TOOL_ARCHIVES` 及 `GO_ADB_UI_SCREENSHOTS` 均未啟用；GPU 與外部資料只以上表各自日期的證據為準。Smoke 與負載敏感測試的未解限制如下。

### 隔離啟動與未解問題

- 2026-10-25 15:22 的 `scripts/Smoke.ps1 -Dark` 與 12:18 的 `scripts/Smoke.ps1 -Dark -Small`，隔離啟動及退出通過；小窗抽查完整 850×600 首頁、中文及右側捲軸。此證據不涵蓋目前完整入口配置，現行 UI 尚無重新 Smoke 結果，也未人工操作選檔、確認、Windows 主題或手機。
- Smoke 強制使用獨立暫存資料，禁止真 ADB／工具及 GitHub 網路，只擷取本程式視窗；工具核對顯示略過，不讀寫原使用者資料。產物位置見第 6 節。
- **未解退出逾時**：2026-10-25 有一筆只擷取 160×28 外框，腳本逾時終止該程序；原因未明。完整小窗的成功啟動證據不能排除此問題，不列為穩定通過，也不放寬期限。
- **負載敏感測試**：`TestFourRestoreStateMachinesShareDeadline` 使用一秒真實 I/O 期限；循序全測及專例連續五輪通過，預設並行曾失敗，尚未證明並行穩定。產品所有裝置共用三十秒關閉期限不得為測試放寬。
- **磁碟負載限制**：重複背景測試的磁碟負載會影響短期限測試；`TestComparisonWholeRangePeaksGapsScope` 曾在六十秒測試上限內停於 Windows `FlushFileBuffers`／SQLite 寫入。應循序執行並保留失敗證據，不以降低 WAL／FULL 耐久或放寬產品期限處理。

## 2. 功能與安全覆蓋

以下為既有自動測試覆蓋，使用假 Runner／HTTP、暫存 SQLite 與合成資料；不代表所有交錯、Android／廠牌、真滿碟或斷電均已驗收。

| 領域 | 已覆蓋內容 |
| --- | --- |
| 設定與帳本複製 | 明確型別複製保留所有欄位、nil／非 nil 空集合與未正規化帳本原貌；修改副本的 map／slice、規則門檻、別名指標及變體不影響來源或其他副本。Application 多次快照另核設定、帳本、套件狀態及名稱標籤隔離 |
| 首頁、導覽與標籤 | 首頁及固定路由、分組／順序／語意位置、單安全列與右工作區分頁；＋不建空標籤或連線、點裝置才核身分。每標籤 widget／搜尋／捲動／草稿及全域草稿隔離，切換不送舊事件，不復活選單 |
| 身分與瀏覽 | browser-only 不啟 RAM、可靠雙 transport 去重、使用者隔離、失效 browser／別名撤銷、重連不自動監測或恢復授權 |
| App 表格與篩選 | 160 筆完整已安裝清單、名稱／PSS 雙向排序及缺值底、固定套件／Connection 三操作、至少六筆完整 App、固定底部與小窗首筆用量。搜尋／分類／執行中／正 PSS／KB／MB 門檻交集、含等於、保數字、溢位與缺值／partial／shared 分離 |
| 關閉與斷線 | 短效單次確認、固定數字端點／原 mDNS serial，限定 disconnect、USB 不斷線；DB 對帳失敗不送斷線，失敗保步驟與唯讀入口。成功且可信 devices 清單才可證明已離線，逾時／offline／公告 IP 不冒充成功 |
| 字型、主題、說明與表單 | 芫荽內嵌／系統後備、三態主題及 Dark 相容解析、選項互動幾何；永久標籤／placeholder／草稿、點ⓘ說明、hover 短名、焦點框／Enter，風險／錯誤／品質直接可見，空欄不拼 raw bool |
| 設定頁與工具列 | 六獨立頁路由與標題、草稿保留及切頁零派發、唯一 PAT 表單；主要常駐／次要溢出、停用及恢復鍵盤焦點、左右表單／窄窗重排、單行標籤／40 dp 控制／核取文字置中 |
| 共用彈窗與選取 | 背景語意幾何／雙軸／閱讀錨點、固定 footer／標題、用途尺寸與完整面板；子功能固定 owner／Identity／Connection／pkg、失效撤銷、歷史自身 scope。背景排隊操作丟棄且不安排名稱工作，App 選取獨立草稿／候選／上限／進階輸入、確認才套用、取消不改原值 |
| 貼附選單與確認 | 真控件錨點、窗邊翻轉、長選單／搜尋／鍵盤焦點可見、外點不穿透／Esc 返回／失效撤銷。首擊不派、500 毫秒內同目標第二擊單次派發、完整 Enter 按放與長按拒絕，token／目標／選項／到期重設、取消預設、防重送、安全頂列可操作 |
| 採樣與排程 | 三獨立週期、全域二槽／同台一槽、首輪立即、手動刷新合併、不重疊／不補過期 tick、取消／拒晚到；HTML 與追蹤整輪含排隊且單指令取得槽後計時，錯誤分類，追蹤與監測不互搶、安全優先、Play 不占 ADB 槽 |
| 程序歸屬與排行 | APP／PERS 邊界、數字／複合隔離 UID、多使用者／負偏移／範圍、packageList 與重複／缺失拒絕；OOM／一般 process 段、群組不重算、多程序／共 UID／未知／partial／PID 重用及前後核對。512 程序每批最多 32，缺 stat 保未知、不以名稱猜套件 |
| 歷史與遊戲 | 千筆尖峰、八套件／600 格、缺口／跨 Session／scope、事件疊圖／區間讀值／游標；觀察摘要每分鐘 128 種及 overflow，實際停止稽核不合併。遊戲保護／追蹤依賴、程序／前景、人工標記／退出原因、逐項準備與領獎限制 |
| 手動與自動停止 | browser-only 準備不送、確認才單次送、Connection 改變拒；自動 stopTarget 不用 browser fallback。先 prepared 稽核、未知不重送、兩規則仲裁、最新樣本／持續條件、前景／保護／未知、時鐘／冷卻／限次 |
| 商店與救援 | 固定套件、default／enabled 精確還原、雙份證據與當次同意；手動來源在 RAM／遊戲／USB／mDNS／程式關閉均保持，遊戲來源才自動復原。外部啟用的四組原值／現值 0／1、兩次唯讀 restored／aborted 與 Detail、新風險確認／新 ID／當前原值、取消／雙讀變動／失效／保存失敗拒絕；原 Restore 拒外改，disabled 不擋關閉但 unknown 保護。pm help 完整語法與 0／255／stderr／取消逾時核對 |
| 商店批次與明確啟用 | 商店搜尋、Google Play 別名與專屬服務分流；進入／換連線一次偵測、未知／失效拒主按鈕。混合批次商店成功後繼續一般 App、未知停止後項；兩入口共用商店原值 0／1，不生一般 App 證據。外部 2／3／4 明確啟用、雙份保存失敗拒派、未知兩次唯讀 enabled／aborted、拒外改及 enable 紀錄不可用於重新停用；Action／原值／安裝防改、未結案唯一性 |
| 商店安裝變更 | 安裝指紋與可讀版本／時間／路徑／UID 證據、啟停不改安裝；手動／遊戲／enable 的唯讀結案保原值與來源，不送 Set、不冒稱 restored，舊資料缺欄位明示無法判因。取消／狀態／Connection 失效、雙讀變動、存檔失敗、跨 scope 或多筆衝突拒絕；商店主按鈕／全域入口與另取新啟用確認、批次先回商店頁。Installation 不可回填／刪改，零值省略保 checksum |
| 一般 App 批次 | ControlLists scope／Connection／重載／清單確認不改手機；0／1 停用還原、外部 2～4 明確設 1、未知唯讀 enabled／aborted 與新確認重試、雙份 Action／原值防改、安裝失效及 HOME／IME／前景防護，不納商店自動復原 |
| 系統 App 手動啟停與分類 | SYSTEM／UPDATED_SYSTEM_APP 各原值 0／1 與一般 App 混合批次、確認前不派發、停用後精確回原值；核心套件／核心 UID／跨使用者 UID／共用 UID／隱藏／暫停／前景拒派，系統 HOME／IME 仍須可信且非目標。Android 拒絕保留錯誤、單次派發無替代命令；App、選取視窗及批次列表顯示系統／一般／未知，未知分類拒操作，單列固定目標與選取草稿不改手機 |
| 外部追蹤與歷史 | logger PID／payload caller UID／目標 user、非法或矛盾欄位拒絕、首輪基準／多來源／去重／同時戳／缺口與時鐘回退；Application 配假 Runner 的 RAM 先開及追蹤先開均持續有效。全域明確 AllScopes 與每筆真歸屬、全域 ID keyset／固定時間窗／條件、裝置 scope／queryID 隔離、DB 故障仍可停止；URI 每次初開遮蔽／單筆揭露、START 僅請求 |
| 四台收尾與儲存 | 真 Application／lanes／SQLite／商店服務配假 Runner，四台／慢查／重連／精確還原、首台失敗仍核其他台、共用期限。writer 128／批次 100／提交等待、schema 1～6 一致備份升 7／回滾／不覆寫、Action／Origin／Installation 防改、注入 BUSY／LOCKED／路徑／取消及空間不足整理 |
| 故障清空 | 原庫及 WAL／SHM／journal 清除且無備份、單次確認／不可復原提示、設定／獨立證據不動、作業結束離開及重啟可寫歷史／一般操作、故障排除後可重試 |
| HTML 名稱與圖示 | UTF-8 tokenizer、32 MiB／2000 上限、重複／非法欄位與 PNG 拒絕、不執行 script／外載；PNG 1 MiB／2048 邊／四百萬像素、完整解碼／64×64。預覽不寫、單次 proof、快照複製、原子保存／重開／別名保護；ADB 共享路徑／跳脫／大小／期限與來源前後核對、取消中斷與拒晚到。app_name 相容文字先成功入帳本再精確清該快取，保操作證據 |
| 帳本與 GitHub | 一 App 一別名／多語原名、非空及待決值表格、共用彈窗／取消／焦點／雙軸、舊同值合併／多值待選／清除不復活／損壞不覆寫；Format 1 可讀／Format 2 輸出、固定 branch／SHA／快照、單選衝突、多選拒絕、相同不 PUT／未知不盲送。PAT 只 header、DPAPI 自有測試秘密／壞密文／Repo／File 綁定及保存回復；未真讀寫 GitHub |
| Play 名稱 | 假 HTTP、持久成功／失敗快取／Retry-After／節流／回應上限；雙開關與已安裝可歸屬 valid／partial 正 PSS 缺名候選不限可見列，零／未知／已有名不查；撤回／停自動／清除 generation、結構化名稱／同套件 canonical／og:title、拒驗證頁／跨套件轉址，不猜 title |
| 官方工具與無線 | 假 SDK 清單穩定版排序、來源／校驗／大小／安全解壓／授權／取消／不覆寫、精確 build／草稿及生效 Client 分離；版本雙通道有界、非零／超限拒絕，未知工具拒絕。mDNS 解析／用途／固定候選／取消、connect 精確回應、pair 只回填、舊結果不清新碼、不自動 connect，限定 disconnect 拒全體／任意主機 |
| Windows 與版號 | 選檔取消／錯誤／晚到、十三項參數驗證、TCP/IP 確認、root 同意／六十秒限頻；合成電源撤權／互斥鎖／去敏輪替日誌／固定末段、本機診斷不送 ADB／HTTP；假時鐘版號／UTC+8／平閏年／跨年／異常／鎖／耐久中斷與唯讀建置 |

四台整合不等於四台手機驗收；可控注入不代表真滿碟或斷電。暫時取消／繁忙與真正儲存故障分開判定，重要保護寫入失敗仍保守鎖定。

## 3. 介面配置與渲染

### 配置與選用圖

- `TestLayoutMatrix`：首頁加 0～15 共 17 個畫面，三尺寸 850×600／1200×780／1920×1080、四縮放 1／1.25／1.5／2、兩主題，共 408 組，各兩幀。路由含裝置八子頁、全域名稱／歷史及六設定／診斷頁。
- `TestLayoutScreenshots`：2026-10-26 共 68 情境×兩尺寸×兩主題＝272 張 GPU PNG。尺寸 850×600／1920×1000，一般縮放 1.25，工具情境 66 為 2；涵蓋 App／批次／歷史／帳本、各用途彈窗、HTML 來源／PNG／缺名預覽、長事件、左右設定與真錨點貼附選單。
- `TestToolDownloadLayoutStates` 另有確認／進行中／取消／失敗／完成 20 組配置；`TestToolDownloadScreenshots` 為額外 12 張，與主介面合計 284 張，不執行真下載。
- 大窗是 1920×1080 扣除原生標題／工作列占用後的合成內容基準；所有圖均為合成狀態，不是視覺黃金檔、Windows DPI／可及性或真人易用性驗收。

GPU 圖只適用於 2026-10-26 的案例狀態，不涵蓋目前商店安裝變更與系統 App 分類的完整渲染；這些功能的配置及互動測試不能代替 GPU 或真人檢查。

### 代表性互動檢查

- 表格與工具列：`TestGioviewWorkspaceShowsSixCompleteApps`、`TestDesktopInstalledSortingAndFixedPackageActions` 核至少六筆及固定操作；`TestDesktopColumnWidthsUseViewportAndKeepRemainders`／`TestDesktopTablesFitViewportAndRecoverAfterNarrowScroll` 覆四縮放、四種表格與 16 組視埠，核真實捲軸視埠、餘數、右操作及窄窗捲後放大。FieldToolbar／PageFieldToolbar／ToolbarCheckbox 類案例量實際字形、40 dp 控制底緣、6 dp 間距與文字中心，不只量外框。
- 彈窗與選取：SharedModals／SubfunctionMatrix／SettingsPopup 類案例比開窗前後實際幾何、三份捲動與安全頂列；`TestPickerFooterVisibleAtSmallSizes` 覆 680×480／850×600／1920×1080 與 1／1.25／2。名稱彈窗另以百列非零雙軸核對，事件閱讀錨點不因新資料或詳情改變。
- 貼附選單：UnitPopup／AppPopup／ScopePopup／ActionBar 類案例用真指標或鍵盤、實際可見觸發位置、40 範圍搜尋及長清單、邊界翻轉／Home／End／Esc／停用恢復；不穿透或復活舊選單，派固定 scope／套件。
- 確認：`TestConfirmationUsesExactly500Milliseconds` 驗 499／500 接受、501 拒絕；PointerKeyboardAndHeldKey、ChangedTokenTargetOrChoice、ChoiceAndDraftChanges 及 BlockedExit 類案例核完整按放、首擊不派、重設、防重送、取消預設、固定 footer 及安全頂列可用。
- 匯入與授權：NameImportSources／ImportPopup／NameImportCancel 類案例核原頁來源／載入／預覽、標題／長 Serial／真圖示、取消中斷、proof 失效與返回焦點；ActionConfirmation／ActionPreparation 核監測／規則指紋／Connection、防維護未確認執行；IndependentStoreExternalEnableConfirmation 區分唯讀結案與新停用風險同意。
- 導覽、設定及說明：Navigation／ChoiceState 類案例核分組、實際順序、縮放幾何、草稿零派發；FormRow 四縮放及 360／640 dp 核左右／上下重排；設定清單覆 680／1484 像素與 920 dp 文字上限。生效 ADB 每次進入一次、失敗才跳轉，草稿／下載不被跳頁改動。

上述為共用元件及代表狀態回歸，不代表每路由所有狀態組合均已人工操作。具體案例以 `internal/ui/` 測試為準。

### 選用執行方式與抽查

未設定環境時跳過 GPU；明確設定後渲染失敗即測試失敗，不安裝額外 runtime。以下為重跑方式，使用新目錄保留既有證據；獨立主介面命令只產生 272 張，完整 UI 命令亦執行額外工具圖：

```powershell
$env:GO_ADB_UI_SCREENSHOTS = Join-Path $env:LOCALAPPDATA ('Temp\opencode\go-adb-ui-render-' + [guid]::NewGuid())
go test -p 1 -count=1 -timeout=8m ./internal/ui
Remove-Item Env:GO_ADB_UI_SCREENSHOTS
```

2026-10-26 的 `go-adb-ui-consistency-complete` 批次共 284 張，已抽查四張：200% 小窗工具次要選單、大窗採樣左右欄、大窗 App 六筆及右三操作、採樣詳情縮高且面板完整。只抽查這四張；背景幾何、焦點、安全頂列與 500 毫秒由互動測試另驗，不以圖片證明手機行為。罕字實際字形、對比與輔助工具仍須人工核對。

## 4. 官方工具離線證據

`TestOfficialArchivesOffline` 須明確設定 `GO_ADB_UI_TOOL_ARCHIVES`，指向含官方 `platform-tools.zip` 的資料夾；未設定時跳過。2026-10-23 的限定證據涵蓋官方校驗、雜湊、安全解壓、必要檔及授權保留，版本 Runner 為假，未執行真 ADB。資料位置為 `C:\Users\yui\AppData\Local\Temp\opencode\go-adb-ui-tool-sources`。

2026-10-30 的全專案測試未啟用此選用案例，官方封裝只採 2026-10-23 的限定證據；這不代表最新穩定版查詢、App 內真網路下載或 GUI 人工操作通過。

## 5. 實機唯讀診斷

### 裝置、程序與傳輸目標

2026-10-24 經當次同意，只對已連接的單一 Nokia 8.1 執行唯讀 ADB 查詢，不改設定、不停止 App、不重新配對或斷線，不保存完整手機輸出。

- Android 11／SDK 30、`sys.boot_completed=1`、使用者 0；MemTotal 為 3,784,440 kB，與回報的 4 GB 廣告規格分列。
- 一組輸出為 38 APP／18 PERS／56 packageList，`dumpsys meminfo` 約 3.46 秒取得 191 筆程序 PSS；只抽查一筆 stat 可讀，該數字端點結果不代表 mDNS 核對。
- 完整排行序列含 74 程序，56 APP／18 PERS，其中六筆為 `u0a591i1` 類複合 UID；真正隔離 UID 為 990xx，不能用套件 UID 代替。前後 489 個安裝套件、74 筆 UID／packageList／stat starttime、裝置／開機／使用者一致，取得 210 筆 PSS。
- 一般 `meminfo` 約 19–28 秒，`--oom` 約 3–5 秒；74 PID 單批曾逾八秒，每批 32 的當次查詢均在八秒內。這不是所有設備期限保證，也不是程式端到端採樣證據；產品排行仍為整輪 45 秒／單 Shell 八秒／關閉三十秒。
- mDNS 比對另經當次同意，原 serial 可查身分且開機完成；唯一對應公告的數字 IP:埠不在 ADB，查詢回找不到 transport。公告不能替代原連線，查詢失敗不等於未開機，未執行真斷線。

### 商店能力

2026-10-25 另經當次同意，僅用 Nokia 8.1 既有連線唯讀核對：前後身分一致、使用者 0，商店已安裝、enabled=1、未 hidden／suspended，前景可信且不是商店。`pm help` 約 0.13 秒退出 255，stderr 空、stdout 16,864 字元，含完整 Package manager 標頭及三項必要語法。

未送停用、還原或連線管理命令；該次不是 mDNS 名稱，不能推定雙 transport 身分一致或真停用已驗收。程式端到端採樣、關閉、商店復原與遊戲流程尚未完成，真副作用測試須重新取得當次同意。

## 6. 產物與未驗界線

| 項目 | 目前狀態 |
| --- | --- |
| 原始碼 | 功能已實作；實作完成不等於完整驗收 |
| 開發執行檔 | `dist/GoAdbUI.exe`，供開發驗證使用，不是正式交付包 |
| 正式同來源 ZIP | 尚未建立；須依封裝流程另行授權製作及核對 |
| 公開發佈 | 尚未執行；標籤、推送與發佈各須明確授權 |

以下暫存目錄都位於 `C:\Users\yui\AppData\Local\Temp\opencode\`，名稱是本機證據目錄，不是交付包。日期及適用範圍不得互換。

| 產物 | 位置與界線 |
| --- | --- |
| 開發 exe | `dist/GoAdbUI.exe`，2026-10-30 建置，嵌入產品版號；未啟動 GUI，非正式封裝 |
| 2026-10-26 完整 UI／284 圖 | `go-adb-ui-consistency-complete`，第 1 節完整 UI 證據及第 3 節四張抽查 |
| 2026-10-26 全專案／284 圖 | `go-adb-ui-consistency`，執行 `go test -p 1 -count=1 -timeout=8m ./...` 通過並產生 284 圖；空名稱顯示及背景表單排列不在此證據範圍，不作第 3 節的抽查依據 |
| 2026-10-25 15:22 深色寬窗 | `go-adb-ui-smoke-af7f007c-1630-4126-a99f-96ec78d56317`，隔離啟動／退出通過，未覆蓋現行完整入口 |
| 2026-10-25 12:18 深色小窗 | `go-adb-ui-smoke-70def11b-4014-496f-8495-ba761468f46d`，完整首頁／中文／捲軸與隔離啟動退出 |
| 2026-10-25 退出逾時 | `go-adb-ui-smoke-7cb5ed31-f7ab-4d9d-ac83-e0f44e943083`，保留失敗現場、原因未明 |
| 2026-10-25 深色小窗證據 | `go-adb-ui-smoke-c7471314-4cd8-49b6-abae-76c6efcf0838`，完整小窗及退出通過；`go-adb-ui-smoke-7a58aa57-ceaf-4360-b1eb-60260422add2`，退出通過。均不代表退出逾時原因已排除 |

未驗範圍包括完整 Android／廠牌／多使用者矩陣、2～4 台實機、root、競態／真滿碟／斷電、大量歷史效能、Windows DPI／焦點／可及性、真工具下載及區網。真 logcat、批次停用／精確還原／明確啟用、未監測手動停止、GitHub、配對／連線／斷線、商店與遊戲領獎尚無完整程式端到端實機驗收，不以假 Runner 或有限診斷宣稱通過。

未完成工作見 [待辦](PLAN.md)，封裝與完整性核對見 [開發手冊](DEVELOPMENT.md#92-封裝與交付核對)，執行檔與資料位置見 [使用設定](SETUP.md#windows-與資料位置)。真網路、手機或副作用操作仍須當次授權。

## 7. 文件檢查

文件檢查涵蓋臺灣正體用語、Markdown 結構、相對連結與錨點、UTF-8 無 BOM／CRLF、檔尾空白及 Git 差異範圍。內容須符合現有功能、版號、證據與授權原文，不保留過時操作或以文件整理改寫驗收結果。

2026-10-30 文件檢查通過：根目錄與 `docs/` 共 12 份 Markdown、93 個相對連結及其中 17 個錨點、40 個表格欄數、程式碼圍欄配對、UTF-8 無 BOM／CRLF、檔尾空白及 `git diff --check`。無失效文件引用；Git 差異只含 Markdown，程式、版號、固定相依與完整授權原文均未變更。

純文件調整不變更程式、產品版號、資料格式、授權原文或交付產物；文件檢查不代表重新執行建置、程式測試或手機操作。
