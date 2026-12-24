package boot

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A computer that can draw, and one that cannot.
var (
	able   = Machine{System: "Linux", Graphics: "OpenGL 4.5", Capture: true}
	unable = Machine{System: "Linux", NoGL: true, Capture: true}
	wine   = Machine{System: "Linux", Graphics: "OpenGL 4.5", Capture: true, Wine: true}
)

func shots(kind ...string) (out []Shot) {
	for _, k := range kind {
		out = append(out, Shot{Img: image.NewRGBA(image.Rect(0, 0, 1, 1)), Blank: k == "black" || k == "grey", Dark: k == "black", Moved: k == "moved"})
	}
	return
}

func quit(code int, log string) Run { return Run{Exited: true, ExitCode: code, Log: log} }

func shown(log string, kind ...string) Run {
	return Run{Window: true, Shots: shots(kind...), Log: log, Took: time.Second}
}

func TestJudge(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "Art"), 0o755)
	os.WriteFile(filepath.Join(dir, "Art", "Hero.png"), nil, 0o644)
	linux := &Target{Kind: Linux, Dir: dir, Exe: filepath.Join(dir, "gumdrop")}
	windows := &Target{Kind: Windows, Dir: dir, Exe: filepath.Join(dir, "gumdrop.exe")}
	web := &Target{Kind: Web, Dir: dir, Exe: filepath.Join(dir, "index.html")}
	fine := []string{"moved", "moved", "moved"}

	for _, c := range []struct {
		name    string
		target  *Target
		machine Machine
		run     Run
		want    Verdict
		code    string // one finding that must be there
	}{
		{"runs", linux, able, shown("", fine...), Boots, ""},
		{"runs on a weak machine", linux, unable, shown("", fine...), Boots, ""},
		{"black", linux, able, shown("", "black", "black", "black"), Broken, "black-screen"},
		{"black without graphics", linux, unable, shown("", "black", "black", "black"), CannotTell, "no-graphics"},
		{"black in Wine", windows, wine, shown("", "black", "black", "black"), CannotTell, "only-wine"},
		{"black where pictures fail", linux, Machine{}, shown("", "black", "black", "black"), CannotTell, "no-capture"},
		{"grey", linux, able, shown("", "grey", "grey", "grey"), Broken, "flat-screen"},
		{"black while it loads", linux, able, shown("", "black", "black", "black", "moved", "moved", "moved"), Boots, ""},
		{"goes black", linux, able, shown("", "moved", "moved", "moved", "black", "black", "black"), Broken, "went-blank"},
		{"crash", linux, able, Run{Exited: true, ExitCode: -1, Signal: "SIGSEGV"}, Broken, "crash"},
		{"crash without graphics", linux, unable, Run{Exited: true, ExitCode: -1, Signal: "SIGSEGV"}, CannotTell, "no-graphics"},
		{"out of memory", linux, able, Run{Exited: true, ExitCode: -1, Signal: "SIGKILL"}, CannotTell, "killed"},
		{"Windows crash", windows, able, quit(0xC0000005, ""), Broken, "crash"},
		{"Windows processor", windows, able, quit(0xC000001D, ""), CannotTell, "other-processor"},
		{"no window", linux, able, Run{Took: time.Second}, Broken, "no-window"},
		{"error window", windows, unable, Run{Dialogs: []string{"Oh no"}}, Broken, "error-dialog"},
		{"error window about graphics", windows, able, Run{Dialogs: []string{"Failed to initialize graphics."}}, CannotTell, "no-graphics"},

		// Lines as the engines and libraries print them.
		{"Godot 3 and 4", linux, able, quit(1, "ERROR: Unable to create DisplayServer, all display drivers failed.\n"), CannotTell, "no-graphics"},
		{"Godot falls back", linux, able, shown("WARNING: Your video card drivers seem not to support the required Vulkan version, switching to OpenGL 3.", fine...), Boots, "fallback-used"},
		{"Godot without its pack", linux, unable, quit(1, "Error: Couldn't load project data at path \".\". Is the .pck file missing?\n"), Broken, "missing-companion"},
		{"Godot 4 file", linux, able, shown("ERROR: Resource file not found: res://art/tree.png (expected type: Texture2D)", fine...), Broken, "missing-file"},
		{"Godot 3 file", linux, able, shown("ERROR: Failed loading resource: res://art/tree.png. Make sure", fine...), Broken, "missing-file"},
		{"Godot script", linux, able, shown("SCRIPT ERROR: Invalid call.", fine...), Boots, "script-error"},
		{"Unity", linux, able, quit(1, "InitializeEngineGraphics failed\n"), CannotTell, "no-graphics"},
		{"Unity script", linux, able, shown("NullReferenceException: Object reference not set to an instance of an object", fine...), Boots, "script-error"},
		{"SDL", linux, able, quit(1, "Couldn't find matching GLX visual\n"), CannotTell, "no-graphics"},
		{"GLFW", linux, able, quit(1, "GLX: Failed to create context: GLXBadFBConfig\n"), CannotTell, "no-graphics"},
		{"Unreal", windows, able, Run{Dialogs: []string{"A D3D11-compatible GPU (Feature Level 11.0, Shader Model 5.0) is required to run the engine."}}, CannotTell, "no-graphics"},
		{"Vulkan", linux, able, quit(1, "vkCreateInstance: VK_ERROR_INCOMPATIBLE_DRIVER\n"), CannotTell, "no-graphics"},
		{"newer glibc", linux, able, quit(1, "./gumdrop: /lib/x86_64-linux-gnu/libc.so.6: version `GLIBC_2.99' not found (required by ./gumdrop)\n"), CannotTell, "old-system"},
		{"own library", linux, unable, quit(127, "./gumdrop: error while loading shared libraries: libjelly.so.1: cannot open shared object file: No such file or directory\n"), Broken, "missing-library"},
		{"system library", linux, able, quit(127, "./gumdrop: error while loading shared libraries: libasound.so.2: cannot open shared object file: No such file or directory\n"), CannotTell, "missing-system-library"},
		{"Wine library", windows, wine, quit(53, "0024:err:module:import_dll Library jelly.dll (which is needed by L\"Z:\\\\gumdrop.exe\") not found\n"), Broken, "missing-library"},
		{"Wine crash", windows, wine, quit(5, "wine: Unhandled page fault on read access to 0000000000000000 at address 00006FFFFF4B0608 (thread 0144), starting debugger...\n"), CannotTell, "only-wine"},
		{"capitals", linux, able, quit(1, "Could not open file art/hero.png. Does not exist.\n"), Broken, "wrong-capitals"},
		{"someone's desktop", windows, able, quit(1, "Cannot open file \"C:\\Users\\mochi\\Desktop\\hero.png\"\n"), Broken, "path-of-another-computer"},
		{"Rust", linux, able, quit(101, "thread 'main' (4711) panicked at src/main.rs:3:5:\nno sugar\n"), Broken, "script-error"},
		{"first start", linux, able, shown("Could not open settings.cfg, using defaults\nFailed to load save file: /home/x/save.dat.bak", fine...), Boots, ""},
		{"no sound card", linux, able, shown("ALSA lib conf.c:5208:(_snd_config_evaluate) function snd_func_card_inum returned error: No such file or directory", fine...), Boots, ""},
		{"stopped by an error", linux, able, shown("Error: main.lua:7: attempt to index local 'candy' (a nil value)", "still", "still", "still"), Broken, "stuck-after-error"},
		{"stopped by an error, later", linux, able, shown("Error: main.lua:7: no sugar", "black", "moved", "moved", "still", "still", "still"), Broken, "stuck-after-error"},

		{"web file", web, able, Run{Window: true, Shots: shots(fine...), Requests: []BadRequest{{URL: "http://127.0.0.1:1/sugar.js", Why: "404"}}}, Broken, "missing-file"},
		{"web capitals", web, able, Run{Window: true, Shots: shots(fine...), Requests: []BadRequest{{URL: "http://127.0.0.1:1/art/hero.png", Why: "404"}}}, Broken, "wrong-capitals"},
		{"other site", web, able, Run{Window: true, Shots: shots(fine...), Requests: []BadRequest{{URL: "https://example.com/a.js", Why: "x", External: true}}}, Boots, "external-request"},
		{"no WebGL here", web, unable, Run{Window: true, Shots: shots("black", "black", "black"), Log: "WebGL 2 is not supported"}, CannotTell, "no-graphics"},
		{"WebGL works here", web, able, Run{Window: true, Shots: shots("black", "black", "black"), Log: "WebGL 2 is not supported"}, Broken, "script-error"},
		{"no WebGPU here", web, able, Run{Window: true, Shots: shots("black", "black", "black"), Log: "WebGPU is not supported"}, CannotTell, "no-graphics"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, findings := Judge(c.target, c.machine, c.run, nil, false)
			if got != c.want {
				t.Errorf("verdict %q, want %q; findings %v", got, c.want, findings)
			}
			if c.code != "" && !has(findings, c.code) {
				t.Errorf("no %q in %v", c.code, findings)
			}
			if c.code == "" && (hasBlame(findings, Game) || hasBlame(findings, Warn) || hasBlame(findings, This)) {
				t.Errorf("complains about a good game: %v", findings)
			}
		})
	}
}

