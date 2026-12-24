package boot

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/png"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const pageW, pageH = 1280, 720

// FindChrome returns the browser for web games.
func FindChrome() (string, error) {
	if p := os.Getenv("DEADONBOOT_CHROME"); p != "" {
		return p, nil
	}
	for _, n := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome", "msedge"} {
		if p, err := exec.LookPath(n); err == nil {
			return p, nil
		}
	}
	var fixed []string
	switch runtime.GOOS {
	case "darwin":
		fixed = []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Chromium.app/Contents/MacOS/Chromium"}
	case "windows":
		for _, d := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
			fixed = append(fixed, filepath.Join(d, `Google\Chrome\Application\chrome.exe`))
		}
	}
	for _, p := range fixed {
		if exists(p) {
			return p, nil
		}
	}
	return "", &MachineError{"web games need Chrome or Chromium, and none was found. Install one, or set DEADONBOOT_CHROME to its path"}
}

// serve puts the build on a local address with the headers a good host sends.
// Whether the real host sends them is another question, and not ours.
func serve(dir string) (*http.Server, string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", err
	}
	// OpenRoot keeps a link inside the build from leading out of it.
	root, err := os.OpenRoot(dir)
	if err != nil {
		ln.Close()
		return nil, "", err
	}
	files := http.FileServerFS(root.FS())
	types := map[string]string{".wasm": "application/wasm", ".js": "text/javascript", ".mjs": "text/javascript", ".html": "text/html; charset=utf-8",
		".css": "text/css", ".json": "application/json", ".data": "application/octet-stream", ".pck": "application/octet-stream", ".svg": "image/svg+xml"}
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !sameCapitals(root.FS(), strings.Trim(path.Clean(r.URL.Path), "/")) {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Embedder-Policy", "credentialless")
		name := strings.ToLower(r.URL.Path)
		for ext, enc := range map[string]string{".br": "br", ".gz": "gzip"} {
			if strings.HasSuffix(name, ext) {
				h.Set("Content-Encoding", enc)
				name = strings.TrimSuffix(name, ext)
			}
		}
		ext := filepath.Ext(name)
		t := types[ext]
		if t == "" {
			t = mime.TypeByExtension(ext)
		}
		if t == "" && ext != "" {
			t = "application/octet-stream"
		}
		if t != "" {
			h.Set("Content-Type", t)
		}
		files.ServeHTTP(w, r)
	})}
	srv.RegisterOnShutdown(func() { root.Close() })
	go srv.Serve(ln)
	return srv, "http://" + ln.Addr().String() + "/", nil
}

// sameCapitals is strict where Windows and macOS are not, because most web
// hosts are strict too. It is true for a file that does not exist at all.
func sameCapitals(files fs.FS, name string) bool {
	if name == "" {
		return true
	}
	dir := "."
	for _, part := range strings.Split(name, "/") {
		entries, err := fs.ReadDir(files, dir)
		if err != nil {
			return true
		}
		other := false
		for _, e := range entries {
			if e.Name() == part {
				other = false
				break
			}
			other = other || strings.EqualFold(e.Name(), part)
		}
		if other {
			return false
		}
		dir = path.Join(dir, part)
	}
	return true
}

// page collects what a web game does.
type page struct {
	mu      sync.Mutex
	log     bytes.Buffer
	urls    map[string]string // request → address
	base    string
	run     *Run
	crashed bool
	asked   map[string]bool
	mouse   map[string]any // where the player points; only the player uses it
	conn    *conn
	session string
}

