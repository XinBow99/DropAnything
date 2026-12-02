# 專案：DropAnything

A fast, private, and cross-platform LAN file sharing app. Transfer files of any format or size directly between devices.

## 目標
做一個桌面程式，在電腦上跑 server。手機（iPhone / Android）不用安裝 App，用瀏覽器掃 QR code 開啟網頁，就能上傳照片、影片和任何檔案到電腦硬碟。
MVP 以照片／影片備份為主，但架構要支援任意檔案類型，之後會擴充文字、剪貼簿、網址等。

## MVP 範圍
- 只做區網連線（含手機熱點、USB 網路共享，這兩種本質上也是區網）
- 不做：跨網路 / WebRTC / TURN、背景自動備份、相簿瀏覽

## 技術棧
- 桌面：Go + Wails v3（單一執行檔，內建系統匣）
- 桌面 UI：Svelte 5（Vite）+ Tailwind CSS
- 手機網頁：TypeScript（Vite），build 後 embed 進 Go 執行檔
- 上傳：tus 協定（Go 用 github.com/tus/tusd/v2，前端用 tus-js-client）
- Hash：前端在 Web Worker 用 hash-wasm 算 BLAKE3；server 端用 lukechampine.com/blake3 重算
- DB：SQLite（modernc.org/sqlite，不用 CGO）
- QR：github.com/skip2/go-qrcode
- EXIF：先用 goexif，HEIC/MOV 讀不到拍攝時間就 fallback 到前端傳來的 lastModified

## 模組職責
- 設定：讀寫使用者設定（port、歸檔規則等）。輸出資料夾（outputDir）由使用者在桌面 UI 選擇（PickOutputDir），所有檔案一律存到 outputDir 底下；預設是「使用者文件/DropAnything」
- 驗證：一次性 token（10 分鐘過期）換 session
- 網路：列出網卡，標註 Wi-Fi／熱點／USB，產生對應 IP 的 QR code
- 上傳：tus 接收；上傳完成後重算 hash 驗證，再交給 organizer
- 去重：依 hash 判斷檔案是否已存在
- Organizer：依 MIME 分派給 handler 歸檔（見下方介面）
- 儲存：SQLite 紀錄檔案與 session
- 事件：core 把進度推給桌面 UI

## Organizer 介面
```go
type Handler interface {
    Match(mime string) bool
    Organize(ctx context.Context, f IncomingFile) (dest string, err error)
}
```
- MVP 實作四個 handler：
  - photo：讀 EXIF，存到 {outputDir}/Photos/YYYY/MM/
  - video：存到 {outputDir}/Videos/YYYY/MM/
  - livephoto：同名 HEIC + MOV 配對，存在同一個資料夾
  - generic：存到 {outputDir}/Files/YYYY-MM-DD/，放在最後兜底
- 依序比對，第一個 Match 的 handler 負責處理
- 檔名衝突時加 _1、_2
- tus 上傳中的暫存檔放在 {outputDir}/.dropanything/tmp/，完成後再 rename 進目標資料夾（同一個磁碟，避免大檔跨磁碟複製）
- 新增檔案類型只需要加一個 handler，不改其他程式

