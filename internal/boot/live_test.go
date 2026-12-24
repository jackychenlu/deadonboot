package boot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// These tests start real programs. Each needs something installed and is
// skipped without it, unless DEADONBOOT_ALL=1 asks for every one of them.
func need(t *testing.T, ok bool, what string) {
	t.Helper()
	if ok {
		return
	}
	if os.Getenv("DEADONBOOT_ALL") == "1" {
		t.Fatalf("needs %s", what)
	}
	t.Skipf("needs %s", what)
}

func found(bin string) bool { _, err := exec.LookPath(bin); return err == nil }

var quick = Options{Watch: 3 * time.Second, Wait: 8 * time.Second}

// gumdrop builds the test game into a folder, with one fault.
func gumdrop(t *testing.T, system, fault string) string {
	t.Helper()
	dir := t.TempDir()
	name := "Gumdrop"
	if system == "windows" {
		name += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", filepath.Join(dir, name), "../testgame")
	cmd.Env = append(os.Environ(), "GOOS="+system, "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	put(t, filepath.Join(dir, "fault.txt"), fault)
	return dir
}

func put(t *testing.T, path, text string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, path string, o Options) *Result {
	t.Helper()
	r, err := Check(context.Background(), path, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s on %s: %s %v", path, r.Machine.Graphics, r.Verdict, r.Findings)
	return r
}

func expect(t *testing.T, r *Result, want Verdict, code string) {
	t.Helper()
	if r.Verdict != want || code != "" && !has(r.Findings, code) {
		t.Errorf("got %s with %v, want %s with %q\n%s", r.Verdict, r.Findings, want, code, r.Run.Log)
	}
}

func TestDesktop(t *testing.T) {
	need(t, runtime.GOOS == "windows" || runtime.GOOS == "linux" && found("Xvfb"), "Windows, or Linux with Xvfb")
	for _, c := range []struct {
		fault string
		want  Verdict
		code  string
		// vague failures explain nothing, so a computer without graphics
		// cannot be sure about them
		vague bool
	}{
		{"ok", Boots, "", false},
		{"still", Boots, "still-picture", false},
		{"tiny-text", Boots, "", false},
		{"slow", Boots, "", false},
		{"launcher", Boots, "", false},
		{"no-settings-yet", Boots, "", false},
		{"black", Broken, "black-screen", true},
		{"flat", Broken, "flat-screen", true},
		{"blank-later", Broken, "went-blank", true},
		{"quit", Broken, "closed-itself", true},
		{"error-code", Broken, "ended-with-error", true},
		{"no-window", Broken, "no-window", true},
		{"crash", Broken, "script-error", false},
		{"missing-file", Broken, "missing-file", false},
		{"missing-file-goes-on", Broken, "missing-file", false},
		{"someone-else", Broken, "path-of-another-computer", false},
		{"no-graphics", CannotTell, "no-graphics", false},
	} {
		t.Run(c.fault, func(t *testing.T) {
			if runtime.GOOS == "linux" { // on Windows all would share one desktop
				t.Parallel()
			}
			r := check(t, gumdrop(t, runtime.GOOS, c.fault), quick)
			if !r.Machine.Capture {
				t.Error("the test picture did not come back")
			}
			if c.vague && (r.Machine.NoGL || r.Machine.NoD3D) {
				c.want = CannotTell
			}
			expect(t, r, c.want, c.code)
		})
	}
}

func steps(t *testing.T, list string) []Step {
	t.Helper()
	s, err := ParseSteps(list)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The game waits at its menu until someone presses Enter or the button.
func TestPlay(t *testing.T) {
	need(t, runtime.GOOS == "windows" || runtime.GOOS == "linux" && found("Xvfb"), "Windows, or Linux with Xvfb")
	for _, c := range []struct {
		fault, play string
		want        Verdict
		code        string
		log         string
		vague       bool
	}{
		{"start", "enter", Boots, "", "the candy opens", false},
		{"start", "click 50% 75%", Boots, "", "the candy opens", false},
		{"start", "click 5% 5%", Boots, "no-reaction", "", false},
		{"start", "x", Boots, "no-reaction", "", false},
		{"walk", "hold right 1s, wait 1s", Boots, "", "walked", false},
		{"start-crash", "enter", Broken, "after-play", "the candy opens", false},
		{"start-black", "click 50% 75%", Broken, "after-play", "the candy opens", true},
		{"start-quit", "wait 1s, enter", Broken, "after-play", "the candy opens", true},
		{"black", "enter", Broken, "black-screen", "", true},
	} {
		t.Run(c.fault+" "+c.play, func(t *testing.T) {
			if runtime.GOOS == "linux" {
				t.Parallel()
			}
			o := quick
			o.Steps = steps(t, c.play)
			r := check(t, gumdrop(t, runtime.GOOS, c.fault), o)
			if c.vague && (r.Machine.NoGL || r.Machine.NoD3D) {
				c.want = CannotTell
			}
			expect(t, r, c.want, c.code)
			if !strings.Contains(r.Run.Log, c.log) {
				t.Errorf("the steps did not arrive: %q", r.Run.Log)
			}
			if c.code != "no-reaction" && has(r.Findings, "no-reaction") {
				t.Error("says that nothing changed")
			}
			if played := len(r.Run.Played) > 0; played != (c.fault != "black") {
				t.Errorf("played %v", r.Run.Played)
			}
			if c.fault == "walk" {
				_, after, _ := strings.Cut(r.Run.Log, "walked ")
				var n int
				fmt.Sscan(after, &n)
				if n < 80 { // a tap gives about 30
					t.Errorf("the key was held for %d steps only", n)
				}
			}
		})
	}
}

func TestDesktopSystemOnly(t *testing.T) {
	need(t, runtime.GOOS == "windows" || runtime.GOOS == "linux" && found("Xvfb"), "Windows, or Linux with Xvfb")
	if runtime.GOOS == "windows" {
		expect(t, check(t, gumdrop(t, "windows", "dialog"), quick), Broken, "error-dialog")
		r := check(t, gumdrop(t, "windows", "freeze"), Options{Watch: 7 * time.Second, Wait: 12 * time.Second})
		if !has(r.Findings, "not-responding") {
			t.Errorf("a frozen window was not noticed: %v", r.Findings)
		}
		return
	}
	expect(t, check(t, gumdrop(t, "linux", "killed"), quick), CannotTell, "killed")
	dir := gumdrop(t, "linux", "wrong-capitals")
	put(t, filepath.Join(dir, "Art", "Hero.png"), "")
	expect(t, check(t, dir, quick), Broken, "wrong-capitals")
	dir = gumdrop(t, "linux", "ok")
	os.Chmod(filepath.Join(dir, "Gumdrop"), 0o644)
	expect(t, check(t, dir, quick), Broken, "not-executable")
}

func TestControlBuild(t *testing.T) {
	need(t, runtime.GOOS == "windows" || runtime.GOOS == "linux" && found("Xvfb"), "Windows, or Linux with Xvfb")
	o := quick
	o.Control = gumdrop(t, runtime.GOOS, "ok")
	expect(t, check(t, gumdrop(t, runtime.GOOS, "black"), o), Broken, "control-boots")
	o.Control = gumdrop(t, runtime.GOOS, "black")
	expect(t, check(t, gumdrop(t, runtime.GOOS, "quit"), o), CannotTell, "control-fails")
}

// A program that is linked to a library, which then goes missing.
func TestMissingLibrary(t *testing.T) {
	need(t, runtime.GOOS == "windows" || runtime.GOOS == "linux" && found("Xvfb"), "Windows, or Linux with Xvfb")
	need(t, found("gcc"), "gcc")
	dir := t.TempDir()
	put(t, filepath.Join(dir, "jelly.c"), "int jelly(void) { return 7; }\n")
	put(t, filepath.Join(dir, "gum.c"), "int jelly(void); int main(void) { return jelly(); }\n")
	lib := "libjelly.so"
	link := []string{"-o", "gumdrop", "gum.c", "-L.", "-ljelly", "-Wl,-rpath,$ORIGIN"}
	if runtime.GOOS == "windows" {
		lib = "jelly.dll"
		link = []string{"-o", "gumdrop.exe", "gum.c", "-L.", "-ljelly"}
	}
	for _, args := range [][]string{{"-shared", "-fPIC", "-o", lib, "jelly.c"}, link} {
		cmd := exec.Command("gcc", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	tg, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f := tg.Inspect(); has(f, "missing-library") {
		t.Errorf("complains although the library is there: %v", f)
	}
	os.Remove(filepath.Join(dir, lib))
	expect(t, check(t, dir, quick), Broken, "missing-library")
}

// started checks a game of a real engine. One that waits at its menu is
// started with a key, and then once more with a click.
func started(t *testing.T, o *Options, mode string, run func() *Result, want Verdict, code string) {
	t.Helper()
	plays := []string{""}
	if strings.HasPrefix(mode, "start") {
		plays = []string{"enter", "click 50% 75%"}
	}
	for _, p := range plays {
		if p != "" {
			o.Steps = steps(t, p)
		}
		r := run()
		expect(t, r, want, code)
		if p != "" && (has(r.Findings, "no-reaction") || !strings.Contains(r.Run.Log, "the candy opens") && r.Verdict == Boots) {
			t.Errorf("%s did not arrive: %v\n%s", p, r.Findings, r.Run.Log)
		}
	}
}

func TestLove(t *testing.T) {
	need(t, found("love") && found("Xvfb") && runtime.GOOS == "linux", "LÖVE and Xvfb")
	love, _ := exec.LookPath("love")
	source, _ := filepath.Abs("../../testdata/love")
	for mode, c := range map[string]struct {
		want Verdict
		code string
	}{"ok": {Boots, ""}, "black": {Broken, "black-screen"}, "missing-file": {Broken, "missing-file"}, "script-error": {Broken, "stuck-after-error"},
		"start": {Boots, ""}, "start-black": {Broken, "after-play"}, "start-crash": {Broken, "after-play"}} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			sh := filepath.Join(t.TempDir(), "gumdrop.sh")
			put(t, sh, "#!/bin/sh\nexec '"+love+"' '"+source+"' "+mode+"\n")
			os.Chmod(sh, 0o755)
			o := quick
			started(t, &o, mode, func() *Result { return check(t, sh, o) }, c.want, c.code)
		})
	}
}

// DEADONBOOT_GODOT is the path of Godot 4. The editor program also runs a
// packed game that lies beside it, like an exported game does.
func TestGodot(t *testing.T) {
	godot := os.Getenv("DEADONBOOT_GODOT")
	need(t, godot != "" && found("Xvfb") && runtime.GOOS == "linux", "Godot 4 in DEADONBOOT_GODOT, and Xvfb")
	home, project, build := t.TempDir(), t.TempDir(), t.TempDir()
	os.CopyFS(project, os.DirFS("../../testdata/godot"))
	for _, args := range [][]string{{"--import"}, {"--export-pack", "pack", filepath.Join(build, "gumdrop.pck")}} {
		cmd := exec.Command(godot, append([]string{"--headless", "--path", project}, args...)...)
		cmd.Env = append(os.Environ(), "HOME="+home)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	exe := filepath.Join(build, "gumdrop")
	if err := os.Link(godot, exe); err != nil {
		raw, err := os.ReadFile(godot)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(exe, raw, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for mode, c := range map[string]struct {
		want Verdict
		code string
	}{"ok": {Boots, ""}, "black": {Broken, "black-screen"}, "missing-file": {Broken, "missing-file"}, "script-error": {Boots, "script-error"}, "crash": {Broken, "crash"},
		"start": {Boots, ""}, "start-black": {Broken, "after-play"}, "start-crash": {Broken, "after-play"}} {
		t.Run(mode, func(t *testing.T) {
			o := quick
			o.Args = []string{"--", mode}
			started(t, &o, mode, func() *Result {
				r := check(t, build, o)
				if r.Target.Engine != "Godot" {
					t.Errorf("engine %q", r.Target.Engine)
				}
				return r
			}, c.want, c.code)
		})
	}
}

func TestWine(t *testing.T) {
	need(t, runtime.GOOS == "linux" && found("wine") && found("Xvfb"), "Wine and Xvfb")
	for fault, c := range map[string]struct {
		want Verdict
		code string
	}{"ok": {Boots, "used-wine"}, "black": {CannotTell, "only-wine"}, "missing-file": {Broken, "missing-file"},
		"start": {Boots, "used-wine"}, "start-crash": {Broken, "after-play"}} {
		t.Run(fault, func(t *testing.T) {
			t.Parallel()
			o := quick
			started(t, &o, fault, func() *Result { return check(t, gumdrop(t, "windows", fault), o) }, c.want, c.code)
		})
	}
}

func TestWrongSystem(t *testing.T) {
	dir := t.TempDir()
	other := Windows
	if runtime.GOOS == "windows" {
		other = Linux
	} else if found("wine") {
		t.Skip("Wine can start it")
	}
	program(t, filepath.Join(dir, "gumdrop.exe"), other)
	var m *MachineError
	if _, err := Check(context.Background(), dir, quick); !errors.As(err, &m) {
		t.Errorf("got %v", err)
	}
}

func TestWeb(t *testing.T) {
	bin, err := FindChrome()
	need(t, err == nil, "Chrome")
	standIn := filepath.Base(bin) == "fakechrome.mjs"
	for fault, c := range map[string]struct {
		want Verdict
		code string
		real bool // needs a real browser
	}{
		"ok": {Boots, "", false}, "alert": {Boots, "", false}, "webgl": {Boots, "", true},
		"black": {Broken, "black-screen", false}, "missing-file": {Broken, "missing-file", false},
		"wrong-capitals": {Broken, "wrong-capitals", false}, "script-error": {Broken, "stuck-after-error", false},
		"start": {Boots, "", false}, "start-error": {Broken, "after-play", false},
		"other-site": {Boots, "external-request", false}, "busy": {Broken, "not-responding", true},
	} {
		t.Run(fault, func(t *testing.T) {
			if c.real && standIn {
				t.Skip("needs a real browser")
			}
			o := quick
			if fault == "busy" {
				o = Options{Watch: 30 * time.Second, Wait: 45 * time.Second}
			}
			if strings.HasPrefix(fault, "start") {
				o.Steps = steps(t, "x, click 50% 75%")
			}
			r := check(t, "../../testdata/web/"+fault, o)
			if fault == "start" {
				if has(r.Findings, "no-reaction") {
					t.Error("the click did not arrive")
				}
				o.Steps = steps(t, "enter")
				if r := check(t, "../../testdata/web/"+fault, o); has(r.Findings, "no-reaction") {
					t.Error("the key did not arrive")
				}
				o.Steps = steps(t, "x, click 5% 5%")
				expect(t, check(t, "../../testdata/web/"+fault, o), Boots, "no-reaction")
			}
			if !r.Machine.Capture {
				t.Error("the test picture did not come back")
			}
			if fault == "black" && r.Machine.NoGL {
				c.want = CannotTell
			}
			if !standIn && r.Machine.NoGL {
				t.Error("this Chrome has no WebGL 2")
			}
			expect(t, r, c.want, c.code)
		})
	}
}
