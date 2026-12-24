package boot

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Step is one thing that a player would do: a key, a click or a pause.
type Step struct {
	Text  string // as it was written
	key   key
	click bool
	x, y  float64       // where to click, as a share of the picture
	down  time.Duration // how long the key or button stays down
	wait  time.Duration // a pause, and nothing else
}

// Played is a step that was carried out.
type Played struct {
	Text string
	At   time.Duration
}

const (
	tap = 250 * time.Millisecond // long enough for a game that looks at the keyboard only 4 times a second, as some do without a graphics card
	gap = 500 * time.Millisecond // between two steps
)

// ParseSteps reads a list such as "enter, wait 2s, click 50% 70%, hold right 2s".
func ParseSteps(list string) ([]Step, error) {
	var out []Step
	for _, text := range strings.Split(list, ",") {
		text = strings.Join(strings.Fields(text), " ")
		if text == "" {
			continue
		}
		s, err := parseStep(text)
		if err != nil {
			return nil, fmt.Errorf("--play: %q: %w", text, err)
		}
		s.Text = text
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("--play is empty")
	}
	return out, nil
}

func parseStep(text string) (Step, error) {
	w := strings.Fields(strings.ToLower(text))
	switch {
	case w[0] == "wait":
		if len(w) != 2 {
			return Step{}, fmt.Errorf("write how long, as in wait 2s")
		}
		d, err := duration(w[1])
		return Step{wait: d}, err
	case w[0] == "hold":
		if len(w) != 3 {
			return Step{}, fmt.Errorf("write a key and how long, as in hold right 2s")
		}
		k, err := keyNamed(w[1])
		if err != nil {
			return Step{}, err
		}
		d, err := duration(w[2])
		return Step{key: k, down: d}, err
	case w[0] == "click" && len(w) == 1:
		return Step{click: true, x: 0.5, y: 0.5, down: tap}, nil
	case w[0] == "click":
		if len(w) != 3 {
			return Step{}, fmt.Errorf("write how far from the left and from the top, as in click 50%% 70%%")
		}
		x, err := share(w[1])
		if err != nil {
			return Step{}, err
		}
		y, err := share(w[2])
		return Step{click: true, x: x, y: y, down: tap}, err
	case len(w) > 1:
		return Step{}, fmt.Errorf("one key at a time, with commas between them")
	}
	k, err := keyNamed(w[0])
	return Step{key: k, down: tap}, err
}

func duration(s string) (time.Duration, error) {
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 || d > 10*time.Minute {
		return 0, fmt.Errorf("%s is not a time like 2s or 500ms", s)
	}
	return d, nil
}

func share(s string) (float64, error) {
	n, ok := strings.CutSuffix(s, "%")
	v, err := strconv.ParseFloat(n, 64)
	if !ok || err != nil || !(v >= 0 && v <= 100) {
		return 0, fmt.Errorf("%s is not a place from 0%% to 100%%", s)
	}
	return v / 100, nil
}

// key is one key under the names that each system has for it.
type key struct {
	sym       uint32 // X11
	vk, scan  uint16 // Windows
	extended  bool   // Windows: one of the keys that the first keyboards lacked
	dom, code string // web
	text      string // what it types on a web page
}

var keyboard = func() map[string]key {
	m := map[string]key{
		"enter":     {0xff0d, 0x0D, 0x1C, false, "Enter", "Enter", "\r"},
		"space":     {0x20, 0x20, 0x39, false, " ", "Space", " "},
		"esc":       {0xff1b, 0x1B, 0x01, false, "Escape", "Escape", ""},
		"tab":       {0xff09, 0x09, 0x0F, false, "Tab", "Tab", ""},
		"backspace": {0xff08, 0x08, 0x0E, false, "Backspace", "Backspace", ""},
		"delete":    {0xffff, 0x2E, 0x53, true, "Delete", "Delete", ""},
		"left":      {0xff51, 0x25, 0x4B, true, "ArrowLeft", "ArrowLeft", ""},
		"up":        {0xff52, 0x26, 0x48, true, "ArrowUp", "ArrowUp", ""},
		"right":     {0xff53, 0x27, 0x4D, true, "ArrowRight", "ArrowRight", ""},
		"down":      {0xff54, 0x28, 0x50, true, "ArrowDown", "ArrowDown", ""},
		"pageup":    {0xff55, 0x21, 0x49, true, "PageUp", "PageUp", ""},
		"pagedown":  {0xff56, 0x22, 0x51, true, "PageDown", "PageDown", ""},
		"end":       {0xff57, 0x23, 0x4F, true, "End", "End", ""},
		"home":      {0xff50, 0x24, 0x47, true, "Home", "Home", ""},
		"shift":     {0xffe1, 0x10, 0x2A, false, "Shift", "ShiftLeft", ""},
		"ctrl":      {0xffe3, 0x11, 0x1D, false, "Control", "ControlLeft", ""},
		"alt":       {0xffe9, 0x12, 0x38, false, "Alt", "AltLeft", ""},
	}
	for first, row := range map[uint16]string{0x02: "1234567890", 0x10: "qwertyuiop", 0x1E: "asdfghjkl", 0x2C: "zxcvbnm"} {
		for i, c := range row {
			s := string(c)
			code := "Key" + strings.ToUpper(s)
			if c <= '9' {
				code = "Digit" + s
			}
			m[s] = key{uint32(c), uint16(strings.ToUpper(s)[0]), first + uint16(i), false, s, code, s}
		}
	}
	for i := range uint16(12) {
		scan := 0x3B + i
		if i >= 10 {
			scan = 0x57 + i - 10
		}
		name := fmt.Sprintf("F%d", i+1)
		m[strings.ToLower(name)] = key{0xffbe + uint32(i), 0x70 + i, scan, false, name, name, ""}
	}
	for other, name := range map[string]string{"return": "enter", "escape": "esc", "control": "ctrl", "del": "delete"} {
		m[other] = m[name]
	}
	return m
}()

