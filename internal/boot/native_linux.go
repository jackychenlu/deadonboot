package boot

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
	"golang.org/x/sys/unix"
)

const screenW, screenH = 1920, 1080

// xstage is a hidden X display. The game never touches the real desktop.
type xstage struct {
	xvfb    *exec.Cmd
	display string
	x       *xgb.Conn
	root    xproto.Window
	focused xproto.Window
	home    string
	wine    string
	env     []string
	pid     int

	mu sync.Mutex
	at image.Rectangle // the game's window, for the mouse
}

func newStage(ctx context.Context, t *Target, home string) (stage, Machine, error) {
	m := Machine{System: "Linux"}
	s := &xstage{home: home}
	if t.Kind == Windows {
		var err error
		if s.wine, err = exec.LookPath("wine"); err != nil {
			return nil, m, &MachineError{"this is a Windows build. Run deadonboot on Windows, or install Wine to try it here"}
		}
		m.Wine = true
	}
	if err := s.startDisplay(); err != nil {
		s.close()
		return nil, m, err
	}
	m.Capture = s.testPicture()
	s.env = s.gameEnv()
	s.probeGL(ctx, &m)
	if m.Wine {
		// The first start of Wine builds a whole Windows folder. That must not
		// count as the game being slow.
		if err := s.bootWine(ctx); err != nil {
			s.close()
			return nil, m, err
		}
	}
	return s, m, nil
}

func (s *xstage) startDisplay() error {
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer r.Close()
	cmd := exec.Command("Xvfb", "-displayfd", "3", "-screen", "0", fmt.Sprintf("%dx%dx24", screenW, screenH), "-nolisten", "tcp", "-noreset", "+extension", "GLX")
	cmd.ExtraFiles = []*os.File{w}
	// Its own group, so that Ctrl-C reaches deadonboot first.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = cmd.Start()
	w.Close()
	if err != nil {
		return &MachineError{"desktop games need Xvfb, a hidden screen, and it did not start. On Debian and Ubuntu: apt install xvfb"}
	}
	s.xvfb = cmd
	r.SetReadDeadline(time.Now().Add(20 * time.Second))
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		return &MachineError{"Xvfb started and gave no display"}
	}
	s.display = ":" + strings.TrimSpace(line)
	xgb.Logger.SetOutput(io.Discard) // it reports a normal end as an error
	if s.x, err = xgb.NewConnDisplay(s.display); err != nil {
		return &MachineError{"could not connect to the hidden screen: " + err.Error()}
	}
	s.root = xproto.Setup(s.x).DefaultScreen(s.x).Root
	return nil
}

// testPicture shows a window of a known colour and reads it back. If that
// fails, a black picture says nothing about the game.
func (s *xstage) testPicture() bool {
	win, err := xproto.NewWindowId(s.x)
	if err != nil {
		return false
	}
	screen := xproto.Setup(s.x).DefaultScreen(s.x)
	xproto.CreateWindow(s.x, screen.RootDepth, win, s.root, 10, 10, 64, 64, 0, xproto.WindowClassInputOutput, screen.RootVisual,
		xproto.CwBackPixel|xproto.CwOverrideRedirect, []uint32{0x3366CC, 1})
	xproto.MapWindow(s.x, win)
	xproto.ClearArea(s.x, false, win, 0, 0, 0, 0)
	img := s.grab(10, 10, 64, 64)
	xproto.DestroyWindow(s.x, win)
	if img == nil {
		return false
	}
	c := img.RGBAAt(32, 32)
	return c.R == 0x33 && c.G == 0x66 && c.B == 0xCC
}

var (
	glRenderer = regexp.MustCompile(`OpenGL renderer string: (.*)`)
	glVersion  = regexp.MustCompile(`OpenGL (?:core profile )?version string: ((\d+)\.\d+)`)
)