func TestStrictFailsOnWarnings(t *testing.T) {
	r := shown("SCRIPT ERROR: Invalid call.", "moved", "moved", "moved")
	if v, _ := Judge(&Target{Kind: Linux, Dir: t.TempDir()}, able, r, nil, true); v != Broken {
		t.Errorf("got %q", v)
	}
}

func TestControl(t *testing.T) {
	good := &Result{Target: &Target{Name: "good"}, Verdict: Boots}
	bad := &Result{Target: &Target{Name: "good"}, Verdict: CannotTell}
	black := []Finding{{Code: "black-screen", Blame: Symptom}}
	lost := []Finding{{Code: "missing-library", Blame: Game}}
	for _, c := range []struct {
		name     string
		before   Verdict
		findings []Finding
		control  *Result
		want     Verdict
	}{
		{"the known-good build starts", CannotTell, black, good, Broken},
		{"it fails as well", Broken, black, bad, CannotTell},
		{"a missing library stays missing", Broken, lost, bad, Broken},
	} {
		r := &Result{Verdict: c.before, Findings: c.findings, Control: c.control}
		r.applyControl()
		if r.Verdict != c.want {
			t.Errorf("%s: got %q, want %q", c.name, r.Verdict, c.want)
		}
	}
}

func TestLook(t *testing.T) {
	plain := func() *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 640, 400))
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
		return img
	}
	black := plain()
	if s := look(black, nil); !s.Blank || !s.Dark {
		t.Errorf("black: %+v", s)
	}
	noise := plain()
	for i := range noise.Pix {
		if i%4 != 3 {
			noise.Pix[i] = uint8(i * 7 % 9)
		}
	}
	if s := look(noise, nil); !s.Blank || !s.Dark {
		t.Error("faint noise hides a black screen")
	}
	text := plain()
	for x := range 60 {
		for y := range 4 {
			text.Pix[text.PixOffset(20+x, 20+y)] = 255
		}
	}
	if s := look(text, black); s.Blank || !s.Moved {
		t.Errorf("a short word counts as nothing: %+v", s)
	}
	if look(plain(), black).Moved {
		t.Error("two equal pictures differ")
	}
}

