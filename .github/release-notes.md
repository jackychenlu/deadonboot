You packaged your game. Does it start? deadonboot opens the build once, looks at the screen, and tells you: it boots, the build is broken, or this computer is the problem. This is the first release.

繁體中文說明在下面。

## Which file?

| Computer | File | Checks |
|---|---|---|
| Windows 10 or newer, 64-bit | `deadonboot-windows-x64.zip` | Windows and web builds |
| Linux, 64-bit Intel or AMD | `deadonboot-linux-x64.tar.gz` | Linux and web builds, Windows builds with Wine |
| Mac with Apple silicon, macOS 13 or newer | `deadonboot-macos-arm64.tar.gz` | Web builds only |
| Mac with an Intel processor, macOS 13 or newer | `deadonboot-macos-x64.tar.gz` | Web builds only |

Unpack it and run it in a terminal: `deadonboot path/to/build`. Web builds need Chrome, and Linux builds need Xvfb. The [README](https://github.com/jackychenlu/deadonboot#quick-start-) has the steps for each system.

## Good to know

- **It really runs the game.** Only check builds that you trust.
- The files are **not signed**, so Windows or macOS may warn before the first start. [What to do then](https://github.com/jackychenlu/deadonboot#-windows-or-macos-warns-about-the-download)
- Each file was started on its own system on GitHub's servers before this release was made, with small test pages and, on Windows and Linux, a small test game. Nobody has tried them with a real game yet.

---

遊戲打包好了，它開得起來嗎？deadonboot 會把成品打開一次，看看畫面，然後告訴你：開得起來、成品有問題，或是這台電腦跑不動。這是第一個 release。

下載適合你電腦的檔案（見上表），解壓縮後在終端機執行 `deadonboot --lang zh-TW 成品資料夾`。檢查網頁版需要 Chrome，檢查 Linux 版需要 Xvfb，Mac 上只能檢查網頁版。各系統的步驟在 [README](https://github.com/jackychenlu/deadonboot/blob/main/README.zh-TW.md#快速開始-)。

- **它會真的執行遊戲**，只檢查你信得過的成品。
- 檔案**沒有簽章**，Windows 或 macOS 第一次打開時可能會警告，[處理方式在這裡](https://github.com/jackychenlu/deadonboot/blob/main/README.zh-TW.md#-windows-或-macos-跳出警告)。
- 每個檔案都先在 GitHub 的伺服器上，用對應的系統檢查過小測試頁面，Windows 和 Linux 版還檢查過一個小測試遊戲。還沒有人用真正的遊戲試過。