func (s *xstage) probeGL(ctx context.Context, m *Machine) {
	bin, err := exec.LookPath("glxinfo")
	if err != nil {
		return // not measured, and the report says so
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-B")
	cmd.Env = s.env
	out, _ := cmd.CombinedOutput()
	r, v := glRenderer.FindSubmatch(out), glVersion.FindSubmatch(out)
	if r == nil || v == nil {
		m.NoGL = true
		return
	}
	m.Graphics = fmt.Sprintf("OpenGL %s, %s", v[1], r[1])
	major, _ := strconv.Atoi(string(v[2]))
	m.NoGL = major < 3
	m.Software = softGL.Match(r[1])
}

// gameEnv gives the game an empty home folder, as a new player has, and only
// the hidden screen. Sound goes nowhere, because servers have no sound card.
func (s *xstage) gameEnv() []string {
	var env []string
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		if k == "DISPLAY" || k == "HOME" || k == "WAYLAND_DISPLAY" || k == "XAUTHORITY" || strings.HasPrefix(k, "XDG_") || strings.HasPrefix(k, "WINE") {
			continue
		}
		env = append(env, e)
	}
	return append(env, "DISPLAY="+s.display, "HOME="+s.home, "SDL_AUDIODRIVER=dummy", "SDL_AUDIO_DRIVER=dummy", "ALSOFT_DRIVERS=null")
}

func (s *xstage) bootWine(ctx context.Context) error {
	// Wine 9 on Ubuntu 24.04 aborts when TMPDIR is set.
	s.env = slices.DeleteFunc(s.env, func(e string) bool { return strings.HasPrefix(e, "TMPDIR=") })
	s.env = append(s.env, "WINEPREFIX="+filepath.Join(s.home, "wine"), "WINEDEBUG=fixme-all",
		// No crash window, and no question about installing Mono or Gecko.
		"WINEDLLOVERRIDES=winedbg.exe=d;mscoree=;mshtml=")
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.wine, "wineboot", "--init")
	cmd.Env = s.env
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil && ctx.Err() != nil {
		return &MachineError{"Wine did not finish setting itself up"}
	}
	if !exists(filepath.Join(s.home, "wine", "drive_c", "windows")) {
		return &MachineError{"Wine could not set itself up"}
	}
	return nil
}

