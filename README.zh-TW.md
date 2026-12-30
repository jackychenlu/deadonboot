<div align="center">

<h1>deadonboot 💀</h1>

<p align="center">
  <img src="https://img.shields.io/badge/%E5%8F%AF%E4%BB%A5%E6%AA%A2%E6%9F%A5-Linux%20%C2%B7%20Windows%20%C2%B7%20%E7%B6%B2%E9%A0%81%E7%89%88-b3261e?style=for-the-badge" alt="可以檢查: Linux · Windows · 網頁版">
  <img src="https://img.shields.io/badge/%E9%9C%80%E8%A6%81%E9%A1%AF%E7%A4%BA%E5%8D%A1-%E4%B8%8D%E7%94%A8-1c2620?style=for-the-badge" alt="需要顯示卡: 不用">
  <img src="https://img.shields.io/badge/go-1.27.5%2B-00add8?style=for-the-badge" alt="go: 1.27.5+">
  <img src="https://img.shields.io/badge/%E6%8E%88%E6%AC%8A-MIT-1c2620?style=for-the-badge" alt="授權: MIT">
</p>

<h3><a href="README.md">English</a> | 繁體中文</h3>

遊戲打包好了，<b>它開得起來嗎？</b><br>
deadonboot 會把成品打開一次，看看畫面，然後告訴你三種答案之一：<br>
開得起來、成品有問題，或是這台電腦跑不動。

<br>

![一個壞掉的網頁版成品：檔名只差在大小寫](docs/run-zh.png)

</div>

不用寫腳本，也不用改遊戲。給它資料夾、`.zip`、程式或 `index.html` 就好。

## 功能特色 🎯

- [x] **找出黑畫面、當掉和少掉的檔案**，趕在玩家之前
- [x] **告訴你要改什麼**：少了哪個檔案、哪個檔名大小寫不對
- [x] **分得出是不是電腦的問題**，沒有顯示卡的伺服器不會誤報
- [x] **幫你按下開始**，再看遊戲有沒有壞
- [x] **和確定能跑的版本對照**
- [x] **附截圖的報告**，寫明原因和遊戲印出的訊息
- [x] **結束代碼**可以給自動建置用

### 抓得到什麼

| | |
|---|---|
| **黑畫面** | 視窗有出現，但一直是黑的，或只有一種顏色 |
| **當掉** | 遊戲當掉、因為錯誤結束，或自己關掉 |
| **少東西** | 沒有包進去的檔案、程式庫、`.pck` 或 `_Data` 資料夾 |
| **大小寫不同** | 程式寫 `art/hero.png`，成品裡是 `Art/Hero.png`：Windows 沒事，Linux 和多數網站主機會找不到 |
| **指到某個人的資料夾** | 像 `C:\Users\…\hero.png` 這種路徑 |
| **卡住** | 沒有視窗、視窗沒有回應，或出錯後畫面完全不動 |

加上 `--play`，它會幫你按下開始，再看遊戲有沒有壞：

```
$ deadonboot --lang zh-TW --play "enter, wait 2s, click 50% 70%" ./build/linux

✗ 這個成品有問題。

發生了什麼
  畫面是黑的
  啟動時正常，這是照著操作之後才發生的
      enter, wait 2s, click 50% 70%
```

你會拿到 `report.html`，裡面有截圖、原因和遊戲印出的訊息；另外還有 `report.json`、`log.txt` 和截圖檔。


![報告頁面：最上面是結果，接著是原因，還有觀察時拍的六張截圖。圖中是英文版，加上 --lang zh-TW 就是中文](docs/report.png)

## 環境需求 📦

deadonboot 本身只有一個檔案，不用另外安裝東西，可以在 Windows 10 以上、macOS 13 以上或 Linux 執行。還需要什麼，要看你檢查哪一種成品：

| 成品 | 在哪裡檢查 | 還需要 |
|---|---|---|
| 網頁版 | Linux、Windows、macOS | Chrome 或 Chromium |
| Linux 版 | Linux | `Xvfb`。有 `glxinfo` 還能量繪圖能力。Debian、Ubuntu：`apt install xvfb mesa-utils` |
| Windows 版 | Windows，桌面不能鎖住 | 不用 |
| Windows 版 | Linux | `Xvfb` 和 Wine |

## 快速開始 🚀

