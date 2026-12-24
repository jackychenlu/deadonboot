package boot

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

// Verdict is the answer.
type Verdict string

const (
	Boots      Verdict = "boots"
	Broken     Verdict = "broken"
	CannotTell Verdict = "cannot-tell"
)

// Blame says whose problem a finding is.
type Blame string

const (
	Symptom Blame = "symptom" // what was seen
	Game    Blame = "game"    // the build is wrong
	This    Blame = "machine" // this computer is the reason
	Warn    Blame = "warning" // wrong, but the game still starts
	Note    Blame = "note"
)

// Finding is one thing worth telling. The words live in the report package.
type Finding struct {
	Code   string   `json:"code"`
	Blame  Blame    `json:"blame"`
	Detail []string `json:"detail,omitempty"`
}

func has(fs []Finding, code string) bool {
	for _, f := range fs {
		if f.Code == code {
			return true
		}
	}
	return false
}

func hasBlame(fs []Finding, b Blame) bool {
	for _, f := range fs {
		if f.Blame == b {
			return true
		}
	}
	return false
}

// Causes that are true whatever the machine is like.
var certain = map[string]bool{"missing-library": true, "missing-companion": true, "not-executable": true}

// Judge turns what was seen into an answer. The rule behind it: never call a
// game broken when this computer can explain the failure as well.
func Judge(t *Target, m Machine, r Run, static []Finding, strict bool) (Verdict, []Finding) {
	causes := append([]Finding{}, static...)
	add := func(f Finding) {
		for i := range causes {
			if causes[i].Code == f.Code && causes[i].Blame == f.Blame {
				for _, d := range f.Detail {
					if !contains(causes[i].Detail, d) && len(causes[i].Detail) < 12 {
						causes[i].Detail = append(causes[i].Detail, d)
					}
				}
				return
			}
		}
		causes = append(causes, f)
	}
	for _, f := range readLog(t, r.Log+"\n"+strings.Join(r.Dialogs, "\n")) {
		if t.Kind == Web && f.Code == "no-graphics" && !m.NoGL && !strings.Contains(f.Detail[0], "WebGPU") {
			// WebGL has just been seen working in this browser.
			f = Finding{"script-error", Game, f.Detail}
		}
		add(f)
	}
	for _, q := range r.Requests {
		switch {
		case q.External:
			add(Finding{"external-request", Warn, []string{q.URL + " (" + q.Why + ")"}})
		default:
			d := localName(q.URL)
			if hint := t.explainMissing(d); hint != "" && hint != "elsewhere" {
				add(Finding{"wrong-capitals", Game, []string{d + " → " + hint}})
				break
			}
			add(Finding{"missing-file", Game, []string{d}})
		}
	}
	for _, e := range r.Errors {
		add(Finding{"script-error", Game, []string{firstLine(e)}})
	}

	symptoms, extra := symptomsOf(r)
	for _, f := range extra {
		add(f)
	}

	from := r.sincePlay()
	n := len(r.Shots) - from
	startWasFine := true
	if len(symptoms) == 0 && notMoving(r, from+max(0, min(n/2, n-3))) && has(causes, "script-error") {
		// Many engines paint the error, or leave the loading bar where it was.
		early := len(r.Played) > 0 && failedIn(t, r.LogBefore)
		k := r.beforePlay()
		if !early || still(r.Shots[k/2:k]) || failedIn(t, r.logSincePlay()) {
			symptoms = append(symptoms, Finding{"stuck-after-error", Symptom, nil})
			startWasFine = !early
		} // else it got over that error, and what the steps led to stands still
	}
	if len(r.Played) > 0 && len(symptoms) > 0 && startWasFine {
		var steps []string
		for _, s := range r.Played {
			steps = append(steps, s.Text)
		}
		symptoms = append(symptoms, Finding{"after-play", Symptom, []string{strings.Join(steps, ", ")}})
	}
	if len(symptoms) == 0 {
		// It runs. Trouble in the log is then a warning, except a file that
		// the build should hold and does not.
		var out []Finding
		for _, f := range causes {
			switch {
			case f.Code == "no-graphics":
				f = Finding{"fallback-used", Note, f.Detail}
			case f.Blame == This:
				continue // it did not matter
			case f.Blame == Game && !missing[f.Code]:
				f.Blame = Warn
			}
			out = append(out, f)
		}
		if hits := r.ignored(); len(hits) > 0 {
			out = append(out, Finding{"no-reaction", Warn, hits})
		}
		out = append(out, notes(m, r)...)
		if hasBlame(out, Game) || strict && hasBlame(out, Warn) {
			return Broken, out
		}
		if r.PlayError != "" {
			return CannotTell, append(out, Finding{"could-not-play", This, []string{r.PlayError}})
		}
		return Boots, out
	}

	verdict := Broken
	var all []Finding
	switch {
	case hasCertain(causes):
	case hasBlame(causes, This):
		verdict = CannotTell
		for i := range causes {
			if causes[i].Code == "script-error" {
				causes[i].Blame = Symptom // it may only be the result
			}
		}
	case hasBlame(causes, Game):
	default:
		if d := doubts(t, m, symptoms); len(d) > 0 {
			all = d
			verdict = CannotTell
		}
	}
	all = append(append(symptoms, causes...), all...)
	return verdict, append(all, notes(m, r)...)
}