func (s *xstage) command(t *Target, args []string) *exec.Cmd {
	bin := t.Exe
	if s.wine != "" {
		bin, args = s.wine, append([]string{t.Exe}, args...)
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = t.Dir
	cmd.Env = s.env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	return cmd
}

func (s *xstage) started(cmd *exec.Cmd) { s.pid = cmd.Process.Pid }

// alive looks at the game's process group. Wine keeps servers of its own
// there, so for Wine only windows count.
func (s *xstage) alive() bool { return s.wine == "" && syscall.Kill(-s.pid, 0) == nil }

func (s *xstage) look() (v view) {
	tree, err := xproto.QueryTree(s.x, s.root).Reply()
	if err != nil {
		return
	}
	var best image.Rectangle
	var win xproto.Window
	for _, w := range tree.Children {
		a, err := xproto.GetWindowAttributes(s.x, w).Reply()
		if err != nil || a.MapState != xproto.MapStateViewable || a.Class != xproto.WindowClassInputOutput {
			continue
		}
		g, err := xproto.GetGeometry(s.x, xproto.Drawable(w)).Reply()
		if err != nil {
			continue
		}
		r := image.Rect(int(g.X), int(g.Y), int(g.X)+int(g.Width), int(g.Y)+int(g.Height)).Intersect(image.Rect(0, 0, screenW, screenH))
		if r.Dx() < 64 || r.Dy() < 64 {
			continue
		}
		if r.Dx()*r.Dy() >= best.Dx()*best.Dy() {
			best, win = r, w
		}
	}
	if win == 0 {
		return
	}
	if win != s.focused {
		// There is no window manager to do this, and some games wait for it.
		xproto.SetInputFocus(s.x, xproto.InputFocusPointerRoot, win, xproto.TimeCurrentTime)
		xproto.ConfigureWindow(s.x, win, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
		s.focused = win
	}
	s.mu.Lock()
	s.at = best
	s.mu.Unlock()
	v.img = s.grab(best.Min.X, best.Min.Y, best.Dx(), best.Dy())
	return
}

// press uses XTEST, so that the game cannot tell it from a real keyboard.
func (s *xstage) press(k key, down bool) error {
	first := xproto.Setup(s.x).MinKeycode
	n := xproto.Setup(s.x).MaxKeycode - first + 1
	m, err := xproto.GetKeyboardMapping(s.x, first, byte(n)).Reply()
	if err != nil {
		return err
	}
	for i := 0; i < len(m.Keysyms); i += int(m.KeysymsPerKeycode) {
		if uint32(m.Keysyms[i]) == k.sym {
			return s.fake(map[bool]byte{true: xproto.KeyPress, false: xproto.KeyRelease}[down], byte(first)+byte(i/int(m.KeysymsPerKeycode)), 0, 0)
		}
	}
	return errors.New("the hidden screen has no such key")
}

func (s *xstage) point(x, y float64) error {
	s.mu.Lock()
	at := s.at
	s.mu.Unlock()
	return s.fake(xproto.MotionNotify, 0, at.Min.X+int(x*float64(at.Dx()-1)), at.Min.Y+int(y*float64(at.Dy()-1)))
}

func (s *xstage) button(down bool) error {
	return s.fake(map[bool]byte{true: xproto.ButtonPress, false: xproto.ButtonRelease}[down], 1, 0, 0)
}

func (s *xstage) fake(kind, detail byte, x, y int) error {
	if err := xtest.Init(s.x); err != nil {
		return errors.New("the hidden screen cannot press keys: " + err.Error())
	}
	return xtest.FakeInputChecked(s.x, kind, detail, xproto.TimeCurrentTime, s.root, int16(x), int16(y), 0).Check()
}

func (s *xstage) grab(x, y, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	const band = 256 // one answer of the X server has a size limit
	for top := 0; top < h; top += band {
		n := min(band, h-top)
		rep, err := xproto.GetImage(s.x, xproto.ImageFormatZPixmap, xproto.Drawable(s.root), int16(x), int16(y+top), uint16(w), uint16(n), 0xFFFFFFFF).Reply()
		if err != nil || len(rep.Data) < w*n*4 {
			return nil
		}
		dst := img.Pix[top*img.Stride:]
		for i := 0; i < w*n*4; i += 4 {
			dst[i], dst[i+1], dst[i+2], dst[i+3] = rep.Data[i+2], rep.Data[i+1], rep.Data[i], 255
		}
	}
	return img
}

func (s *xstage) stop() {
	if s.pid == 0 {
		return
	}
	syscall.Kill(-s.pid, syscall.SIGTERM)
	for range 20 {
		if syscall.Kill(-s.pid, 0) != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	syscall.Kill(-s.pid, syscall.SIGKILL)
	s.pid = 0
}

func (s *xstage) close() {
	s.stop()
	if s.wine != "" && s.env != nil {
		// Ends the background programs of this Wine folder, and only those.
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		cmd := exec.CommandContext(ctx, "wineserver", "-k")
		if _, err := exec.LookPath("wineserver"); err != nil {
			cmd = exec.CommandContext(ctx, s.wine, "wineboot", "--kill")
		}
		cmd.Env = s.env
		cmd.Run()
		cancel()
	}
	if s.x != nil {
		s.x.Close()
	}
	if s.xvfb != nil {
		s.xvfb.Process.Signal(syscall.SIGTERM)
		s.xvfb.Wait()
	}
}

func exitOf(p *os.ProcessState) (int, string) {
	ws, ok := p.Sys().(syscall.WaitStatus)
	if ok && ws.Signaled() {
		return -1, unix.SignalName(ws.Signal())
	}
	return p.ExitCode(), ""
}
