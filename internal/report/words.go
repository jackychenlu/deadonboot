package report

import "github.com/jackychenlu/deadonboot/internal/boot"

// Lang is the language of a report.
type Lang string

const (
	English Lang = "en"
	Chinese Lang = "zh-TW"
)

type words struct{ title, help string }

// say holds every sentence about a finding: what it is, and what to do.
var say = map[string]map[Lang]words{
	// what was seen
	"did-not-start":     {English: {"The game did not start", ""}, Chinese: {"遊戲沒有啟動", ""}},
	"crash":             {English: {"The game crashed", ""}, Chinese: {"遊戲當掉了", ""}},
	"ended-with-error":  {English: {"The game ended with an error", ""}, Chinese: {"遊戲因為錯誤結束了", ""}},
	"stuck-after-error": {English: {"The game reported an error, and its picture no longer moves", ""}, Chinese: {"遊戲回報錯誤，之後畫面就不動了", ""}},
	"closed-itself":     {English: {"The game closed by itself, without an error code", ""}, Chinese: {"遊戲自己關掉了，沒有錯誤代碼", ""}},
	"no-window":         {English: {"No window ever appeared", ""}, Chinese: {"一直沒有出現視窗", ""}},
	"black-screen":      {English: {"The screen is black", ""}, Chinese: {"畫面是黑的", ""}},
	"flat-screen":       {English: {"The screen shows a single colour", ""}, Chinese: {"畫面只有一種顏色", ""}},
	"error-dialog":      {English: {"The game showed an error window", ""}, Chinese: {"遊戲跳出錯誤視窗", ""}},
	"after-play":        {English: {"It started well. This came after the steps that were played", ""}, Chinese: {"啟動時正常，這是照著操作之後才發生的", ""}},
	"not-responding":    {English: {"The game stopped responding", ""}, Chinese: {"遊戲沒有回應", ""}},

	// the build is wrong
	"missing-library": {
		English: {"A library is missing from the build", "Put it next to the game. Players will not have it."},
		Chinese: {"打包時少了程式庫", "把它放在遊戲旁邊，玩家的電腦上不會有。"}},
	"missing-companion": {
		English: {"The game's data is not next to it", "Ship the program together with this file or folder, under this exact name."},
		Chinese: {"遊戲旁邊少了資料檔", "程式要和這個檔案或資料夾一起發佈，名稱要完全一樣。"}},
	"missing-file": {
		English: {"The game asks for a file that is not in the build", "Add it to the files your engine exports, or remove what asks for it."},
		Chinese: {"遊戲要讀的檔案不在成品裡", "把它加進引擎的匯出清單，或拿掉用到它的地方。"}},
	"wrong-capitals": {
		English: {"A file name differs only in capital letters", "Windows does not mind. Linux and most web hosts do. Make both names the same."},
		Chinese: {"檔名只差在大小寫", "Windows 不在意，Linux 和多數網站主機會找不到。把兩邊改成一樣。"}},
	"path-of-another-computer": {
		English: {"The game looks for a file in someone's personal folder", "Use a path that starts at the game's own folder."},
		Chinese: {"遊戲到某個人的個人資料夾找檔案", "改用從遊戲資料夾算起的路徑。"}},
	"not-executable": {
		English: {"The program may not be run", "Give it the execute permission: chmod +x. A zip made on Windows loses it."},
		Chinese: {"程式沒有執行權限", "用 chmod +x 加上執行權限。在 Windows 上壓的 zip 會遺失這個設定。"}},
	"wrong-bits": {
		English: {"A DLL is for another kind of processor", "Ship 64-bit DLLs with a 64-bit game, and 32-bit DLLs with a 32-bit game."},
		Chinese: {"有 DLL 的位元數不對", "64 位元的遊戲要配 64 位元的 DLL，32 位元也一樣。"}},
	"script-error": {
		English: {"The game's own code reported an error", ""},
		Chinese: {"遊戲自己的程式回報錯誤", ""}},
	"external-request": {
		English: {"A file from another site did not load", "This may be the network here. A game that needs the other site stops when that site does."},
		Chinese: {"別的網站上的檔案載不到", "也可能是這裡的網路問題。需要別的網站的遊戲，會跟著那個網站一起停擺。"}},

	// this computer is the reason
	"no-graphics": {
		English: {"This computer cannot draw what the game asks for", "Try a computer with a graphics card or a software driver (Mesa with llvmpipe and lavapipe), or pass --control with a build that is known to work."},
		Chinese: {"這台電腦畫不出遊戲要的畫面", "換一台有顯示卡或軟體繪圖驅動（Mesa 的 llvmpipe、lavapipe）的電腦，或用 --control 指定一個確定能跑的版本來對照。"}},
	"missing-system-library": {
		English: {"This computer lacks a system library", "Players normally have it. Install it here and check again."},
		Chinese: {"這台電腦少了系統程式庫", "玩家的電腦通常有。在這裡裝好再檢查一次。"}},
	"old-system": {
		English: {"This Linux is older than the one the game was built on", "Check on a newer system. To reach players with older ones, build on an older one."},
		Chinese: {"這台 Linux 比打包用的那台舊", "換新一點的系統檢查。想讓舊系統的玩家也能玩，就要在舊系統上打包。"}},
	"other-processor": {
		English: {"The game is made for another processor", "Check it on a computer of the kind it was built for."},
		Chinese: {"遊戲是給另一種處理器用的", "請在符合的電腦上檢查。"}},
	"killed": {
		English: {"Something else ended the game", "Usually the system does this when memory runs out."},
		Chinese: {"遊戲被外力結束", "通常是記憶體不足時系統做的。"}},
	"could-not-play": {
		English: {"It starts, but the steps could not be played here", "On Windows, leave the computer alone while it is checked."},
		Chinese: {"遊戲開得起來，但沒辦法在這裡照著操作", "在 Windows 上檢查時，請先不要動電腦。"}},
	"no-capture": {
		English: {"Pictures of the screen do not work here", "A test picture came back wrong. On Windows the desktop may be locked or absent."},
		Chinese: {"這裡截不到畫面", "測試圖案讀回來是錯的。Windows 上可能是桌面鎖住或沒有桌面。"}},
	"only-wine": {
		English: {"Wine is not Windows", "Nothing in the build explains the failure, so Wine may be the cause. Check on real Windows."},
		Chinese: {"Wine 不是真的 Windows", "成品裡找不到失敗的原因，有可能是 Wine 造成的。請到真的 Windows 上檢查。"}},
	"control-fails": {
		English: {"The build that is known to work fails here too", "So this computer, or the way it is set up, is the likely cause."},
		Chinese: {"確定能跑的版本在這裡也失敗", "所以比較可能是這台電腦或設定的問題。"}},

	// good to know
	"control-boots": {
		English: {"The build that is known to work starts here", "So this computer is able to, and this build is what changed."},
		Chinese: {"確定能跑的版本在這裡能啟動", "所以這台電腦沒問題，是這個版本變了。"}},
	"fallback-used": {
		English: {"Checked with simpler graphics only", "The normal way needs more than this computer has, so the normal way is still unchecked."},
		Chinese: {"只用比較簡單的繪圖方式檢查過", "平常的方式超出這台電腦的能力，所以還沒檢查到。"}},
	"went-blank": {
		English: {"There was a picture first, and then it went blank", ""},
		Chinese: {"一開始有畫面，後來變成空白", ""}},
	"still-picture": {
		English: {"The picture never moved", "Fine for a still menu. If something should move, the game may be stuck."},
		Chinese: {"畫面從頭到尾沒動", "如果是靜止的選單就沒問題；應該要動的話，遊戲可能卡住了。"}},
	"no-reaction": {
		English: {"Nothing on the screen changed after these steps", "The game may expect another key or place, may still have been busy, or does not react."},
		Chinese: {"照著操作之後，畫面完全沒變", "可能是按錯鍵或位置、遊戲還在忙，或是遊戲真的沒反應。"}},
	"software-drawing": {
		English: {"Drawn without a graphics card", "Speed and effects on a player's computer can differ."},
		Chinese: {"沒有用顯示卡繪圖", "玩家電腦上的速度和特效可能不同。"}},
	"used-wine": {
		English: {"Started with Wine, not on Windows", ""},
		Chinese: {"用 Wine 啟動，不是真的 Windows", ""}},
}