func runWeb(ctx context.Context, t *Target, home string, o Options) (m Machine, r Run, err error) {
	m = Machine{System: map[string]string{"linux": "Linux", "windows": "Windows", "darwin": "macOS"}[runtime.GOOS]}
	bin, err := FindChrome()
	if err != nil {
		return m, r, err
	}
	srv, base, err := serve(t.Dir)
	if err != nil {
		return m, r, err
	}
	defer srv.Shutdown(context.Background())
	chrome, endpoint, err := launchChrome(bin, filepath.Join(home, "chrome"))
	if err != nil {
		return m, r, err
	}
	defer chrome.stop()

	c, err := dial(ctx, endpoint)
	if err != nil {
		return m, r, &MachineError{"could not talk to Chrome: " + err.Error()}
	}
	defer c.close()
	var target struct{ TargetID string }
	var session struct{ SessionID string }
	if err = c.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"}, &target); err == nil {
		err = c.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &session)
	}
	if err != nil {
		return m, r, &MachineError{"Chrome did not open a page: " + err.Error()}
	}
	s := session.SessionID
	p := &page{urls: map[string]string{}, asked: map[string]bool{}, base: base, run: &r, conn: c, session: s}
	c.mu.Lock()
	c.onEvent = p.event
	c.mu.Unlock()
	for _, on := range []string{"Page.enable", "Runtime.enable", "Network.enable", "Log.enable", "Inspector.enable"} {
		if err := c.call(ctx, s, on, nil, nil); err != nil {
			return m, r, &MachineError{"Chrome refused to be watched: " + err.Error()}
		}
	}
	c.call(ctx, s, "Emulation.setDeviceMetricsOverride", map[string]any{"width": pageW, "height": pageH, "deviceScaleFactor": 1, "mobile": false}, nil)
	c.call(ctx, s, "Emulation.setFocusEmulationEnabled", map[string]any{"enabled": true}, nil)
	p.testPicture(ctx, &m)

	began := time.Now()
	address := base + url.PathEscape(filepath.Base(t.Exe))
	r.Command = []string{filepath.Base(t.Exe)}
	var nav struct{ ErrorText string }
	if err := c.call(ctx, s, "Page.navigate", map[string]any{"url": address}, &nav); err != nil || nav.ErrorText != "" {
		r.Failed = nav.ErrorText
		if err != nil {
			r.Failed = err.Error()
		}
		return m, r, nil
	}
	r.Window, r.WindowAt = true, time.Since(began)
	o.Say("window")
	var before *image.RGBA
	clock := time.NewTicker(tick)
	defer clock.Stop()
	var player *player
	defer func() { player.stop() }()
	slow := 0
	var drawn time.Duration // when the first picture came
watch:
	for {
		select {
		case <-ctx.Done():
			break watch
		case <-c.closed:
			p.mu.Lock()
			p.crashed = true
			p.mu.Unlock()
		case <-clock.C:
		}
		now := time.Since(began)
		player.update(&r)
		p.mu.Lock()
		crashed := p.crashed
		p.mu.Unlock()
		if crashed {
			r.Exited, r.ExitAt, r.Signal = true, now, "the page crashed"
			break
		}
		img, err := p.shoot(ctx)
		now = time.Since(began)
		if err != nil {
			// A page that is busy for seconds cannot be photographed.
			slow++
			r.Hung = slow >= 2
		} else {
			slow, r.Hung = 0, false
			shot := look(img, before)
			shot.At, shot.After = now, r.lastStep()
			before = img
			r.Shots = append(r.Shots, shot)
			if len(r.Shots)%(8*keepShots) == 0 {
				thin(r.Shots, 4*keepShots)
			}
			if drawn == 0 && !shot.Blank {
				drawn = now
			}
		}
		limit := o.Wait
		if drawn != 0 {
			limit = drawn + o.Watch
			busy := r.Shots[len(r.Shots)-1].Blank || slow > 0
			if busy {
				limit = max(limit, o.Wait)
			}
			limit = player.limit(limit, o, &r, busy)
		}
		if now >= limit {
			if player != nil || !r.ready(o) {
				break
			}
			o.Say("play")
			p.mu.Lock()
			r.LogBefore = p.log.String()
			p.mu.Unlock()
			player = startPlaying(ctx, p, o.Steps, began)
		}
	}
	player.stop()
	player.update(&r)
	r.Took = time.Since(began)
	thin(r.Shots, keepShots)
	c.mu.Lock()
	c.onEvent = nil
	c.mu.Unlock()
	p.mu.Lock()
	r.Log = p.log.String()
	p.mu.Unlock()
	return m, r, nil
}

