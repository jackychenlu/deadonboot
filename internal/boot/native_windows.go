package boot

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	opengl32 = windows.NewLazySystemDLL("opengl32.dll")
	d3d11    = windows.NewLazySystemDLL("d3d11.dll")

	pEnumWindows      = user32.NewProc("EnumWindows")
	pEnumChildWindows = user32.NewProc("EnumChildWindows")
	pIsWindowVisible  = user32.NewProc("IsWindowVisible")
	pIsIconic         = user32.NewProc("IsIconic")
	pGetWindowText    = user32.NewProc("GetWindowTextW")
	pSendTimeout      = user32.NewProc("SendMessageTimeoutW")
	pGetClassName     = user32.NewProc("GetClassNameW")
	pGetWindowPid     = user32.NewProc("GetWindowThreadProcessId")
	pGetClientRect    = user32.NewProc("GetClientRect")
	pClientToScreen   = user32.NewProc("ClientToScreen")
	pSetWindowPos     = user32.NewProc("SetWindowPos")
	pSetForeground    = user32.NewProc("SetForegroundWindow")
	pGetDC            = user32.NewProc("GetDC")
	pReleaseDC        = user32.NewProc("ReleaseDC")
	pPrintWindow      = user32.NewProc("PrintWindow")
	pCreateWindow     = user32.NewProc("CreateWindowExW")
	pDestroyWindow    = user32.NewProc("DestroyWindow")
	pPeekMessage      = user32.NewProc("PeekMessageW")
	pDispatchMessage  = user32.NewProc("DispatchMessageW")
	pUpdateWindow     = user32.NewProc("UpdateWindow")
	pFillRect         = user32.NewProc("FillRect")
	pSetDpi           = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetForeground    = user32.NewProc("GetForegroundWindow")
	pWindowFromPoint  = user32.NewProc("WindowFromPoint")
	pGetCursorPos     = user32.NewProc("GetCursorPos")
	pSetCursorPos     = user32.NewProc("SetCursorPos")
	pSendInput        = user32.NewProc("SendInput")

	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pBitBlt             = gdi32.NewProc("BitBlt")
	pCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	pChoosePixelFormat  = gdi32.NewProc("ChoosePixelFormat")
	pSetPixelFormat     = gdi32.NewProc("SetPixelFormat")
	pGdiFlush           = gdi32.NewProc("GdiFlush")

	pwglCreateContext = opengl32.NewProc("wglCreateContext")
	pwglMakeCurrent   = opengl32.NewProc("wglMakeCurrent")
	pwglDeleteContext = opengl32.NewProc("wglDeleteContext")
	pglGetString      = opengl32.NewProc("glGetString")

	pD3D11CreateDevice = d3d11.NewProc("D3D11CreateDevice")
)

// wstage is the desktop of this Windows session. The game's processes live in
// a job, so that none outlives the check.
type wstage struct {
	job  windows.Handle
	home string
	top  windows.HWND

	mu   sync.Mutex
	game windows.HWND // the window that the steps are for
}

type rect struct{ Left, Top, Right, Bottom int32 }

func newStage(ctx context.Context, t *Target, home string) (stage, Machine, error) {
	m := Machine{System: "Windows"}
	if t.Kind != Windows {
		return nil, m, &MachineError{"this is a Linux build. Run deadonboot on Linux to check it"}
	}
	if pSetDpi.Find() == nil {
		pSetDpi.Call(^uintptr(3)) // per-monitor v2: sizes in real pixels
	}
	// The game inherits this. Without it, a missing DLL opens a window that
	// waits for a click for ever.
	windows.SetErrorMode(windows.SEM_FAILCRITICALERRORS | windows.SEM_NOGPFAULTERRORBOX)
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, m, err
	}
	s := &wstage{job: job, home: home}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	m.Capture = s.testWindow(&m)
	return s, m, nil
}

