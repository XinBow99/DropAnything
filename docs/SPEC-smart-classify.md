# Spec Delta：智慧分類 — V1

狀態：approved（2026-12-02）。設計稿：https://claude.ai/artifact/Aef5x1WbgJkkAv4oFMuWPb 。未提到的部分沿用 [SPEC.md](SPEC.md)。

## 目標
設定頁選「智慧分類」後，收到的檔案依**預設大類**與**使用者自訂標籤**自動歸檔。能用檔案資訊判斷的用規則，照片內容才用模型。判斷全部在使用者的電腦上完成，檔案不離開電腦。

## 現況
`settings.OrganizeSmart` 已定義，但設定頁的選項是 disabled，`organizer` 把它當成依日期整理。

## 可行性測試（2026-12-02）
環境：headless Edge（與本機 WebView2 158 同核心）、RTX 5070 Ti、`@mediapipe/tasks-decision` 與 `tasks-retrieval` 1.2.3、模型 `embeddinggemma-2-text-vision-440m.litertlm`（388 MB，Apache-2.0）。
樣本：MediaPipe 範例的 10 張照片，加上 4 張自製的假畫面（收據、聊天、合約、設定頁）。

| 作法 | 標籤語言 | 第一名正確 |
|---|---|---|
| DecisionMaker（Dino Game 用的 API） | 英文 | 13/14 |
| DecisionMaker | 中文 | 13/14，但信心普遍較低 |
| UniversalEmbedder + cosine（Semantic Retriever 的底層） | 英文 | 11/14 |
| UniversalEmbedder + cosine | 中文 | 10/14 |

- 載入約 5 到 9 秒；暖機後每張約 45 到 85 ms；第一張 1.3 到 3.5 秒。
- 英文 DecisionMaker 唯一判錯的是 green_tree（判成寵物，信心 0.39）；正確的都在 0.50 以上。
- 14 張只能證明「跑得動」，不能當準確率。這批樣本沒有人物照，見下方第二輪。

第二輪（加入 10 張 MediaPipe 公開測試圖，共 24 張，DecisionMaker、英文描述）：
- 原本的人物描述（a photo of people, a portrait, selfie or group photo）很差：portrait 在 7 類表只有 0.31、在 12 類表只有 0.23；在 7 類表中，thumb_up 被判成文件且信心 0.60。
- 改成「a photo of a person」並採用下方類別表後，門檻 0.5 的結果是 19 張會搬移、5 張不搬。搬移的 19 張中 18 張正確；另 1 張是海灘上做瑜伽的人，被歸到自然風景（0.85），算有爭議。
- 不搬的 5 張：汽車 0.40、設定頁截圖 0.38、比讚的手 0.34、雜物拼貼 0.24、雙手 0.18。
- 描述是看著這 24 張調的，數字偏樂觀。城市建築、合照沒有測試樣本。
- 白板筆記類別容易吸走不相關的照片，所以拿掉。

第三輪（132 張公開標註圖，沒有拿來調過描述；貓狗、食物、車、人臉各 20 張，收據 20 張，建築街景與自然風景 32 張）：

| 作法 | 第一名正確 | 設門檻後 搬移／正確 |
|---|---|---|
| **UniversalEmbedder，細項描述取最高分再合併成大類** | 115/132 | 領先第二名 0.01 以上：108／106 |
| UniversalEmbedder，一類一句 | 113/132 | 領先 0.01 以上：88／88 |
| DecisionMaker，一類一句 | 105/132 | 信心 0.5：67／66 |
| DecisionMaker，細項合併 | 93/132 | 信心 0.5：67／66 |

推翻第一、二輪選 DecisionMaker 的結論。交通工具最弱（12/20，其餘判成其他而不搬）。植物與截圖沒有獨立樣本。

自訂標籤（DreamBooth 資料集，30 個物件，每個拿 1 或 3 張當參照，用沒看過的照片測 58 次）：

| 參照 | 30 個標籤選對 | 門檻 | 命中 | 誤中無關照片 | 誤中其他物件 |
|---|---|---|---|---|---|
| 1 張圖 | 58/58 | 0.85 | 55/58 | 1/3960 | 17/4292 |
| 3 張圖取最高 | 58/58 | 0.85 | 58/58 | 4/3960 | 28/4292 |
| 3 張圖取最高 | 58/58 | 0.88 | 56/58 | 1/3960 | 2/4292 |
| 只有文字 | 41/58 | 0.65 | 56/58 | 102/3960 | 299/4292 |

文字只寫物件名稱（a photo of a teapot），分不出同類的不同個體。正式流程會先把照片縮到 768px，用同一條流程重測（上表是原圖）：門檻 0.84 時，1 張圖命中 57/58、誤中無關照片 6/3960、誤中其他物件 30/4292；3 張圖為 58/58、8/3960、42/4292。0.85 時 1 張圖只有 53/58，所以採用 **0.84**。門檻是在同一批資料上選的，數字偏樂觀。