func phrase(l Lang, code string) words {
	if w, ok := say[code][l]; ok {
		return w
	}
	return words{code, ""}
}

var verdicts = map[boot.Verdict]map[Lang]string{
	boot.Boots:      {English: "The game boots.", Chinese: "遊戲開得起來。"},
	boot.Broken:     {English: "The build is broken.", Chinese: "這個成品有問題。"},
	boot.CannotTell: {English: "Cannot tell: this computer may be the reason.", Chinese: "無法判斷：可能是這台電腦的問題。"},
}

var labels = map[string]map[Lang]string{
	"seen":     {English: "What happened", Chinese: "發生了什麼"},
	"game":     {English: "Wrong with the build", Chinese: "成品的問題"},
	"machine":  {English: "Wrong with this computer", Chinese: "這台電腦的問題"},
	"warning":  {English: "Worth fixing", Chinese: "建議修正"},
	"note":     {English: "Good to know", Chinese: "補充"},
	"pictures": {English: "Pictures", Chinese: "畫面"},
	"log":      {English: "What the game printed", Chinese: "遊戲印出的訊息"},
	"nolog":    {English: "Nothing.", Chinese: "沒有任何訊息。"},
	"noshot":   {English: "There was no window to photograph.", Chinese: "沒有視窗可以拍。"},
	"window":   {English: "window after", Chinese: "視窗出現於"},
	"watched":  {English: "watched for", Chinese: "觀察了"},
	"unknown":  {English: "graphics not measured", Chinese: "沒有測到繪圖能力"},
	"control":  {English: "Known-good build", Chinese: "對照版本"},
	"report":   {English: "Report:", Chinese: "報告："},
	"blank":    {English: "blank", Chinese: "空白"},
	"web":      {English: "Web", Chinese: "網頁"},
	"linux":    {English: "Linux", Chinese: "Linux"},
	"windows":  {English: "Windows", Chinese: "Windows"},
	"played":   {English: "played", Chinese: "操作："},
	"after":    {English: "after", Chinese: "在這之後："},
	"seconds":  {English: "s", Chinese: "秒"},
}

func label(l Lang, key string) string { return labels[key][l] }