// testWindow shows a window of a known colour and reads it back from the
// screen, then asks the same window for OpenGL. A locked or absent desktop
// gives black pictures, which say nothing about the game.
func (s *wstage) testWindow(m *Machine) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := windows.UTF16PtrFromString("Static")
	const popup, visible, topmost, toolWindow = 0x80000000, 0x10000000, 0x8, 0x80
	hwnd, _, _ := pCreateWindow.Call(topmost|toolWindow, uintptr(unsafe.Pointer(class)), 0, popup|visible, 10, 10, 64, 64, 0, 0, 0, 0)
	if hwnd == 0 {
		return false
	}
	defer pDestroyWindow.Call(hwnd)
	pUpdateWindow.Call(hwnd)
	dc, _, _ := pGetDC.Call(hwnd)
	ok := false
	for i := 0; i < 20 && !ok; i++ {
		// The window repaints itself when its first messages arrive, so
		// answer those before every try.
		var msg [64]byte
		for range 50 {
			if got, _, _ := pPeekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1); got == 0 {
				break
			}
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
		brush, _, _ := pCreateSolidBrush.Call(0xCC6633) // 0x00BBGGRR
		r := rect{0, 0, 64, 64}
		pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), brush)
		pGdiFlush.Call()
		pDeleteObject.Call(brush)
		time.Sleep(50 * time.Millisecond)
		if img := grabScreen(windows.HWND(hwnd), false); img != nil {
			c := img.RGBAAt(32, 32)
			ok = c.R == 0x33 && c.G == 0x66 && c.B == 0xCC
		}
	}
	probeGL(dc, m)
	pReleaseDC.Call(hwnd, dc)
	return ok
}

type pixelFormat struct {
	Size, Version                                                                                                                              uint16
	Flags                                                                                                                                      uint32
	Type, Color, RedB, RedS, GreenB, GreenS, BlueB, BlueS, AlphaB, AlphaS, Accum, AccR, AccG, AccB, AccA, Depth, Stencil, Aux, Layer, Reserved byte
	LayerMask, VisibleMask, DamageMask                                                                                                         uint32
}

func probeGL(dc uintptr, m *Machine) {
	pf := pixelFormat{Version: 1, Flags: 0x4 | 0x20 | 0x1, Color: 32, Depth: 24}
	pf.Size = uint16(unsafe.Sizeof(pf))
	version, renderer := "", ""
	if opengl32.Load() == nil {
		n, _, _ := pChoosePixelFormat.Call(dc, uintptr(unsafe.Pointer(&pf)))
		if ok, _, _ := pSetPixelFormat.Call(dc, n, uintptr(unsafe.Pointer(&pf))); n != 0 && ok != 0 {
			if gl, _, _ := pwglCreateContext.Call(dc); gl != 0 {
				pwglMakeCurrent.Call(dc, gl)
				version, renderer = glString(0x1F02), glString(0x1F01)
				pwglMakeCurrent.Call(0, 0)
				pwglDeleteContext.Call(gl)
			}
		}
	}
	m.NoGL = version == "" || version[0] < '3' || version[0] > '9'
	m.Software = strings.Contains(renderer, "GDI Generic") || strings.Contains(renderer, "llvmpipe")
	m.NoD3D = true
	if pD3D11CreateDevice.Find() == nil {
		const hardware, sdk = 1, 7
		var level uint32
		hr, _, _ := pD3D11CreateDevice.Call(0, hardware, 0, 0, 0, 0, sdk, 0, uintptr(unsafe.Pointer(&level)), 0)
		m.NoD3D = int32(hr) < 0 || level < 0xa000
	}
	gl := "no OpenGL"
	if version != "" {
		v, _, _ := strings.Cut(version, " ")
		gl = fmt.Sprintf("OpenGL %s, %s", v, renderer)
	}
	d3d := "Direct3D 11"
	if m.NoD3D {
		d3d = "no Direct3D 11"
	}
	m.Graphics = gl + "; " + d3d
}

func glString(name uintptr) string {
	p, _, _ := pglGetString.Call(name)
	if p == 0 {
		return ""
	}
	return windows.BytePtrToString(*(**byte)(unsafe.Pointer(&p)))
}

func (s *wstage) command(t *Target, args []string) *exec.Cmd {
	cmd := exec.Command(t.Exe, args...)
	cmd.Dir = t.Dir
	// An empty settings folder, as a new player has. Engines that ask Windows
	// for the folder instead of reading this still see the real one.
	roaming, local := filepath.Join(s.home, "Roaming"), filepath.Join(s.home, "Local")
	os.MkdirAll(roaming, 0o755)
	os.MkdirAll(local, 0o755)
	cmd.Env = append(os.Environ(), "APPDATA="+roaming, "LOCALAPPDATA="+local, "SDL_AUDIODRIVER=dummy", "SDL_AUDIO_DRIVER=dummy", "ALSOFT_DRIVERS=null")
	return cmd
}

func (s *wstage) started(cmd *exec.Cmd) {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	windows.AssignProcessToJobObject(s.job, h)
}