DreamBooth 的照片主體明顯、背景可能相近，真實情況會差一些。圖對圖的分數（命中約 0.87 到 0.93）和文字對圖（約 0.66 到 0.70）範圍不同，不能直接比大小。

Wails 驗證（2026-12-02，WebView2 158，RTX 5070 Ti）：模型載入約 5 到 10 秒；視窗隱藏時照常推論；libheif 的範例 HEIC（1280×854）解碼約 0.12 秒。Wails 會把整個回應放進記憶體，一次讀 388 MB 會讓 Go 佔用約 840 MB，所以模型分段讀取（每次 4 MiB，約 10 MB）。

端對端（真實程式、隔離的設定資料夾、模擬手機上傳）：模型下載並通過 SHA-256 驗證；下載期間傳的 7 個檔案全部分對，包含 HEIC；自訂標籤的「試試看」正確；沒有對外連線。

- **還沒驗證**：真實 iPhone 的照片與 Live Photo、內顯或較舊的 GPU、macOS、Linux。

## 設計
1. **用 UniversalEmbedder**（`@mediapipe/tasks-retrieval`）：每張照片算一次向量，再和參照的向量比對。不需要 `tasks-decision`。
2. **先存檔、後分類**：檔案先照日期規則存好並回應手機，再由背景佇列分類後搬移。分類慢、失敗或當機都不影響傳送，檔案也不會遺失。
3. **模型在桌面 UI 的 Web Worker 執行**（WebGPU）。Go 負責佇列、提供檔案內容、搬移檔案；前端只回傳類別與信心。
4. **搬移由 Go 在 `upload` 的 commit 鎖內進行**，並用 `Relocate` 更新索引，避免和去重、Live Photo 配對互相干擾。已配對的 MOV 跟著照片一起搬；晚到的 MOV 要能在類別資料夾找到照片。
5. **未完成的分類記在索引**（`dedup.Record` 加一個選填欄位），重開程式後接著做。
6. **沒把握就不搬**，留在 `Photos/YYYY/MM/`。門檻：圖片參照相似度 0.84；文字與大類看領先第二名 0.01。實作時用真實照片再校正。
7. **模型第一次啟用時才下載**，由 Go 執行：先顯示大小並取得同意；固定 revision；可續傳；驗證 SHA-256 `92dcbea108899e5d6e30d919b0744f90d9967e80c67a4ab5503ac16d54f62eb0`；存在使用者快取資料夾，不放進輸出資料夾。
8. **沒有 WebGPU 時**（例如 Linux 的 WebKitGTK）選項停用並說明原因。V1 不做 CPU fallback。

### 隱私（必要條件）
MediaPipe 官方 README 說明它會把效能與使用量指標傳給 Google；套件內有 `https://odml.pa.googleapis.com/v1/log`。桌面頁面加上 CSP（`connect-src 'self'` 等）擋掉所有對外連線。
已測：在這組 CSP 下，模型載入與推論正常，也沒有觀察到對外請求。未加 CSP 的那次測試也沒有觀察到，所以「指標何時送出」未知，仍以 CSP 保證。
WASM 隨程式內嵌，不從 CDN 載入；執行檔約增加 24 MB。

### 判斷順序
1. **檔案資訊規則**（不用模型）：影片到 `Videos/YYYY/MM/`；Live Photo 的 MOV 跟著照片；檔名以 Screenshot、螢幕擷取畫面 等開頭的圖片到 `Photos/螢幕截圖/`；文件、音訊、壓縮檔、其他到 `Files/{文件|音訊|壓縮檔|其他}/YYYY-MM-DD/`。
2. **自訂標籤的圖片參照**：相似度最高且過門檻就採用。
3. **文字比對**：自訂標籤的文字參照和預設大類一起比，領先第二名夠多才採用。
4. 其他 → 留在 `Photos/YYYY/MM/`。

### 預設大類（`Photos/{大類}/YYYY/MM/`）
細項描述只用來計分，不建子資料夾；之後要細分成狗、貓時可直接沿用。

| 大類 | 細項描述 |
|---|---|
| 人物 | a photo of a person |
| 動物 | a photo of a dog／a photo of a cat／a photo of a bird or another animal |
| 食物 | a photo of food, a meal／a photo of a drink, coffee or tea／a photo of fruit or dessert |
| 風景 | a nature landscape photo, mountain, beach, sea, sky, sunset／a photo of plants, trees, flowers or a garden／a photo of a city, street, building or architecture |
| 交通工具 | a photo of a vehicle, car, motorcycle, train or airplane |
| 文件 | a photo or scan of a receipt or invoice with prices and a total／a photo or scan of a paper document, contract, form or book page |
| 螢幕截圖 | a screenshot of a phone app, chat conversation or web page |
| （不搬移） | a photo of an object or something else |