## HTTP API（手機端）
- GET  /m/?t=TOKEN    手機網頁
- POST /api/session   token 換 session
- POST /api/check     body: [{hash,size,name,mime,lastModified}]，回傳需要上傳的清單
- *    /files/*       tus 端點（需帶 session，metadata 帶 name/mime/lastModified/hash）
- GET  /api/status    本次 session 進度

## 手機網頁
- 兩個按鈕：「照片／影片」（accept="image/*,video/*"）和「任何檔案」（不設 accept）
- 清單顯示每個檔案的狀態：等待／計算中／上傳中 %／完成／跳過／失敗（可重傳）

## 桌面 UI
- 頁面：首頁（QR code、IP、網卡切換、server 狀態、目前的 outputDir）、即時進度、設定、歷史紀錄
- 綁定方法：GetStatus, GetQRCode, ListInterfaces, SetInterface, PickOutputDir, GetSettings, SaveSettings, ListSessions
- 事件：device:connected, device:disconnected, file:progress, file:done, file:skipped, file:failed

## 資料
- files：hash（PK）、size、name、mime、kind（photo/video/doc/other）、path（絕對路徑）、taken_at、pair_hash、created_at
- sessions：id、device、started_at、ended_at、uploaded、skipped、failed

## 關鍵需求
1. 保留原檔：不能轉檔，EXIF/GPS 要保留。要實測 iOS 選「照片／影片」時會不會把 HEIC 轉成 JPEG，或把 Live Photo 拆開。
2. 大檔續傳：tus 分塊，手機鎖屏或切 App 回來要能繼續傳。
3. 去重：先算 hash，再呼叫 /api/check，已存在的跳過。上傳完成後 server 端要重算 hash 驗證。
4. 手機一次選 1000 個檔案時不能當掉：hash 一次只算 1 到 2 個，上傳併發 2 到 3 個。
5. server 綁定 0.0.0.0，QR 使用使用者在 UI 選擇的網卡 IP。
6. 關閉視窗時縮到系統匣，server 繼續執行。
7. 第一次啟動時提示 Windows 防火牆要按「允許」。
8. 使用者在 UI 變更 outputDir 時，只影響之後的新檔案，舊檔案不搬移。outputDir 不存在或無法寫入時，UI 要顯示錯誤，server 拒絕上傳。

## 開發階段（每階段完成後停下來，說明怎麼測試）
- 階段 1（PoC，先不用 Wails）：純 Go CLI + 手機網頁，用 --out 參數指定輸出資料夾，終端機印出 QR，可以上傳、續傳、去重，檔案先直接存到輸出資料夾。驗證 iPhone HEIC / Live Photo / 2GB 影片收到的是原檔。
- 階段 2：Wails 桌面 UI（含 outputDir 選擇）+ 系統匣 + 事件推播。設計稿：https://claude.ai/artifact/K8T1bkpp85JV55xGmxskAz
- 階段 3：儲存（SQLite）+ organizer（四個 handler）。
- 階段 4：打包（Windows exe、Mac app），處理防火牆引導。

## 程式風格
- Go：小 package、明確的 error 處理，不 panic；關鍵邏輯要有單元測試（dedup、handler 分派、檔名衝突、livephoto 配對）
- 每個 package 開頭寫一段註解，說明職責
- 不要自行加入範圍外的功能

## 已確認的決策（2026-12-02）
- 階段 1 的去重索引存成 JSONL（{outputDir}/.dropanything/index.jsonl），透過 dedup.Store 介面，階段 3 換成 SQLite。
- 只用 HTTP，不用 HTTPS（自簽憑證會跳警告）。因此 Wake Lock、Service Worker 不可用；頁面提示「上傳中請保持螢幕開啟」，鎖屏後靠 tus 續傳接回。
- 預設 port 8765。token 被兌換或過期後自動換新並重印 QR，讓第二支手機也能連。
- session cookie：HttpOnly、SameSite=Strict，存在記憶體（階段 3 進 SQLite）。
- tus 的 fingerprint 改用檔案 hash，重新選同一個檔案也能續傳。分塊 8 MiB。
- 前端併發佇列用 vitest 測試（只用在開發）。
- 階段 1 的 CLI 放在 cmd/dropanything-poc；桌面程式在 cmd/dropanything，UI 原始碼在 desktop/。

## 已確認的決策（2026-12-02，階段 2）
- 階段順序調整：先做桌面 UI（階段 2），儲存與 organizer 移到階段 3。
- 桌面框架改用 Wails v3（v3.1.0 穩定版）：系統匣是內建功能，Windows 和 macOS 都能用；v2 需要第三方系統匣，在 macOS 會和 Wails 搶主執行緒。
- 歷史紀錄頁先讀現有的 JSONL 索引（檔名、大小、類型、路徑、時間），不含來源裝置；階段 3 有 SQLite 後再補。
- 多台手機同時傳送：每台手機一個 session，UI 以「名稱（IP）」區分同型號的手機。
- internal/core 的 Engine 負責設定、上傳流程與伺服器，輸出資料夾和連接埠可在執行中切換，不需重啟程式。
- 設定存在使用者設定資料夾（Windows 為 `%AppData%\DropAnything\settings.json`）。
- organizer 提前在階段 2 完成（使用者要求）。階段 3 只剩 SQLite 儲存。拍攝時間依序取自：JPEG/TIFF/DNG 的 EXIF、HEIC/HEIF 容器內的 EXIF（自寫 ISOBMFF 解析）、MOV/MP4 的 mvhd 建立時間；都讀不到才用手機傳來的 lastModified，再不行用收到的時間。
- Live Photo 以「同名 .MOV ＋ 照片」配對：影片晚到就放進照片的資料夾；影片先到（已放在 Videos/）時，照片到達後把影片搬過去並更新索引路徑。
- 整理方式在設定頁即時切換，只影響之後收到的檔案。
- 「智慧分類」（2026-12-02 完成第一版）：照片先依日期存好，再由桌面 UI 內的模型判斷後搬到類別資料夾。規格、測試數據與決策見 [SPEC-smart-classify.md](SPEC-smart-classify.md)。
- 發版（2026-12-02）：每次合併到 main，CI 全過後自動發 release，tag 格式 x.y.z（不加 v）。版本號依 Conventional Commits 計算（feat → y、fix 與其他 → z、`!` 或 BREAKING CHANGE → x），起始 0.2.0；0.x 版本標為 pre-release。Release 附 Windows（amd64、arm64）、macOS（Apple Silicon .app）、Linux（amd64）桌面程式與 SHA256SUMS.txt。
- 關閉視窗（2026-12-02 調整）：預設直接結束程式；「關閉視窗時縮到系統匣」改為設定頁的選項，預設關閉。已經存過這個設定的使用者維持原本的選擇。
- 外觀：設定頁提供「跟隨系統／淺色／深色」三選一，預設跟隨系統。選擇存在 settings.json（Windows 標題列也跟著切換），並同步到 localStorage，讓下次開啟時在畫面繪製前就套用，不會閃一下錯的主題。