func (s *wstage) pids() map[uint32]bool {
	var list struct {
		Assigned, Count uint32
		IDs             [512]uintptr
	}
	const basicProcessIDList = 3
	windows.QueryInformationJobObject(s.job, basicProcessIDList, uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil)
	out := map[uint32]bool{}
	for i := range min(int(list.Count), len(list.IDs)) {
		out[uint32(list.IDs[i])] = true
	}
	return out
}

func (s *wstage) alive() bool { return len(s.pids()) > 0 }

// One callback for the life of the program, since Windows never frees them.
var (
	collected []windows.HWND
	collect   = syscall.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		collected = append(collected, h)
		return 1
	})
)

func (s *wstage) look() (v view) {
	pids := s.pids()
	if len(pids) == 0 {
		return
	}
	collected = nil
	pEnumWindows.Call(collect, 0)
	all := collected
	var best windows.HWND
	area := 0
	for _, h := range all {
		var pid uint32
		pGetWindowPid.Call(uintptr(h), uintptr(unsafe.Pointer(&pid)))
		if vis, _, _ := pIsWindowVisible.Call(uintptr(h)); !pids[pid] || vis == 0 {
			continue
		}
		switch className(h) {
		case "#32770":
			v.dialogs = append(v.dialogs, dialogText(h))
			continue
		case "ConsoleWindowClass":
			continue
		}
		var r rect
		pGetClientRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
		if r.Right < 64 || r.Bottom < 64 {
			continue
		}
		if a := int(r.Right) * int(r.Bottom); a > area {
			area, best = a, h
		}
	}
	if best == 0 {
		return
	}
	// Most calls that touch a window wait for its program. One that no longer
	// answers would then stop this check as well, so ask first.
	const abortIfHung, millis = 0x2, 400
	var answer uintptr
	alive, _, _ := pSendTimeout.Call(uintptr(best), 0, 0, 0, abortIfHung, millis, uintptr(unsafe.Pointer(&answer)))
	v.hung = alive == 0
	if best != s.top && !v.hung {
		const noMove, noSize = 0x2, 0x1
		pSetWindowPos.Call(uintptr(best), ^uintptr(0), 0, 0, 0, 0, noMove|noSize) // above everything
		pSetForeground.Call(uintptr(best))
		s.top = best
	}
	s.mu.Lock()
	s.game = best
	s.mu.Unlock()
	v.img = grabScreen(best, false)
	if !v.hung && (v.img == nil || look(v.img, nil).Blank) {
		// Some windows show only when asked directly.
		if direct := grabScreen(best, true); direct != nil && !look(direct, nil).Blank {
			v.img = direct
		}
	}
	return
}

// These are the real keyboard and mouse of the person who is signed in. So
// nothing is pressed unless one of the game's own windows would get it.
var errInFront = errors.New("another window is in front of the game")

func (s *wstage) owns(h uintptr) bool {
	var pid uint32
	pGetWindowPid.Call(h, uintptr(unsafe.Pointer(&pid)))
	return h != 0 && s.pids()[pid]
}

func (s *wstage) current() uintptr {
	s.mu.Lock()
	defer s.mu.Unlock()
	return uintptr(s.game)
}

func (s *wstage) press(k key, down bool) error {
	const up, extended = 0x2, 0x1
	var flags uint32
	if k.extended {
		flags = extended
	}
	if !down {
		return sendKey(k, flags|up)
	}
	for i := 0; ; i++ {
		if front, _, _ := pGetForeground.Call(); s.owns(front) {
			break
		}
		if i == 10 {
			return errInFront
		}
		pSetForeground.Call(s.current())
		time.Sleep(50 * time.Millisecond)
	}
	return sendKey(k, flags)
}

// inputEvent is Windows' INPUT. Its inner part means one thing for a key and
// another for the mouse, so the fields have no names of their own.
type inputEvent struct {
	Kind uint32
	In   struct {
		A, B, C, D, E uint32
		Extra         uintptr
	}
}

func sendKey(k key, flags uint32) error {
	e := inputEvent{Kind: 1}
	e.In.A, e.In.B = uint32(k.vk)|uint32(k.scan)<<16, flags
	return send(e)
}

func sendMouse(flags uint32) error {
	var e inputEvent
	e.In.D = flags
	return send(e)
}

func send(e inputEvent) error {
	if n, _, err := pSendInput.Call(1, uintptr(unsafe.Pointer(&e)), unsafe.Sizeof(e)); n != 1 {
		return fmt.Errorf("Windows did not take the input: %w", err)
	}
	return nil
}