### 自訂標籤
- 一個標籤＝名稱（也是資料夾名稱）＋ 1 到多個參照。每個參照是一張圖或一段文字，可以混用。
- 多個參照取最高分，任一個符合即可。
- 例：`我的水瓶` → 圖 3 張；`露營` → 文字「tent and camping gear outdoors」。
- 參照圖的縮圖複本存在使用者設定資料夾，不放輸出資料夾。向量不存檔，Worker 啟動後重算（每個參照約 0.1 秒），換模型也不會有舊向量。
- Worker 閒置 2 分鐘後關閉，釋放 GPU 記憶體。
- 名稱用 `fsutil.SafeName` 檢查，不可重複，也不可和預設大類同名。
- 設定頁可新增、改名、刪除標籤與參照。只影響之後收到的檔案；刪除標籤不動已歸檔的檔案。

### HEIC
Chromium 不能直接解 HEIC，而 iPhone 照片多半是 HEIC。提案：在 Worker 內按需載入 `libheif-js`（WASM 約 1.5 MB，LGPL-3.0，需附授權聲明），只用來產生給模型看的縮圖。原檔不變。

## 程式位置
- `internal/smart/`：標籤、模型下載與驗證
- `internal/organizer/`：類別資料夾路徑、Live Photo 配對
- `internal/upload/`、`internal/dedup/`：鎖內搬移、待分類欄位
- `internal/core/smart.go`：佇列；`cmd/dropanything/assets.go`：CSP、提供模型和檔案給前端
- `desktop/src/smart/`：Worker、比對規則、HEIC 解碼、前端佇列；`SmartSettings`、`EnableSmart`、`LabelEditor`：畫面

## 指令
- 測試：`go test ./...`；`npm test`、`npm run check`（在 `desktop/`）
- 建置：`./scripts/build-desktop.ps1 -Dev`

## 測試策略
- Go 單元測試：佇列重啟續作、低信心不搬、搬移後索引正確、檔名衝突、Live Photo 兩種到達順序、下載續傳與 hash 不符。分類器以介面替換，CI 不需要 GPU 或模型。
- 前端 vitest：比對與合併大類、圖片與文字參照的優先順序、門檻、錯誤處理。
- 手動：真實視窗加真實 iPhone 照片。

## 驗收條件
- 模型未下載、載入失敗或分類失敗時，上傳仍成功，檔案留在日期資料夾。
- 搬移後，歷史紀錄「顯示檔案」可用，再次上傳同一張會被跳過。
- Live Photo 不論誰先到，最後都在同一個資料夾。
- 啟用並分類期間，桌面頁面沒有任何對外連線；唯一的對外下載是使用者同意的模型檔。
- 縮到系統匣時仍能完成分類；做不到就在視窗重新顯示後接續。
- 新增「我的水瓶」並給一張圖後，下一張水瓶照片進入 `Photos/我的水瓶/`，無關照片不會。
- 切換到其他整理方式後，行為與現在相同。

## 界線
- 一律：保留原檔 byte-for-byte；搬移不可覆寫既有檔案。
- 先問：新增依賴（`@mediapipe/tasks-retrieval`、`libheif-js` 經本規格核准後才加）、改 CI、改索引格式（除上述欄位）。
- 禁止：把照片、檔名或 hash 傳到外部；未經同意下載模型。

## 這版不做
- 語意搜尋：使用者已確認不做（2026-12-02），只做上傳後的分類。
- 影片內容、PDF 與文件內容的分類：只看檔案類型，不讀內容。
- 辨識「是誰」：需要另外的人臉模型，這個模型只判斷照片主題是不是人。
- 證件類別：把證件集中在一個資料夾有隱私風險。
- 重新整理舊照片、CPU fallback、大類底下的子資料夾（狗、貓）。

## 已確認的決策（2026-12-02）
- 資料夾用 `Photos/類別/年/月`。
- 加入 `libheif-js`（LGPL-3.0），附授權聲明，以獨立檔案按需載入。
- 自訂標籤的圖片參照優先於文字與預設大類。
- 標籤編輯器有「試試看」：選一張照片看會分到哪裡，不搬動檔案。
- 紀錄頁顯示分類，並可依分類篩選。
- 設定頁改成兩欄（2026-12-02）：左側項目（檔案儲存、智慧分類、網路、外觀、一般），右側是扁平的群組，不再卡片包卡片；空間不夠時一次顯示一欄。設計稿的設定頁與標籤編輯器以此為準。
- 設定頁可移除模型；分類失敗的照片可以「重新分類」。