func TestThinKeepsFirstAndLast(t *testing.T) {
	s := shots(strings.Split(strings.Repeat("moved ", 49)+"moved", " ")...)
	thin(s, 6)
	n := 0
	for _, x := range s {
		if x.Img != nil {
			n++
		}
	}
	if n != 6 || s[0].Img == nil || s[49].Img == nil {
		t.Errorf("%d pictures left", n)
	}
}

// Looks every 0.4 seconds, with one step after the first half.
func TestJudgePlay(t *testing.T) {
	linux := &Target{Kind: Linux, Dir: t.TempDir(), Exe: "gumdrop"}
	still, moving, black := []string{"", "", "", ""}, []string{"moved", "moved", "moved", "moved"}, []string{"black", "black", "black", "black"}
	const script = "SCRIPT ERROR: Invalid call"
	for _, c := range []struct {
		name          string
		before, after []string
		log           string
		end           func(*Run)
		want          Verdict
		code, not     string
	}{
		{"starts to move", still, moving, "", nil, Boots, "", "no-reaction"},
		{"nothing happens", still, still, "", nil, Boots, "no-reaction", "still-picture"},
		{"a loading bar, then a menu that does nothing", append(append([]string{}, moving...), "", "", "", "", ""), still, "", nil, Boots, "no-reaction", ""},
		{"moved all the time", moving, moving, "", nil, Boots, "", "no-reaction"},
		{"only the menu moved", moving, still, "", nil, Boots, "", "no-reaction"},
		{"goes black", still, black, "", nil, Broken, "after-play", ""},
		{"black after a long wait", still, black, "", func(r *Run) {
			for i := range r.Shots[:4] {
				r.Shots = append([]Shot{{At: -time.Duration(i+1) * time.Hour}, {At: -time.Duration(i+1) * time.Hour}, {At: -time.Duration(i+1) * time.Hour}}, r.Shots...)
			}
		}, Broken, "after-play", ""},
		{"closes", still, still, "", func(r *Run) { r.Exited, r.PlayEnd = true, 0 }, Broken, "after-play", "no-reaction"},
		{"stops after an error", moving, still, script, nil, Broken, "after-play", ""},
		{"had stopped before", still, still, script, func(r *Run) { r.LogBefore = script }, Broken, "stuck-after-error", "after-play"},
		{"an early error, then a still level", moving, still, script + "\nlevel 1\n\n--- game.log ---\n" + script, func(r *Run) { r.LogBefore = script }, Boots, "script-error", "stuck-after-error"},
		{"one error early and one after", moving, still, script + "\n" + script, func(r *Run) { r.LogBefore = script }, Broken, "stuck-after-error", ""},
		{"goes on after an error", still, moving, script, nil, Boots, "script-error", "after-play"},
		{"could not press", still, still, "", func(r *Run) { r.PlayError = "another window is in front" }, CannotTell, "could-not-play", "no-reaction"},
		{"only waited", still, still, "", func(r *Run) { r.Played[0].Text = "wait 2s" }, Boots, "still-picture", "no-reaction"},
	} {
		r := shown(c.log, append(append([]string{}, c.before...), c.after...)...)
		for i := range r.Shots {
			r.Shots[i].At = time.Duration(i) * tick
		}
		at := time.Duration(len(c.before))*tick - tick/2
		r.Played, r.PlayEnd = []Played{{"enter", at}}, at+1
		if c.end != nil {
			c.end(&r)
		}
		v, f := Judge(linux, able, r, nil, false)
		if v != c.want || c.code != "" && !has(f, c.code) || c.not != "" && has(f, c.not) {
			t.Errorf("%s: %s %v", c.name, v, f)
		}
	}
}