// testScript draws with WebGL in an empty page and reads the result back: the
// proof that this browser can run such a game at all.
const testScript = `(() => {
  const c = document.createElement('canvas'); c.width = c.height = 8;
  const out = { version: 0, renderer: '', ok: false };
  const gl = c.getContext('webgl2') || c.getContext('webgl');
  if (!gl) return JSON.stringify(out);
  out.version = gl instanceof WebGL2RenderingContext ? 2 : 1;
  const x = gl.getExtension('WEBGL_debug_renderer_info');
  out.renderer = String(gl.getParameter(x ? x.UNMASKED_RENDERER_WEBGL : gl.RENDERER));
  gl.clearColor(0.2, 0.4, 0.8, 1); gl.clear(gl.COLOR_BUFFER_BIT);
  const px = new Uint8Array(4); gl.readPixels(4, 4, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, px);
  out.ok = Math.abs(px[0] - 51) < 3 && Math.abs(px[1] - 102) < 3 && Math.abs(px[2] - 204) < 3;
  return JSON.stringify(out);
})()`

func (p *page) testPicture(ctx context.Context, m *Machine) {
	var gl struct {
		Version  int
		Renderer string
		OK       bool
	}
	if s, err := p.eval(ctx, testScript); err == nil {
		json.Unmarshal([]byte(s), &gl)
	}
	m.NoGL = !gl.OK || gl.Version < 2
	m.Graphics = "no WebGL"
	if gl.Version > 0 {
		m.Graphics = fmt.Sprintf("WebGL %d, %s", gl.Version, gl.Renderer)
	}
	m.Software = softGL.MatchString(gl.Renderer)
	p.eval(ctx, `document.documentElement.style.background = '#3366cc'; ''`)
	if img, err := p.shoot(ctx); err == nil {
		c := img.RGBAAt(pageW/2, pageH/2)
		m.Capture = near(c.R>>3, 0x33>>3) && near(c.G>>3, 0x66>>3) && near(c.B>>3, 0xcc>>3)
	}
}

func (p *page) eval(ctx context.Context, js string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var out struct {
		Result           struct{ Value any }
		ExceptionDetails *struct{ Text string }
	}
	if err := p.conn.call(ctx, p.session, "Runtime.evaluate", map[string]any{"expression": js, "returnByValue": true}, &out); err != nil {
		return "", err
	}
	if out.ExceptionDetails != nil {
		return "", errors.New(out.ExceptionDetails.Text)
	}
	s, _ := out.Result.Value.(string)
	return s, nil
}

// biggestCanvas finds where the game draws. Around it a page often has a logo
// or a footer, which would hide a black screen.
const biggestCanvas = `(() => {
  let best = null, area = 0;
  for (const c of document.querySelectorAll('canvas')) {
    const r = c.getBoundingClientRect();
    const x = Math.max(0, r.left), y = Math.max(0, r.top);
    const w = Math.min(innerWidth, r.right) - x, h = Math.min(innerHeight, r.bottom) - y;
    if (w >= 64 && h >= 64 && w * h > area) { area = w * h; best = [x, y, w, h]; }
  }
  return JSON.stringify(best);
})()`

