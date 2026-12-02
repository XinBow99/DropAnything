<div align="center">

<img src="assets/logo/dropanything.svg" width="96" height="96" alt="DropAnything logo: a cat peeking out of a box">

# DropAnything

**A fast, private, and cross-platform LAN file sharing app.**
**Transfer files of any format or size directly between devices.**

[English](#english) · [中文](#中文)

</div>

---

## English

> **Status:** Early development. Features below describe the MVP target; see [Roadmap](#roadmap).

### Why DropAnything?

Getting photos, videos and files off your phone and onto your own computer shouldn't require a cloud account, a cable, or another app on your phone.

- **No app on your phone** — scan a QR code, upload from the browser. Works on iPhone and Android.
- **Private by design** — files travel over your local network straight to your computer. Nothing goes through a cloud server.
- **Any format, any size** — resumable chunked uploads, so multi-GB videos survive a locked screen or a dropped connection.
- **Original quality** — files are stored byte-for-byte; EXIF, GPS and timestamps are preserved.
- **No duplicates** — files are hashed before upload; anything already on your computer is skipped.
- **Auto-organized** — photos and videos are sorted into folders by the date they were taken.
- **No Wi-Fi? Still works** — use your phone's hotspot or USB tethering.

### How it works

```
Phone browser ──(LAN / hotspot / USB tethering)──▶ DropAnything on your computer
  1. Scan QR code                                    • Verifies one-time token
  2. Pick files, hash locally                        • Skips files it already has
  3. Resumable upload (tus)                          • Verifies hash, organizes to disk
```

### Quick start

1. Download and run DropAnything on your computer (Windows / macOS).
2. Allow it through the firewall when prompted.
3. Make sure your phone and computer are on the same network
   (same Wi-Fi, your phone's hotspot, or USB tethering).
4. Scan the QR code shown on your computer with your phone's camera.
5. Tap **Photos & Videos** or **Any File**, select, and upload.

Files land in your chosen output folder:

```
DropAnything/
├─ Photos/2026/12/
├─ Videos/2026/12/
└─ Files/2026-12-02/
```

### Build from source

Requirements: Go 1.26+, Node.js 20.19+ (or 22.12+). The desktop app uses [Wails v3](https://v3.wails.io) as a Go library; no Wails CLI is needed.

```powershell
git clone https://github.com/XinBow99/DropAnything.git
cd DropAnything

# release build: no console window, no developer tools
./scripts/build-desktop.ps1

# development build: console window with logs, right-click "Inspect"
./scripts/build-desktop.ps1 -Dev

./bin/DropAnything.exe
```

The script builds `mobile/` and `desktop/` with npm, then the Go app with both embedded. On macOS/Linux, run the same steps by hand: `npm run build` in both folders, then `go build -tags production -o bin/DropAnything ./cmd/dropanything`.

### Tech stack

| Part | Tech |
|---|---|
| Desktop app | Go, Wails v3, Svelte 5, Tailwind CSS |
| Mobile client | TypeScript, Vite (served by the desktop app) |
| Upload | [tus](https://tus.io) resumable protocol (tusd / tus-js-client) |
| Hashing | BLAKE3 via hash-wasm in a Web Worker |
| Storage | SQLite (modernc.org/sqlite, no CGO) |

### Roadmap

- [ ] LAN upload with resumable transfers and deduplication
- [ ] Date-based organizing, Live Photo pairing
- [x] Smart sorting by photo content, with your own labels (on-device model, optional download)
- [ ] Desktop UI with system tray
- [ ] Windows / macOS installers
- [ ] Text, clipboard and link drops
- [ ] Cross-network transfer (WebRTC)

### FAQ

**My phone can't connect.**
Check that both devices are on the same network, and that DropAnything is allowed through your computer's firewall. If your computer has several network adapters, pick the right one in the app.

**Does iPhone keep HEIC and Live Photos?**
Use **Photos & Videos** for camera roll items. iOS behavior when picking files in the browser varies between versions; if you see JPEG conversions, please open an issue with your iOS version.

**Does it use my mobile data?**
On the same Wi-Fi, hotspot or USB tethering, transfers stay local. Note that your *computer* may use your phone's data for its own traffic while connected to a hotspot.

### License

[MIT](https://github.com/XinBow99/DropAnything/tree/main#MIT-1-ov-file)

---

## 中文

> **狀態：** 早期開發中。以下功能為 MVP 目標，進度請見[開發計畫](#開發計畫)。

### 為什麼要用 DropAnything？

把手機裡的照片、影片和檔案傳回自己的電腦，不應該需要雲端帳號、傳輸線，或在手機上多裝一個 App。

- **手機免安裝**：掃 QR code，直接用瀏覽器上傳，iPhone、Android 都能用。
- **隱私優先**：檔案透過區網直接傳到你的電腦，不經過任何雲端伺服器。
- **任何格式、任何大小**：分塊續傳，好幾 GB 的影片遇到鎖屏或斷線也能接著傳。
- **保留原檔**：逐 byte 原樣儲存，EXIF、GPS、拍攝時間都會保留。
- **不重複備份**：上傳前先算 hash，電腦上已經有的檔案會自動跳過。
- **自動整理**：照片和影片依拍攝日期歸檔到資料夾。
- **沒有 Wi-Fi 也能用**：開手機熱點或 USB 網路共享即可。

### 運作方式

```
手機瀏覽器 ──（區網／熱點／USB 共享）──▶ 電腦上的 DropAnything
  1. 掃 QR code                          • 驗證一次性 token
  2. 選檔，在手機端算 hash                 • 跳過已存在的檔案
  3. 可續傳上傳（tus）                     • 驗證 hash，歸檔到硬碟
```

### 快速開始

1. 在電腦（Windows / macOS）下載並執行 DropAnything。
2. 跳出防火牆詢問時，請按「允許」。
3. 確認手機和電腦在同一個網路（同一個 Wi-Fi、手機熱點或 USB 網路共享）。
4. 用手機相機掃描電腦上顯示的 QR code。
5. 點「照片／影片」或「任何檔案」，選好後開始上傳。

檔案會存到你設定的輸出資料夾：

```
DropAnything/
├─ Photos/2026/12/
├─ Videos/2026/12/
└─ Files/2026-12-02/
```

### 從原始碼建置

需求：Go 1.26+、Node.js 20.19+（或 22.12+）。桌面程式把 [Wails v3](https://v3.wails.io) 當成 Go 套件使用，不需要安裝 Wails CLI。

```powershell
git clone https://github.com/XinBow99/DropAnything.git
cd DropAnything

# 正式版：沒有終端機視窗，也沒有開發者工具
./scripts/build-desktop.ps1

# 開發版：保留終端機視窗（顯示 log）和右鍵「檢查」
./scripts/build-desktop.ps1 -Dev

./bin/DropAnything.exe
```

腳本會先用 npm 建置 `mobile/` 和 `desktop/`，再把兩者包進 Go 程式。macOS／Linux 請手動執行同樣的步驟：兩個資料夾各跑 `npm run build`，再執行 `go build -tags production -o bin/DropAnything ./cmd/dropanything`。

### 技術棧

| 部分 | 技術 |
|---|---|
| 桌面程式 | Go、Wails v3、Svelte 5、Tailwind CSS |
| 手機端 | TypeScript、Vite（由桌面程式提供） |
| 上傳 | [tus](https://tus.io) 可續傳協定（tusd / tus-js-client） |
| Hash | BLAKE3（hash-wasm，在 Web Worker 中執行） |
| 儲存 | SQLite（modernc.org/sqlite，不需 CGO） |

### 開發計畫

- [ ] 區網上傳，支援續傳與去重
- [ ] 依日期歸檔、Live Photo 配對
- [ ] 桌面 UI 與系統匣
- [ ] Windows / macOS 安裝檔
- [ ] 文字、剪貼簿、網址傳送
- [ ] 跨網路傳輸（WebRTC）

### 常見問題

**手機連不上？**
確認兩台裝置在同一個網路，並且電腦防火牆已允許 DropAnything。如果電腦有多張網卡，請在程式中選擇正確的那一張。

**iPhone 會保留 HEIC 和 Live Photo 嗎？**
相簿裡的內容請用「照片／影片」上傳。iOS 在瀏覽器中選檔的行為會因版本而不同，如果發現被轉成 JPEG，請開 issue 並附上你的 iOS 版本。

**會用到手機流量嗎？**
在同一個 Wi-Fi、熱點或 USB 共享下，傳輸都在本地進行。但要注意，電腦連上手機熱點時，電腦本身的其他網路活動可能會消耗手機流量。

### 授權

[MIT](https://github.com/XinBow99/DropAnything/tree/main#MIT-1-ov-file)