// A build that starts and still lacks one of these is not fit to ship.
var missing = map[string]bool{"missing-file": true, "wrong-capitals": true, "path-of-another-computer": true}

func hasCertain(fs []Finding) bool {
	for _, f := range fs {
		if f.Blame == Game && certain[f.Code] {
			return true
		}
	}
	return false
}

// failedIn says whether the game's own code reported an error in this output.
func failedIn(t *Target, log string) bool {
	return strings.Contains(log, "[uncaught]") || has(readLog(t, log), "script-error")
}

// logSincePlay is what the game printed after the first step. The log files
// behind it repeat what came before, so they are left out.
func (r *Run) logSincePlay() string {
	since, _, _ := strings.Cut(strings.TrimPrefix(r.Log, r.LogBefore), "\n--- ")
	return since
}

// symptomsOf lists the ways in which a start went wrong.
func symptomsOf(r Run) (symptoms, causes []Finding) {
	see := func(code string, detail ...string) { symptoms = append(symptoms, Finding{code, Symptom, detail}) }
	when := func() string { return fmt.Sprintf("%.1f s", r.ExitAt.Seconds()) }
	switch {
	case r.Failed != "":
		see("did-not-start", firstLine(r.Failed))
		if strings.Contains(r.Failed, "exec format error") || strings.Contains(r.Failed, "not a valid Win32") || strings.Contains(r.Failed, "not compatible with the version of Windows") {
			causes = append(causes, Finding{"other-processor", This, nil})
		}
		return
	case r.Exited:
		how := ""
		switch {
		case r.Signal != "":
			how = r.Signal
		case r.ExitCode != 0:
			how = exitName(r.ExitCode)
		}
		code := uint32(r.ExitCode)
		switch {
		case how == "":
			see("closed-itself", when())
		case r.Signal != "" || code > 0xFFFF:
			see("crash", when(), how)
		default:
			see("ended-with-error", when(), how)
		}
		switch {
		case r.Signal == "SIGKILL":
			causes = append(causes, Finding{"killed", This, nil})
		case r.Signal == "SIGILL" || code == 0xC000001D:
			causes = append(causes, Finding{"other-processor", This, nil})
		case code == 0xC000007B:
			causes = append(causes, Finding{"wrong-bits", Game, nil})
		}
	case len(r.Dialogs) > 0:
		see("error-dialog", r.Dialogs...)
	case !r.Window:
		see("no-window", fmt.Sprintf("%.0f s", r.Took.Seconds()))
	default:
		if r.Hung {
			see("not-responding")
		}
		if n := len(r.Shots); n > 0 {
			late := n - r.sincePlay()
			tail := r.Shots[n-min(n, max(3, late/3)):]
			blank := true
			for _, s := range tail {
				blank = blank && s.Blank
			}
			if blank {
				last := r.Shots[n-1]
				code := "flat-screen"
				if last.Dark {
					code = "black-screen"
				}
				detail := []string{last.Color}
				for _, s := range r.Shots {
					if !s.Blank {
						causes = append(causes, Finding{"went-blank", Note, nil})
						break
					}
				}
				see(code, detail...)
			}
		}
	}
	return
}

var exitNames = map[uint32]string{
	0xC0000005: "access violation", 0xC000001D: "illegal instruction", 0xC0000135: "a DLL was not found",
	0xC0000139: "a DLL lacks a function", 0xC000007B: "a DLL for another kind of processor", 0xC0000142: "a DLL failed to start",
	0xC0000409: "stack buffer overrun or abort", 0xC00000FD: "stack overflow", 0xE0434352: ".NET exception", 0xE06D7363: "C++ exception",
}

func exitName(code int) string {
	c := uint32(code)
	if n, ok := exitNames[c]; ok {
		return fmt.Sprintf("0x%08X, %s", c, n)
	}
	if c > 0xFFFF {
		return fmt.Sprintf("0x%08X", c)
	}
	return fmt.Sprintf("exit code %d", code)
}

