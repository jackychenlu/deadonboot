// Package boot starts a packaged game once, watches what it shows, and
// decides whether the game is broken or the machine is the problem.
package boot

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"time"
)

// Options says how to run a build.
type Options struct {
	Args    []string      // extra arguments for the game
	Wait    time.Duration // how long a picture may take to appear
	Watch   time.Duration // how long to watch after that
	Strict  bool          // warnings fail the build too
	Control string        // a build that is known to work
	Steps   []Step        // what to press once the game has started
	Say     func(string)  // progress lines
}

// Kind is the platform a build is for.
type Kind string

const (
	Web     Kind = "web"
	Linux   Kind = "linux"
	Windows Kind = "windows"
)

// Shot is one look at the game.
type Shot struct {
	At    time.Duration
	Img   *image.RGBA
	Blank bool   // one colour everywhere
	Dark  bool   // and that colour is close to black
	Moved bool   // it differs from the look before
	W, H  int    // size of the game's picture
	Color string // the main colour, when blank
	After string // the step that was played last
	pin   bool   // worth showing
}

// Run is what was seen while the game was open.
type Run struct {
	Failed   string // the game could not be started at all
	Command  []string
	Window   bool
	WindowAt time.Duration
	Shots    []Shot
	Exited   bool
	ExitAt   time.Duration
	ExitCode int
	Signal   string
	Dialogs  []string
	Hung     bool
	Log      string
	Requests []BadRequest
	Errors   []string // uncaught script errors on a web page
	Took     time.Duration

	Played    []Played      // the steps that were carried out
	PlayEnd   time.Duration // when the last one was over
	PlayError string        // why a step could not be carried out
	LogBefore string        // what the game had printed before the first step
}

// BadRequest is a file that a web game asked for and did not get.
type BadRequest struct {
	URL      string
	Why      string
	External bool
}

// Machine is what this computer can do, measured before the game starts.
type Machine struct {
	System   string
	Graphics string // the renderer, in its own words; empty when unknown
	Software bool   // drawn by the processor, not by a graphics card
	NoGL     bool   // measured, and not good enough for a game
	NoD3D    bool   // the same for Direct3D 11, on Windows
	Capture  bool   // a test picture of our own came back right
	Wine     bool
	Offline  bool
}

// Result is everything a report needs.
type Result struct {
	Target   *Target
	Machine  Machine
	Run      Run
	Verdict  Verdict
	Findings []Finding
	Retried  string // the fallback arguments of a second try, if there was one
	Control  *Result
	Started  time.Time
}

// Check runs the whole thing.
func Check(ctx context.Context, path string, o Options) (*Result, error) {
	if o.Say == nil {
		o.Say = func(string) {}
	}
	r, err := checkOne(ctx, path, o)
	if err != nil {
		return nil, err
	}
	if o.Control != "" && r.Verdict != Boots && r.Run.PlayError == "" {
		o.Say("control")
		c, err := checkOne(ctx, o.Control, o)
		if err != nil {
			return nil, fmt.Errorf("the control build: %w", err)
		}
		r.Control = c
		r.applyControl()
	}
	return r, nil
}

func checkOne(ctx context.Context, path string, o Options) (*Result, error) {
	t, err := Open(path)
	if err != nil {
		return nil, err
	}
	defer t.Close()
	r := &Result{Target: t, Started: time.Now()}
	home, err := os.MkdirTemp("", "deadonboot-home-")
	if err != nil {
		return nil, err
	}
	defer removeAll(home)

	run := runNative
	if t.Kind == Web {
		run = runWeb
	}
	static := t.Inspect()
	o.Say("start")
	r.Machine, r.Run, err = run(ctx, t, home, o)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r.Verdict, r.Findings = Judge(t, r.Machine, r.Run, static, o.Strict)

	// The usual reason for "cannot tell" is a missing graphics driver. Some
	// engines can be told to need less of it.
	if fallback := t.fallbackArgs(); fallback != nil && r.Verdict == CannotTell && r.Run.PlayError == "" {
		o.Say("fallback")
		again := o
		again.Args = append(append([]string{}, fallback...), o.Args...)
		m, run2, err := run(ctx, t, filepath.Join(home, "again"), again)
		if err == nil && ctx.Err() == nil {
			v, f := Judge(t, m, run2, static, o.Strict)
			if v != CannotTell {
				r.Machine, r.Run, r.Verdict = m, run2, v
				r.Retried = joinArgs(fallback)
				r.Findings = append(f, Finding{Code: "fallback-used", Blame: Note, Detail: []string{r.Retried}})
			}
		}
	}
	return r, nil
}

func removeAll(dir string) {
	// Windows keeps files locked for a moment after a process ends.
	for range 10 {
		if os.RemoveAll(dir) == nil {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}