到[最新的 release](https://github.com/jackychenlu/deadonboot/releases/latest) 下載適合你電腦的檔案：

| 電腦 | 檔案 |
|---|---|
| Windows 64 位元 | `deadonboot-windows-x64.zip` |
| Apple 晶片的 Mac | `deadonboot-macos-arm64.tar.gz` |
| Intel 處理器的 Mac | `deadonboot-macos-x64.tar.gz` |
| Linux，64 位元 Intel 或 AMD | `deadonboot-linux-x64.tar.gz` |

**Windows：** 解壓縮後，在那個資料夾打開終端機，把成品交給它。它沒有自己的視窗，直接點兩下不會有作用。

```powershell
.\deadonboot.exe --lang zh-TW C:\path\to\build
```

**macOS 和 Linux：** 一樣在終端機執行，這裡以 Linux 為例：

```sh
curl -LO https://github.com/jackychenlu/deadonboot/releases/latest/download/deadonboot-linux-x64.tar.gz
tar -xzf deadonboot-linux-x64.tar.gz
./deadonboot --lang zh-TW ./build
```

如果系統跳出警告，請看[常見問題](#-windows-或-macos-跳出警告)。

有 [Go](https://go.dev/dl/) 1.27.5 以上的話，也可以自己編譯：`go install github.com/jackychenlu/deadonboot@latest`，編好的檔案在 `~/go/bin` 裡。

## 運作方式 🧭

```mermaid
flowchart TD
    A["你的成品"] --> B["先量這台電腦<br>顯示測試圖，再讀回來"]
    B --> C["啟動遊戲<br>看畫面"]
    C --> D{"有沒有畫面？<br>有沒有一直開著？"}
    D -->|有| P["照 --play 的步驟操作<br>（有寫才做）"]
    P --> OK["開得起來<br>結束代碼 0"]
    D -->|沒有| E{"可能是<br>電腦的問題嗎？"}
    P -->|在這裡壞掉| E
    E -->|不可能| X["成品有問題<br>結束代碼 1"]
    E -->|有可能| U["無法判斷<br>結束代碼 3"]
```

## 是遊戲壞了，還是電腦跑不動？ ⚖️

自動打包用的伺服器沒有顯示卡，很多好好的遊戲在那裡也開不起來，所以「在伺服器上當掉」說明不了什麼。

deadonboot 會先量這台電腦：顯示一張自己的測試圖再讀回來，並查出有哪些繪圖能力。之後遊戲如果失敗，要確定不是電腦造成的，才會說成品有問題；否則答案是**無法判斷**，並寫出這台電腦缺什麼。

| 結束代碼 | 意思 |
|---|---|
| 0 | 開得起來 |
| 1 | 成品有問題 |
| 3 | 無法判斷：可能是這台電腦的問題 |
| 2 | 用法不對 |

想在比較弱的電腦上也得到明確答案，就再給它一個確定能跑的版本，例如上次發佈的版本：

```sh
deadonboot --control ./last-release ./build
```

你的版本失敗、那個版本開得起來，就是新版本變了；兩個都失敗，就是電腦的問題。

## 使用 🎮

```sh
deadonboot ./build                      # 資料夾，它會自己找到遊戲
deadonboot gumdrop.zip                  # 玩家會下載的那個檔案
deadonboot ./build -- --level 3         # 給遊戲的參數
deadonboot --lang zh-TW --out report ./build
```

| 選項 | 作用 |
|---|---|
| `--play 步驟` | 遊戲啟動後要按什麼，寫法見下面 |
| `--control 成品` | 確定能跑的版本，你的版本失敗時才會啟動它 |
| `--watch 10s` | 有畫面之後觀察多久，做完最後一步也會再觀察這麼久 |
| `--wait 45s` | 最多等多久才要有畫面 |
| `--strict` | 只是警告也算失敗 |
| `--json` | 用 JSON 印出結果 |
| `--out 資料夾` | 報告放哪裡 |
| `--lang en`、`--lang zh-TW` | 報告的語言 |

### 按下開始

很多成品看得到選單，下一步才壞。`--play` 可以寫一串步驟，中間用逗號隔開：

| 步驟 | 作用 |
|---|---|
| `enter`、`space`、`a`、`f1` | 按一個鍵，按下四分之一秒：英文字母、數字、`f1` 到 `f12`、方向鍵（`up`、`down`、`left`、`right`）、`esc`、`tab`、`shift`、`ctrl`、`alt`、`backspace`、`delete`、`home`、`end`、`pageup`、`pagedown` |
| `hold right 2s` | 按住一個鍵 |
| `click`、`click 50% 70%` | 點畫面正中央，或點離左邊和上面多遠的地方 |
| `wait 3s` | 等一下。沒寫的話，兩步之間會隔半秒 |

遊戲通過平常的檢查之後才會開始做這些步驟。報告裡有每一步之後的截圖；原本不動的畫面做完還是沒變，報告也會說。做完之後遊戲自己關掉也算有問題，所以不要寫會離開遊戲的步驟。

在 GitHub Actions 裡：

```yaml
- run: sudo apt-get update && sudo apt-get install -y xvfb mesa-utils
- run: go install github.com/jackychenlu/deadonboot@latest
- run: ~/go/bin/deadonboot ./build
- uses: actions/upload-artifact@v4
  if: always()
  with: { name: boot-report, path: deadonboot-report }
```

## 先知道這些 💡

- **它會真的執行遊戲。** 只檢查你信得過的成品。在 Linux 上，遊戲會用隱藏的螢幕和空的家目錄，但沒有被關起來。
- **它不會自己玩。** `--play` 只會照你寫的步驟、在固定的時間做，不會看畫面判斷，也不支援搖桿和觸控。第二關才壞的遊戲還是算開得起來。
- **有畫面不等於畫面正確。** 只要超過一種顏色就算有畫面，貼圖遺失變成粉紅色也算。
- **在 Linux 上一律不用顯示卡繪圖**，因為隱藏的螢幕沒有顯示卡。
- **在 Windows 上檢查時，遊戲視窗會跳到最前面**，那幾秒請先別動電腦。`--play` 在那裡用的是真的滑鼠和鍵盤，如果前面是別的視窗，它就會停手。
- **在 Windows 上，有些引擎不理會空的設定資料夾**，會用真的那一個。
- **視窗沒有回應，只有 Windows 和網頁版看得出來。** Linux 上只會看到畫面完全不動。
- **網頁遊戲由這台電腦提供檔案**，並送出正確的標頭。你的網站主機有沒有送對，要用 [stuckat90](https://github.com/jackychenlu/stuckat90) 檢查。
- 想錄下遊玩畫面，請看 [playtape](https://github.com/jackychenlu/playtape)。

## 試過什麼 ✅

這是第一版。下表都是 2026 年 12 月 23 日和 24 日由自動測試跑出來的（macOS 是 12 月 30 日），還沒有真人用自己的遊戲或其他方式試過。上面的截圖是在 Linux 的 Chromium 158 檢查小測試頁面時拍的。

| | |
|---|---|
| Linux 版 | 在沒有顯示卡的 Ubuntu 24.04 上跑過：一個小測試遊戲的 20 種情況（有好有壞）、LÖVE 11.5、Godot 4.8 |
| 用 Wine 跑 Windows 版 | 用測試遊戲在 Wine 9 上跑過。Godot 4.8 在這版 Wine 還沒畫圖就當掉，工具回答「無法判斷」，這是對的 |
| 在 Windows 上跑 Windows 版 | 用測試遊戲在 GitHub 的 Windows Server 2025 上跑過。那裡沒有顯示卡，OpenGL 只有 1.1，所以黑畫面會回答「無法判斷」，加上 `--control` 才有明確答案 |
| 網頁版 | 用小測試頁面在 GitHub 的 Linux 和 Windows 上、以真的 Chrome 跑過，包括 WebGL 2。在 Apple 晶片和 Intel 的 macOS 上，各檢查過一個正常和一個壞掉的測試頁面。還沒試過 Godot 或 Unity 匯出的網頁 |
| `--play` | 用測試遊戲在 Linux、Wine 和 Windows Server 2025 上跑過，用測試頁面在 Chrome 跑過，也在 Linux 上用 LÖVE 11.5 和 Godot 4.8 跑過，按鍵和點擊都有收到；按住不放只用測試遊戲試過。沒試過用 Raw Input 或 DirectInput 讀鍵盤的遊戲，也沒試過有人正在用的桌面 |
| Unity、Unreal、GLFW、SDL | 沒有啟動過，只用範例訊息確認認得出它們的錯誤 |
| 有顯示卡的電腦、一般家用版 Windows、ARM 的 Windows 或 Linux | 沒試過 |
| 報告頁的外觀 | 在 Chrome 打得開，還沒有人看過 |

## 常見問題 🤔

### ❓ Windows 或 macOS 跳出警告

這些檔案沒有用付費憑證簽章，所以系統不知道是誰做的。檔案由 GitHub 直接用這個 repo 的程式碼編譯，release 裡的 `SHA256SUMS.txt` 列出每個檔案的檢查碼。

- **Windows：** 按 **其他資訊**，再按 **仍要執行**。如果開著[智慧型應用程式控制](https://support.microsoft.com/windows/smart-app-control-faq-285ea03d-fa88-4d56-882e-6698afdb7003)，Windows 會擋下沒有簽章的程式，也不能只放行其中一個。
- **macOS：** 用瀏覽器下載的檔案才會這樣，照上面用 `curl` 下載就不會。先試著打開一次，再到 **系統設定 > 隱私權與安全性** 按 **強制打開**。

### ❓ 它回答「無法判斷」

報告會寫這台電腦缺什麼。加上 `--control` 和一個確定能跑的版本，就會有明確答案。

### ❓ 有畫面，但全部是粉紅色

這樣還是算開得起來。只要超過一種顏色就算有畫面，所以報告裡的截圖也要看一下。

### ❓ 什麼成品都可以拿來檢查嗎？

不行。它會真的執行遊戲，只檢查你信得過的成品。

## 開發 🛠️

```sh
go test ./...
```

缺少某樣工具時，用到它的測試會略過。Godot 的測試要把 Godot 4 的路徑放在 `DEADONBOOT_GODOT`。沒有 Chrome 的話，先執行 `cd test/fakechrome && npm ci` 安裝替身，再設定 `DEADONBOOT_CHROME=$PWD/test/fakechrome/fakechrome.mjs`。替身不是瀏覽器，不能證明在 Chrome 上會動。

## 授權 📝

MIT，見 [LICENSE](LICENSE)。