func (p *page) shoot(ctx context.Context) (*image.RGBA, error) {
	params := map[string]any{"format": "png"}
	if s, err := p.eval(ctx, biggestCanvas); err != nil {
		return nil, err
	} else {
		var r []float64
		if json.Unmarshal([]byte(s), &r); len(r) == 4 {
			params["clip"] = map[string]any{"x": r[0], "y": r[1], "width": r[2], "height": r[3], "scale": 1}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var out struct{ Data string }
	if err := p.conn.call(ctx, p.session, "Page.captureScreenshot", params, &out); err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(out.Data)
	if err != nil {
		return nil, err
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(img, img.Bounds(), image.Black, image.Point{}, draw.Src)
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Over)
	return img, nil
}

// press and its two neighbours send input the way Chrome's own tools do. The
// page counts it as a real player, so sound and full screen are allowed too.
func (p *page) press(k key, down bool) error {
	e := map[string]any{"type": "keyUp", "key": k.dom, "code": k.code, "windowsVirtualKeyCode": k.vk, "nativeVirtualKeyCode": k.vk}
	if down {
		e["type"] = "rawKeyDown"
		if k.text != "" {
			e["type"], e["text"] = "keyDown", k.text
		}
	}
	return p.input("Input.dispatchKeyEvent", e)
}

func (p *page) point(x, y float64) error {
	at := []float64{0, 0, pageW, pageH}
	if s, err := p.eval(context.Background(), biggestCanvas); err == nil {
		var r []float64
		if json.Unmarshal([]byte(s), &r); len(r) == 4 {
			at = r
		}
	}
	p.mouse = map[string]any{"x": at[0] + x*(at[2]-1), "y": at[1] + y*(at[3]-1)}
	return p.move("mouseMoved", 0)
}

func (p *page) button(down bool) error {
	if down {
		return p.move("mousePressed", 1)
	}
	return p.move("mouseReleased", 0)
}

func (p *page) move(kind string, buttons int) error {
	e := map[string]any{"type": kind, "x": p.mouse["x"], "y": p.mouse["y"], "buttons": buttons}
	if kind != "mouseMoved" {
		e["button"], e["clickCount"] = "left", 1
	}
	return p.input("Input.dispatchMouseEvent", e)
}

func (p *page) input(method string, params map[string]any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := p.conn.call(ctx, p.session, method, params, nil)
	// A page that is busy, has crashed or has moved on to another page does
	// not answer. The pictures tell which of these it was.
	var refused *refusal
	if errors.As(err, &refused) && !strings.Contains(refused.why, "navigated or closed") {
		return err
	}
	return nil
}

func (p *page) event(method string, raw json.RawMessage) {
	p.mu.Lock()
	defer p.mu.Unlock()
	line := func(s string) {
		if p.log.Len() < 1<<20 {
			p.log.WriteString(s + "\n")
		}
	}
	switch method {
	case "Inspector.targetCrashed":
		p.crashed = true
	case "Runtime.consoleAPICalled":
		var e struct {
			Type string
			Args []struct {
				Value       any
				Description string
			}
		}
		json.Unmarshal(raw, &e)
		var parts []string
		for _, a := range e.Args {
			if a.Value != nil {
				parts = append(parts, fmt.Sprint(a.Value))
			} else {
				parts = append(parts, a.Description)
			}
		}
		line(strings.Join(parts, " "))
	case "Runtime.exceptionThrown":
		var e struct {
			ExceptionDetails struct {
				Text      string
				Exception struct {
					Description string
					Value       any
				}
			}
		}
		json.Unmarshal(raw, &e)
		d := e.ExceptionDetails
		text := d.Exception.Description
		if text == "" {
			text = strings.TrimSpace(d.Text + " " + strings.TrimPrefix(fmt.Sprint(d.Exception.Value), "<nil>"))
		}
		line("[uncaught] " + text)
		if len(p.run.Errors) < 20 {
			p.run.Errors = append(p.run.Errors, text)
		}
	case "Log.entryAdded":
		var e struct {
			Entry struct{ Source, Level, Text string }
		}
		json.Unmarshal(raw, &e)
		if e.Entry.Source != "network" { // the requests themselves say more
			line("[browser] " + e.Entry.Text)
		}
	case "Page.javascriptDialogOpening":
		var e struct{ Message string }
		json.Unmarshal(raw, &e)
		line("[alert] " + e.Message)
		// The page stands still until someone answers.
		go p.conn.call(context.Background(), p.session, "Page.handleJavaScriptDialog", map[string]any{"accept": true}, nil)
	case "Network.requestWillBeSent":
		var e struct {
			RequestID string
			Request   struct{ URL string }
		}
		json.Unmarshal(raw, &e)
		p.urls[e.RequestID] = e.Request.URL
	case "Network.responseReceived":
		var e struct {
			Response struct {
				URL    string
				Status int
			}
		}
		json.Unmarshal(raw, &e)
		if e.Response.Status >= 400 {
			p.bad(e.Response.URL, fmt.Sprint(e.Response.Status))
		}
	case "Network.loadingFailed":
		var e struct {
			RequestID, ErrorText string
			Canceled             bool
		}
		json.Unmarshal(raw, &e)
		if u := p.urls[e.RequestID]; u != "" && !e.Canceled && e.ErrorText != "net::ERR_ABORTED" {
			p.bad(u, e.ErrorText)
		}
	}
}

func (p *page) bad(address, why string) {
	if strings.HasSuffix(address, "/favicon.ico") || p.asked[address] || strings.HasPrefix(address, "data:") || strings.HasPrefix(address, "blob:") {
		return
	}
	p.asked[address] = true
	p.run.Requests = append(p.run.Requests, BadRequest{URL: address, Why: why, External: !strings.HasPrefix(address, p.base)})
}

type browser struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func launchChrome(bin, profile string) (*browser, string, error) {
	args := []string{"--headless=new", "--remote-debugging-port=0", "--user-data-dir=" + profile,
		"--no-first-run", "--no-default-browser-check", "--disable-extensions", "--mute-audio",
		"--hide-scrollbars", "--force-color-profile=srgb", "--disable-background-timer-throttling",
		"--disable-renderer-backgrounding", "--disable-backgrounding-occluded-windows",
		"--disable-component-update", "--disable-background-networking",
		"--autoplay-policy=no-user-gesture-required",
		// Lets a computer without a graphics card draw WebGL by itself.
		"--enable-unsafe-swiftshader",
		fmt.Sprintf("--window-size=%d,%d", pageW, pageH)}
	// Chrome refuses to sandbox itself as root, which most containers run as.
	if os.Geteuid() == 0 || os.Getenv("DEADONBOOT_NO_SANDBOX") == "1" {
		args = append(args, "--no-sandbox")
	}
	b := &browser{cmd: exec.Command(bin, append(args, "about:blank")...), done: make(chan struct{})}
	stderr, err := b.cmd.StderrPipe()
	if err != nil {
		return nil, "", err
	}
	if err := b.cmd.Start(); err != nil {
		return nil, "", &MachineError{"could not start Chrome: " + err.Error()}
	}
	found := make(chan string, 1)
	var log bytes.Buffer
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			if _, u, ok := strings.Cut(sc.Text(), "DevTools listening on "); ok {
				found <- strings.TrimSpace(u)
				break
			}
			if log.Len() < 2000 {
				log.WriteString(sc.Text() + "\n")
			}
		}
		io.Copy(io.Discard, stderr)
		b.cmd.Wait()
		close(b.done)
	}()
	select {
	case u := <-found:
		return b, u, nil
	case <-b.done:
		return nil, "", &MachineError{"Chrome closed as soon as it started:\n" + log.String()}
	case <-time.After(30 * time.Second):
		b.stop()
		return nil, "", &MachineError{"Chrome did not answer in 30 seconds"}
	}
}

func (b *browser) stop() {
	b.cmd.Process.Kill()
	select {
	case <-b.done:
	case <-time.After(5 * time.Second):
	}
}