type point struct{ X, Y int32 }

func (s *wstage) point(x, y float64) error {
	h := s.current()
	var r rect
	var at point
	pGetClientRect.Call(h, uintptr(unsafe.Pointer(&r)))
	pClientToScreen.Call(h, uintptr(unsafe.Pointer(&at)))
	at.X += int32(x * float64(r.Right-1))
	at.Y += int32(y * float64(r.Bottom-1))
	if ok, _, err := pSetCursorPos.Call(uintptr(at.X), uintptr(at.Y)); ok == 0 {
		return fmt.Errorf("the mouse cannot be moved: %w", err)
	}
	// A game that asks for raw input sees only real movement.
	return sendMouse(0x1)
}

func (s *wstage) button(down bool) error {
	const leftDown, leftUp = 0x2, 0x4
	if !down {
		return sendMouse(leftUp)
	}
	var at point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&at)))
	place := []uintptr{uintptr(uint32(at.X)) | uintptr(uint32(at.Y))<<32} // both halves in one
	if unsafe.Sizeof(place[0]) == 4 {
		place = []uintptr{uintptr(at.X), uintptr(at.Y)}
	}
	if h, _, _ := pWindowFromPoint.Call(place...); !s.owns(h) {
		return errInFront
	}
	return sendMouse(leftDown)
}

func className(h windows.HWND) string {
	var b [128]uint16
	n, _, _ := pGetClassName.Call(uintptr(h), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return windows.UTF16ToString(b[:n])
}

func dialogText(h windows.HWND) string {
	var title [512]uint16
	pGetWindowText.Call(uintptr(h), uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	parts := []string{windows.UTF16ToString(title[:])}
	collected = nil
	pEnumChildWindows.Call(uintptr(h), collect, 0)
	for _, c := range collected {
		if !strings.EqualFold(className(c), "Static") {
			continue
		}
		var b [2048]uint16
		const wmGetText, abortIfHung = 0x0D, 0x2
		var n uintptr
		pSendTimeout.Call(uintptr(c), wmGetText, uintptr(len(b)), uintptr(unsafe.Pointer(&b[0])), abortIfHung, 500, uintptr(unsafe.Pointer(&n)))
		if t := strings.TrimSpace(windows.UTF16ToString(b[:])); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, ": ")
}

type bitmapInfo struct {
	Size                       uint32
	Width, Height              int32
	Planes, Bits               uint16
	Compression, SizeImage     uint32
	XPerMeter, YPerMeter       int32
	ClrUsed, ClrImportant, Pad uint32
}

func grabScreen(h windows.HWND, direct bool) *image.RGBA {
	var r rect
	var at struct{ X, Y int32 }
	pGetClientRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
	pClientToScreen.Call(uintptr(h), uintptr(unsafe.Pointer(&at)))
	w, ht := int(r.Right), int(r.Bottom)
	if min, _, _ := pIsIconic.Call(uintptr(h)); w <= 0 || ht <= 0 || min != 0 {
		return nil
	}
	screen, _, _ := pGetDC.Call(0)
	if screen == 0 {
		return nil
	}
	defer pReleaseDC.Call(0, screen)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	defer pDeleteDC.Call(mem)
	bi := bitmapInfo{Size: 40, Width: int32(w), Height: -int32(ht), Planes: 1, Bits: 32}
	var bits unsafe.Pointer
	bmp, _, _ := pCreateDIBSection.Call(screen, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil
	}
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(mem, bmp)
	defer pSelectObject.Call(mem, old)
	var ok uintptr
	if direct {
		const clientOnly, fullContent = 1, 2
		ok, _, _ = pPrintWindow.Call(uintptr(h), mem, clientOnly|fullContent)
	} else {
		const srcCopy = 0x00CC0020
		ok, _, _ = pBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(ht), screen, uintptr(at.X), uintptr(at.Y), srcCopy)
	}
	if ok == 0 {
		return nil
	}
	pGdiFlush.Call()
	src := unsafe.Slice((*byte)(bits), w*ht*4)
	img := image.NewRGBA(image.Rect(0, 0, w, ht))
	for i := 0; i < len(src); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = src[i+2], src[i+1], src[i], 255
	}
	return img
}

func (s *wstage) stop() { windows.TerminateJobObject(s.job, 1) }

func (s *wstage) close() {
	s.stop()
	windows.CloseHandle(s.job)
}

func exitOf(p *os.ProcessState) (int, string) { return p.ExitCode(), "" }