// doubts are reasons not to trust a failure that nothing explains.
func doubts(t *Target, m Machine, symptoms []Finding) (out []Finding) {
	if has(symptoms, "error-dialog") {
		return nil // the game has spoken for itself
	}
	if !m.Capture && (has(symptoms, "black-screen") || has(symptoms, "flat-screen")) {
		out = append(out, Finding{"no-capture", This, nil})
	}
	poor := m.NoGL || m.NoD3D
	switch t.Engine { // when the engine is known, so is what it draws with
	case "Unity", "Unreal":
		if m.System == "Windows" {
			poor = m.NoD3D
		}
	case "Godot", "LÖVE":
		poor = m.NoGL
	}
	if poor {
		out = append(out, Finding{"no-graphics", This, []string{m.Graphics}})
	}
	if m.Wine {
		out = append(out, Finding{"only-wine", This, nil})
	}
	return
}

// notMoving says whether the picture stood still from the given look onwards.
func notMoving(r Run, from int) bool {
	if !r.Window || r.Exited || len(r.Shots)-from < 3 || r.Shots[len(r.Shots)-1].Blank {
		return false
	}
	return still(r.Shots[from:])
}

func still(shots []Shot) bool {
	for _, s := range shots {
		if s.Moved {
			return false
		}
	}
	return true
}

// ignored lists the keys and clicks when none of them changed the picture. A
// picture that was already moving could hide a reaction, so then it says nothing.
func (r *Run) ignored() (hits []string) {
	k := r.beforePlay()
	if r.PlayEnd == 0 || r.PlayError != "" || r.Exited || k < 3 || len(r.Shots)-k < 3 || !still(r.Shots[max(0, k-5):]) {
		return nil
	}
	for _, s := range r.Played {
		if !strings.HasPrefix(strings.ToLower(s.Text), "wait") {
			hits = append(hits, s.Text)
		}
	}
	return hits
}

// beforePlay is the number of looks from before the first step, and sincePlay
// the number up to the end of the last one.
func (r *Run) beforePlay() int {
	if len(r.Played) == 0 {
		return len(r.Shots)
	}
	return r.looksUntil(r.Played[0].At)
}

func (r *Run) sincePlay() int {
	if r.PlayEnd == 0 {
		return 0
	}
	return r.looksUntil(r.PlayEnd)
}

func (r *Run) looksUntil(t time.Duration) int {
	for i, s := range r.Shots {
		if s.At >= t {
			return i
		}
	}
	return len(r.Shots)
}

func notes(m Machine, r Run) (out []Finding) {
	if m.Wine {
		out = append(out, Finding{"used-wine", Note, nil})
	}
	if m.Software {
		out = append(out, Finding{"software-drawing", Note, []string{m.Graphics}})
	}
	if notMoving(r, 0) && len(r.ignored()) == 0 {
		out = append(out, Finding{"still-picture", Note, nil})
	}
	return
}

// applyControl compares with a build that is known to work.
func (r *Result) applyControl() {
	c := r.Control
	if c.Run.PlayError != "" {
		return // the comparison was not made
	}
	if c.Verdict == Boots {
		r.Findings = append(r.Findings, Finding{"control-boots", Note, []string{c.Target.Name}})
		r.Verdict = Broken
		return
	}
	r.Findings = append(r.Findings, Finding{"control-fails", This, []string{c.Target.Name}})
	if !hasBlame(r.Findings, Game) {
		r.Verdict = CannotTell
	}
}

// softGL knows the renderers that draw on the processor.
var softGL = regexp.MustCompile(`(?i)llvmpipe|softpipe|swrast|swiftshader|software|basic render|gdi generic`)

type pattern struct {
	code  string
	blame Blame
	re    *regexp.Regexp
}

var patterns = []pattern{
	// Graphics that this machine does not have.
	{"no-graphics", This, regexp.MustCompile(`(?im)^.*(` + strings.Join([]string{
		`unable to create DisplayServer`,
		`video card drivers (seem|do) not (to )?support`,
		`VK_ERROR_(INCOMPATIBLE_DRIVER|INITIALIZATION_FAILED|EXTENSION_NOT_PRESENT)`,
		`(can.?t|cannot|could not|couldn.?t|failed to|unable to) (create|initiali[sz]e|init|get|find|open|set up)( an?| the| any)?( suitable| valid| matching| compatible)? ?(\w+ )?(OpenGL|GLX?|EGL|WGL|WebGL2?|Vulkan|Direct3D|D3D\d*|DirectX|graphics|GPU|display|pixel ?format|video (device|mode|driver))\b`,
		`InitializeEngineGraphics failed`,
		`no (available|supported|suitable) (video|graphics|gpu|display)`,
		`couldn.?t find matching GLX visual`,
		`(GLXBadFBConfig|GLXBadContext|DXGI_ERROR_UNSUPPORTED|0x887A0004)`,
		`(Vulkan|OpenGL|Direct3D|DirectX|DX1[12]|WebGL2?|WebGPU)[^\n]{0,40}(is not supported|not supported|unsupported|is required|not available|is unavailable)`,
		`(GPU|graphics card|graphics device)[^\n]{0,60}is required`,
		`unable to find a GPU`,
	}, "|") + `).*$`)},
	{"old-system", This, regexp.MustCompile("(?m)^.*version [`'](GLIBC|GLIBCXX|CXXABI)_[\\d.]+' not found.*$")},
	{"other-processor", This, regexp.MustCompile(`(?im)^.*(illegal instruction|(cpu|processor)[^\n]{0,40}(does not|doesn.?t) support|requires? (a cpu|a processor)[^\n]{0,30}(avx|sse)).*$`)},

	// Errors in the game's own code.
	{"script-error", Game, regexp.MustCompile(`(?m)^SCRIPT ERROR: .*$`)},
	{"script-error", Game, regexp.MustCompile(`(?m)^\s*(Uncaught |Unhandled [Ee]xception[.:]? ?(at )?|Error: |thread '[^']+' (\(\d+\) )?panicked at |panic: |Traceback )\S.*$`)},
	{"script-error", Game, regexp.MustCompile(`(?m)^\w*(Exception|Error): \S.*$`)},
}