func TestParseSteps(t *testing.T) {
	s, err := ParseSteps(" Enter, wait 2s,, click 25% 100%,CLICK, hold Right  1.5s , f12")
	if err != nil || len(s) != 6 {
		t.Fatal(s, err)
	}
	if s[0].key.dom != "Enter" || s[1].wait != 2*time.Second || s[2].x != 0.25 || s[2].y != 1 || s[3].x != 0.5 ||
		s[4].down != 1500*time.Millisecond || s[4].Text != "hold Right 1.5s" || s[5].key.scan != 0x58 {
		t.Errorf("%+v", s)
	}
	if k := keyboard["m"]; k.scan != 0x32 || k.vk != 'M' || k.code != "KeyM" {
		t.Errorf("%+v", k)
	}
	for _, bad := range []string{"", " , ", "entr", "click 50 70", "click 50%", "click 101% 0%", "click nan% 0%", "wait", "wait 2", "wait -1s", "hold right", "hold 2s right", "enter enter"} {
		if s, err := ParseSteps(bad); err == nil {
			t.Errorf("%q gives %+v", bad, s)
		}
	}
}

type fakeHand struct{ did []string }

func (h *fakeHand) press(k key, down bool) error {
	h.did = append(h.did, fmt.Sprint(k.dom, down))
	return nil
}
func (h *fakeHand) point(x, y float64) error { h.did = append(h.did, fmt.Sprint(x, y)); return nil }
func (h *fakeHand) button(down bool) error   { h.did = append(h.did, fmt.Sprint(down)); return nil }

// On Windows the keyboard is the real one, so nothing may stay pressed.
func TestPlayerLetsGo(t *testing.T) {
	h := &fakeHand{}
	steps, _ := ParseSteps("hold right 5m, enter")
	p := startPlaying(context.Background(), h, steps, time.Now())
	time.Sleep(50 * time.Millisecond)
	p.stop()
	if got := strings.Join(h.did, ","); got != "ArrowRighttrue,ArrowRightfalse" {
		t.Error(got)
	}
}
