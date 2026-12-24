# deadonboot

遊戲打包好了，它開得起來嗎？

deadonboot 會把成品打開一次，看看畫面，然後告訴你三種答案之一：開得起來、成品有問題，或是這台電腦跑不動。

[English](README.md)

```
$ deadonboot --lang zh-TW ./build/linux

✗ 這個成品有問題。
  linux
  Godot, Linux · Linux, OpenGL 4.5, llvmpipe · 視窗出現於 0.4 秒 · 觀察了 10.4 秒

成品的問題
  遊戲要讀的檔案不在成品裡
      res://art/hero.png
    把它加進引擎的匯出清單，或拿掉用到它的地方。

deadonboot-report/report.html
```

不用寫腳本，也不用改遊戲。給它資料夾、`.zip`、程式或 `index.html` 就好。

## 抓得到什麼

| | |
|---|---|
| **黑畫面** | 視窗有出現，但一直是黑的，或只有一種顏色 |
| **當掉** | 遊戲當掉、因為錯誤結束，或自己關掉 |
| **少東西** | 沒有包進去的檔案、程式庫、`.pck` 或 `_Data` 資料夾 |
| **大小寫不同** | 程式寫 `art/hero.png`，成品裡是 `Art/Hero.png`：Windows 沒事，Linux 和多數網站主機會找不到 |
| **指到某個人的資料夾** | 像 `C:\Users\…\hero.png` 這種路徑 |
| **卡住** | 沒有視窗、視窗沒有回應，或出錯後畫面完全不動 |

它也能幫你按下開始，再看遊戲有沒有壞：

```
$ deadonboot --lang zh-TW --play "enter, wait 2s, click 50% 70%" ./build/linux

✗ 這個成品有問題。

發生了什麼
  畫面是黑的
  啟動時正常，這是照著操作之後才發生的
      enter, wait 2s, click 50% 70%
```

你會拿到 `report.html`，裡面有截圖、原因和遊戲印出的訊息；另外還有 `report.json`、`log.txt` 和截圖檔。

## 是遊戲壞了，還是電腦跑不動？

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

## 安裝

需要 [Go](https://go.dev/dl/) 1.27.5 以上。

```sh
go install github.com/jackychenlu/deadonboot@latest
```

再看你要檢查哪一種：

| 成品 | 在哪裡檢查 | 還需要 |
|---|---|---|
| 網頁版 | Linux、Windows、macOS | Chrome 或 Chromium |
| Linux 版 | Linux | `Xvfb`。有 `glxinfo` 還能量繪圖能力。Debian、Ubuntu：`apt install xvfb mesa-utils` |
| Windows 版 | Windows，桌面不能鎖住 | 不用 |
| Windows 版 | Linux | `Xvfb` 和 Wine |

## 使用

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

## 先知道這些

- **它會真的執行遊戲。** 只檢查你信得過的成品。在 Linux 上，遊戲會用隱藏的螢幕和空的家目錄，但沒有被關起來。
- **它不會自己玩。** `--play` 只會照你寫的步驟、在固定的時間做，不會看畫面判斷，也不支援搖桿和觸控。第二關才壞的遊戲還是算開得起來。
- **有畫面不等於畫面正確。** 只要超過一種顏色就算有畫面，貼圖遺失變成粉紅色也算。
- **在 Linux 上一律不用顯示卡繪圖**，因為隱藏的螢幕沒有顯示卡。
- **在 Windows 上檢查時，遊戲視窗會跳到最前面**，那幾秒請先別動電腦。`--play` 在那裡用的是真的滑鼠和鍵盤，如果前面是別的視窗，它就會停手。
- **在 Windows 上，有些引擎不理會空的設定資料夾**，會用真的那一個。
- **視窗沒有回應，只有 Windows 和網頁版看得出來。** Linux 上只會看到畫面完全不動。
- **網頁遊戲由這台電腦提供檔案**，並送出正確的標頭。你的網站主機有沒有送對，要用 [stuckat90](https://github.com/jackychenlu/stuckat90) 檢查。
- 想錄下遊玩畫面，請看 [playtape](https://github.com/jackychenlu/playtape)。

## 試過什麼

這是第一版。下表都是 2026 年 12 月 23 日和 24 日由自動測試跑出來的，還沒有真人用自己的遊戲或其他方式試過。

| | |
|---|---|
| Linux 版 | 在沒有顯示卡的 Ubuntu 24.04 上跑過：一個小測試遊戲的 20 種情況（有好有壞）、LÖVE 11.5、Godot 4.8 |
| 用 Wine 跑 Windows 版 | 用測試遊戲在 Wine 9 上跑過。Godot 4.8 在這版 Wine 還沒畫圖就當掉，工具回答「無法判斷」，這是對的 |
| 在 Windows 上跑 Windows 版 | 用測試遊戲在 GitHub 的 Windows Server 2025 上跑過。那裡沒有顯示卡，OpenGL 只有 1.1，所以黑畫面會回答「無法判斷」，加上 `--control` 才有明確答案 |
| 網頁版 | 用小測試頁面在 GitHub 的 Linux 和 Windows 上、以真的 Chrome 跑過，包括 WebGL 2。還沒試過 Godot 或 Unity 匯出的網頁 |
| `--play` | 用測試遊戲在 Linux、Wine 和 Windows Server 2025 上跑過，用測試頁面在 Chrome 跑過，也在 Linux 上用 LÖVE 11.5 和 Godot 4.8 跑過，按鍵和點擊都有收到；按住不放只用測試遊戲試過。沒試過用 Raw Input 或 DirectInput 讀鍵盤的遊戲，也沒試過有人正在用的桌面 |
| Unity、Unreal、GLFW、SDL | 沒有啟動過，只用範例訊息確認認得出它們的錯誤 |
| 有顯示卡的電腦、一般家用版 Windows、macOS、ARM | 沒試過 |
| 報告頁的外觀 | 在 Chrome 打得開，還沒有人看過 |

## 測試

```sh
go test ./...
```

缺少某樣工具時，用到它的測試會略過。Godot 的測試要把 Godot 4 的路徑放在 `DEADONBOOT_GODOT`。沒有 Chrome 的話，先執行 `cd test/fakechrome && npm ci` 安裝替身，再設定 `DEADONBOOT_CHROME=$PWD/test/fakechrome/fakechrome.mjs`。替身不是瀏覽器，不能證明在 Chrome 上會動。

MIT 授權。
