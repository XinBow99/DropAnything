# 階段 1 實機測試

階段 1 的 PoC：純 Go CLI 加上手機網頁，可以上傳、續傳、去重。這份清單是自動化測試涵蓋不到、需要用真的手機確認的部分。

## 準備

```powershell
cd mobile; npm install; npm run build; cd ..
go build -o bin/dropanything-poc.exe ./cmd/dropanything-poc
.\bin\dropanything-poc.exe --out D:\DropTest
```

- `--out` 必須是已存在的資料夾，建議放在 repo 外面。
- 終端機會列出網卡（▶ 是選中的那張）和 QR code。要換網卡就加 `--iface <名稱或 IP>`；QR 掃不到可以加 `--qr-invert`。
- 第一次執行時，Windows 防火牆跳出詢問請按「允許」。
- 需要的工具：[exiftool](https://exiftool.org/)，用來確認檔案格式和 EXIF/GPS 有沒有保留。

每一項測完，在最後的結果表填上 ✅ 或 ❌，有問題就附上說明。

---

## A. 連線

| # | 步驟 | 預期結果 |
|---|---|---|
| A1 | 用手機相機掃 QR | 頁面顯示「已連線，可以選擇檔案」，網址列看不到 `?t=`，終端機印出 `Device connected: iPhone/Android` 和一張新的 QR |
| A2 | 重新整理頁面 | 仍然是已連線，不用重掃 |
| A3 | 用另一支手機或無痕分頁，打開終端機上**第一個**網址 | 顯示「QR code 已失效」，按鈕無法按 |
| A4 | 掃終端機上**最新**的 QR | 可以正常連線 |
| A5 | 等 10 分鐘不掃 | 終端機自動印出新的 QR，舊的失效 |

## B. 上傳與去重

| # | 步驟 | 預期結果 |
|---|---|---|
| B1 | 「照片／影片」選 5 張照片 | 每列依序顯示：計算中 → 檢查中 → 上傳中 N% → 完成；終端機印出 `Received ... (verified)` |
| B2 | 同一批再選一次 | 全部顯示「跳過：電腦上已經有了」，輸出資料夾不會多出 `_1` 檔案 |
| B3 | 同一次選檔中重複選到同一張 | 第二張顯示「跳過：和清單中另一個檔案內容相同」 |
| B4 | 重開 CLI，再選同一批 | 終端機顯示 `Known files: N`，手機上全部跳過 |
| B5 | 刪掉輸出資料夾裡的一個檔案，再上傳它 | 可以正常重新上傳 |
| B6 | 重新整理頁面後 | 連線訊息會顯示「這次連線電腦已收到 N 個、跳過 M 個」 |
| B7 | 「任何檔案」選一個 PDF 或 zip | 正常上傳 |
| B8 | 用不存在的資料夾當 `--out` 啟動 CLI | CLI 直接報錯並結束，不會自己建立資料夾 |
| B9 | （選做）`--out` 放在隨身碟上，上傳中拔掉隨身碟 | 上傳顯示失敗，新的上傳顯示「電腦上的輸出資料夾無法使用」；CLI 不會當掉 |

## C. 續傳（需求 2）

用一支 **500 MB 以上**的影片測試。

| # | 步驟 | 預期結果 |
|---|---|---|
| C1 | 上傳到一半時關掉 Wi-Fi，過 10 秒再打開 | 自動從斷點接著傳，不是從 0% 開始 |
| C2 | 上傳到一半時鎖屏 1 分鐘，再解鎖 | 回到頁面 5 秒內繼續上傳 |
| C3 | 上傳到一半時切到其他 App 3 分鐘再切回來 | 同 C2。如果已經顯示「失敗：連不上電腦」，回到頁面後應該自動重試 |
| C4 | 上傳到一半時重新整理頁面，再選同一支影片 | 算完 hash 後從斷點接著傳 |
| C5 | 上傳到一半時關掉 CLI，再重開 | 舊的 session 失效，頁面顯示「連線已失效，請重新掃描」；掃新 QR、重新選檔後從斷點接著傳 |

> 頁面是透過 HTTP 連線，瀏覽器不允許網頁阻止螢幕自動鎖定。上傳時頁面會提示「請保持螢幕開啟」，鎖屏後靠續傳接回來。

## D. 一次選 1000 個檔案（需求 4）

| # | 步驟 | 預期結果 |
|---|---|---|
| D1 | 一次選 1000 張以上的照片 | 頁面不會卡死，清單可以捲動；同時最多 2 個「計算中」、3 個「上傳中」 |
| D2 | 上傳過程中觀察 | 手機不發燙到降速、Safari 不會重新載入頁面（iOS 記憶體不足時會這樣） |
| D3 | 全部完成後 | 頁面摘要和終端機的 `Received` 行數一致 |

## E. iPhone 原檔驗證（需求 1，最重要）

在 iPhone 上分別用兩個按鈕各傳一次。用 exiftool 檢查收到的檔案：

```powershell
exiftool -FileType -MIMEType -ImageSize -DateTimeOriginal -GPSPosition -ContentIdentifier D:\DropTest\IMG_1234.*
```

| # | 項目 | 「照片／影片」 | 「任何檔案」（從「檔案」App 選） | 要記錄的資訊 |
|---|---|---|---|---|
| E1 | HEIC 照片 | | | 清單顯示的類型（`image/heic` 或 `image/jpeg`）、副檔名、exiftool 的 FileType |
| E2 | EXIF / GPS | | | `DateTimeOriginal`、`GPSPosition` 是否還在 |
| E3 | Live Photo | | | 是否同時收到 `.HEIC` 和 `.MOV`；兩者的 `ContentIdentifier` 是否相同 |
| E4 | 2 GB 影片 | | | 收到的大小是否和原檔相同（iOS 可能會先壓縮，出現「正在準備…」） |
| E5 | iOS 設定 | | | 「設定 → 相機 → 格式」是「高效率」還是「最相容」 |

**作為對照的原檔**：用傳輸線或 AirDrop 把同一張照片傳到電腦，比較大小和 hash：

```powershell
Get-FileHash D:\DropTest\IMG_1234.HEIC; Get-FileHash D:\AirDrop\IMG_1234.HEIC
```

> Get-FileHash 預設用 SHA-256，不是 DropAnything 使用的 BLAKE3，但用來比對兩個檔案是否相同已經足夠。

這一節的結果會決定階段 2 的 livephoto handler 和「保留原檔」該怎麼設計。

## F. Android 與其他連線方式

| # | 步驟 | 預期結果 |
|---|---|---|
| F1 | Android Chrome 重做 B1、C1、E2 | 同上 |
| F2 | 電腦連上手機熱點，用 `--iface` 選熱點那張網卡 | 終端機標示為 `hotspot`，可以正常上傳 |
| F3 | USB 網路共享（iPhone 或 Android） | 終端機標示為 `usb`，可以正常上傳 |

---

## 結果

| 項目 | 結果 | 備註（手機型號、iOS/Android 版本、問題說明） |
|---|---|---|
| A 連線 | | |
| B 上傳與去重 | | |
| C 續傳 | | |
| D 1000 個檔案 | | |
| E iPhone 原檔 | | |
| F Android / 熱點 / USB | | |

## 已知限制（階段 1）

- 放棄的上傳會一直留在 `{out}/.dropanything/tmp/`，目前不會自動清理。
- session 存在記憶體，CLI 重開後手機需要重掃 QR。
- 去重索引在 `{out}/.dropanything/index.jsonl`，換一個輸出資料夾就等於重新開始。
- 檔案先直接放在輸出資料夾根目錄，依日期歸檔是階段 2 的工作。