func keyNamed(name string) (key, error) {
	k, ok := keyboard[name]
	if !ok {
		return k, fmt.Errorf("there is no key called %s. Keys: a to z, 0 to 9, f1 to f12, enter, space, esc, tab, up, down, left, right, shift, ctrl, alt, backspace, delete, home, end, pageup, pagedown", name)
	}
	return k, nil
}

// hand presses things in the game that is being watched.
type hand interface {
	press(k key, down bool) error
	// point moves the mouse to a share of the picture's width and height.
	point(x, y float64) error
	button(down bool) error
}

// player carries out the steps while the game is still being watched.
type player struct {
	mu     sync.Mutex
	played []Played
	err    error
	end    time.Duration // when it finished; zero until then
	cancel context.CancelFunc
	over   chan struct{}
}

func startPlaying(ctx context.Context, h hand, steps []Step, began time.Time) *player {
	ctx, cancel := context.WithCancel(ctx)
	p := &player{cancel: cancel, over: make(chan struct{})}
	go func() {
		defer close(p.over)
		for i, s := range steps {
			if i > 0 && steps[i-1].wait == 0 {
				pause(ctx, gap)
			}
			if ctx.Err() != nil {
				return
			}
			p.mu.Lock()
			p.played = append(p.played, Played{s.Text, time.Since(began)})
			p.mu.Unlock()
			if err := s.do(ctx, h); err != nil {
				p.mu.Lock()
				p.err = fmt.Errorf("%s: %w", s.Text, err)
				p.mu.Unlock()
				break
			}
		}
		p.mu.Lock()
		p.end = time.Since(began)
		p.mu.Unlock()
	}()
	return p
}

func (s Step) do(ctx context.Context, h hand) error {
	if s.wait > 0 {
		pause(ctx, s.wait)
		return nil
	}
	hit := func(down bool) error { return h.press(s.key, down) }
	if s.click {
		hit = h.button
		if err := h.point(s.x, s.y); err != nil {
			return err
		}
		// Many games look where the mouse is only once for each picture.
		pause(ctx, tap)
	}
	if err := hit(true); err != nil {
		return err
	}
	pause(ctx, s.down)
	// Let go in any case: on Windows this is the real keyboard.
	return hit(false)
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// stop ends the playing early, with nothing left pressed.
func (p *player) stop() {
	if p != nil {
		p.cancel()
		<-p.over
	}
}

// update copies the progress into the run.
func (p *player) update(r *Run) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	before := len(r.Played)
	r.Played = append([]Played{}, p.played...)
	r.PlayEnd = p.end
	if p.err != nil {
		r.PlayError = p.err.Error()
	}
	if n := len(r.Shots); n > 0 && len(r.Played) > before {
		r.Shots[n-1].pin = true // what the step before this one led to
	}
}

// limit says when to stop watching. After the last step everything is waited
// for once more, as after the start.
func (p *player) limit(start time.Duration, o Options, r *Run, busy bool) time.Duration {
	switch {
	case p == nil:
		return start
	case r.PlayEnd == 0:
		return time.Duration(math.MaxInt64)
	case busy:
		return r.PlayEnd + max(o.Watch, o.Wait)
	}
	return r.PlayEnd + o.Watch
}

func (r *Run) lastStep() string {
	if n := len(r.Played); n > 0 {
		return r.Played[n-1].Text
	}
	return ""
}

// ready says whether the steps should begin: the game has started, and
// nothing is wrong so far.
func (r *Run) ready(o Options) bool {
	if len(o.Steps) == 0 || !r.Window {
		return false
	}
	symptoms, _ := symptomsOf(*r)
	return len(symptoms) == 0
}