var (
	noPack = regexp.MustCompile(`(?i)couldn.?t load project data at path|is the \.pck file missing`)
	// "error while loading shared libraries: libfoo.so.1:" from the Linux
	// loader, and "Library foo.dll (which is needed by" from Wine.
	noLib = regexp.MustCompile(`(?i)(?:error while loading shared libraries: |library |because )(\S+?\.(?:so[\d.]*|dll))(?::| \(which is needed by| was not found)`)

	quoted = `['"“‘\x60]([^'"”’\x60\n]+?\.\w{2,6})['"”’\x60]`
	bare   = `([^\s'"“‘\x60,;()]+?\.\w{2,6})`
	verbs  = `(?i:could not|couldn.?t|cannot|can.?t|can not|failed to|failed|unable to|error) (?i:open|load|find|read|opening|loading|reading)(?: the| from)?(?: \w+)?:? ?`
	noFile = []*regexp.Regexp{
		regexp.MustCompile(verbs + quoted),
		regexp.MustCompile(verbs + bare + `(?:$|[\s'",;:.)])`),
		regexp.MustCompile(`(?i:(?:file|resource|asset|image|texture|sound) (?:not found|does not exist|is missing|missing)):? ` + quoted),
		regexp.MustCompile(`(?i:(?:file|resource|asset|image|texture|sound) (?:not found|does not exist|is missing|missing)):? ` + bare + `(?:$|[\s'",;:.)])`),
		regexp.MustCompile(quoted + `:? (?:No such file or directory|(?i:does not exist|not found|was not found|is missing))`),
		regexp.MustCompile(bare + `:? (?:No such file or directory|(?i:does not exist|not found|was not found|is missing))`),
	}
	notAsset = regexp.MustCompile(`(?i)\.(cfg|ini|conf|config|sav|save|log|toml|prefs|cache|bak|tmp|lock|so[\d.]*|dll|cpp|cc|c|h|rs|go|cs|py|lua|gd|js)$|^(/dev/|/proc/|/sys/|/etc/|/usr/|/run/|/var/|https?:|user://)|deadonboot-home-|^[\d.]+$`)
)

func readLog(t *Target, log string) (out []Finding) {
	if t.Kind != Web && noPack.MatchString(log) {
		out = append(out, Finding{"missing-companion", Game, []string{path.Base(stem(slash(t.Exe))) + ".pck"}})
	}
	for _, m := range noLib.FindAllStringSubmatch(log, 20) {
		name := path.Base(slash(m[1]))
		f := Finding{"missing-library", Game, []string{name}}
		if isSystemLib(t.Kind, name) {
			f = Finding{"missing-system-library", This, []string{name}}
		}
		out = append(out, f)
	}
	for _, p := range patterns {
		for _, m := range p.re.FindAllString(log, 3) {
			out = append(out, Finding{p.code, p.blame, []string{firstLine(strings.TrimSpace(m))}})
		}
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(log, "\n") {
		for _, re := range noFile {
			m := re.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			name := strings.TrimSpace(m[1])
			if notAsset.MatchString(name) || seen[name] {
				break
			}
			seen[name] = true
			f := Finding{"missing-file", Game, []string{name}}
			switch hint := t.explainMissing(name); hint {
			case "":
			case "elsewhere":
				f.Code = "path-of-another-computer"
			default:
				f = Finding{"wrong-capitals", Game, []string{name + " → " + hint}}
			}
			out = append(out, f)
			break
		}
	}
	return out
}

func slash(s string) string { return strings.ReplaceAll(s, `\`, "/") }

func localName(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return strings.TrimPrefix(u.Path, "/")
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if r := []rune(s); len(r) > 240 {
		s = string(r[:240]) + "…"
	}
	return s
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func joinArgs(a []string) string { return strings.Join(a, " ") }
