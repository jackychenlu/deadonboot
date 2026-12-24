// Package report writes a result as text, as JSON and as one HTML page.
package report

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/draw"

	"github.com/jackychenlu/deadonboot/internal/boot"
)

type group struct {
	Label string
	Class string
	Items []item
}

type item struct {
	Title, Help string
	Detail      []string
}

var order = []struct {
	blame boot.Blame
	label string
}{{boot.Symptom, "seen"}, {boot.Game, "game"}, {boot.This, "machine"}, {boot.Warn, "warning"}, {boot.Note, "note"}}

func groups(l Lang, fs []boot.Finding) (out []group) {
	for _, o := range order {
		g := group{Label: label(l, o.label), Class: string(o.blame)}
		for _, f := range fs {
			if f.Blame == o.blame {
				w := phrase(l, f.Code)
				g.Items = append(g.Items, item{w.title, w.help, f.Detail})
			}
		}
		if len(g.Items) > 0 {
			out = append(out, g)
		}
	}
	return
}

func facts(l Lang, r *boot.Result) string {
	kind := label(l, string(r.Target.Kind))
	if r.Target.Engine != "" {
		kind = r.Target.Engine + ", " + kind
	}
	g := r.Machine.Graphics
	if g == "" {
		g = label(l, "unknown")
	}
	parts := []string{kind, r.Machine.System + ", " + g}
	if r.Run.Window && r.Target.Kind != boot.Web {
		parts = append(parts, label(l, "window")+" "+secs(l, r.Run.WindowAt))
	}
	if r.Run.Took > 0 {
		parts = append(parts, label(l, "watched")+" "+secs(l, r.Run.Took))
	}
	if len(r.Run.Played) > 0 {
		var steps []string
		for _, s := range r.Run.Played {
			steps = append(steps, s.Text)
		}
		parts = append(parts, label(l, "played")+" "+strings.Join(steps, ", "))
	}
	return strings.Join(parts, " · ")
}

func secs(l Lang, d time.Duration) string {
	return fmt.Sprintf("%.1f %s", d.Seconds(), label(l, "seconds"))
}

// Text is the answer for a terminal.
func Text(l Lang, r *boot.Result) string {
	var b strings.Builder
	mark := map[boot.Verdict]string{boot.Boots: "✓", boot.Broken: "✗", boot.CannotTell: "?"}[r.Verdict]
	fmt.Fprintf(&b, "%s %s\n  %s\n  %s\n", mark, verdicts[r.Verdict][l], r.Target.Name, facts(l, r))
	for _, g := range groups(l, r.Findings) {
		fmt.Fprintf(&b, "\n%s\n", g.Label)
		for _, i := range g.Items {
			fmt.Fprintf(&b, "  %s\n", i.Title)
			for _, d := range i.Detail {
				fmt.Fprintf(&b, "      %s\n", clean(d))
			}
			if i.Help != "" {
				fmt.Fprintf(&b, "    %s\n", i.Help)
			}
		}
	}
	return b.String()
}

// clean keeps text from the game from steering the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 && r != '\t' || r >= 0x7f && r < 0xa0 {
			return -1
		}
		return r
	}, s)
}

type jsonShot struct {
	At    float64 `json:"at"`
	File  string  `json:"file"`
	Blank bool    `json:"blank"`
	After string  `json:"after,omitempty"`
}

type jsonStep struct {
	Step string  `json:"step"`
	At   float64 `json:"at"`
}

type jsonReport struct {
	Verdict  boot.Verdict   `json:"verdict"`
	Build    string         `json:"build"`
	Platform boot.Kind      `json:"platform"`
	Engine   string         `json:"engine,omitempty"`
	Findings []boot.Finding `json:"findings"`
	Machine  struct {
		System   string `json:"system"`
		Graphics string `json:"graphics,omitempty"`
		Software bool   `json:"software"`
		Wine     bool   `json:"wine"`
	} `json:"machine"`
	WindowAt *float64    `json:"windowAt,omitempty"`
	ExitCode *int        `json:"exitCode,omitempty"`
	Signal   string      `json:"signal,omitempty"`
	Played   []jsonStep  `json:"played,omitempty"`
	Shots    []jsonShot  `json:"shots"`
	Control  *jsonReport `json:"control,omitempty"`
}

func toJSON(r *boot.Result, files []jsonShot) *jsonReport {
	j := &jsonReport{Verdict: r.Verdict, Build: r.Target.Name, Platform: r.Target.Kind, Engine: r.Target.Engine,
		Findings: r.Findings, Signal: r.Run.Signal, Shots: files}
	if j.Findings == nil {
		j.Findings = []boot.Finding{}
	}
	if j.Shots == nil {
		j.Shots = []jsonShot{}
	}
	j.Machine.System, j.Machine.Graphics = r.Machine.System, r.Machine.Graphics
	j.Machine.Software, j.Machine.Wine = r.Machine.Software, r.Machine.Wine
	for _, s := range r.Run.Played {
		j.Played = append(j.Played, jsonStep{s.Text, float64(s.At.Milliseconds()) / 1000})
	}
	if r.Run.Window {
		s := r.Run.WindowAt.Seconds()
		j.WindowAt = &s
	}
	if r.Run.Exited && r.Run.Signal == "" {
		c := r.Run.ExitCode
		j.ExitCode = &c
	}
	return j
}

// JSON is the answer for other programs.
func JSON(r *boot.Result) ([]byte, error) {
	j := toJSON(r, nil)
	if r.Control != nil {
		j.Control = toJSON(r.Control, nil)
	}
	return marshal(j)
}

func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	err := e.Encode(v)
	return b.Bytes(), err
}

//go:embed page.html
var pageHTML string

var page = template.Must(template.New("page").Funcs(template.FuncMap{
	"pair": func(run any, l map[string]string) map[string]any { return map[string]any{"R": run, "L": l} },
}).Parse(pageHTML))

type pageShot struct {
	Src   template.URL
	At    string
	Blank string
	After string
}

type pageRun struct {
	Title, Name, Facts string
	Groups             []group
	Shots              []pageShot
	Log                string
}

type pageData struct {
	Lang    Lang
	Class   string
	Main    pageRun
	Control *pageRun
	L       map[string]string
	When    string
}

// Write puts report.html, report.json, log.txt and the pictures in a folder.
func Write(dir string, l Lang, r *boot.Result) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	d := pageData{Lang: l, Class: string(r.Verdict), L: map[string]string{}, When: r.Started.Format("2006-01-02 15:04 MST")}
	for k := range labels {
		d.L[k] = label(l, k)
	}
	files, main, err := writeRun(dir, "", l, r)
	if err != nil {
		return err
	}
	d.Main = main
	j := toJSON(r, files)
	if r.Control != nil {
		files, c, err := writeRun(dir, "control-", l, r.Control)
		if err != nil {
			return err
		}
		d.Control = &c
		j.Control = toJSON(r.Control, files)
	}
	raw, err := marshal(j)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "report.json"), raw, 0o644); err != nil {
		return err
	}
	var b bytes.Buffer
	if err := page.Execute(&b, d); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "report.html"), b.Bytes(), 0o644)
}

func writeRun(dir, prefix string, l Lang, r *boot.Result) (files []jsonShot, p pageRun, err error) {
	p = pageRun{Title: verdicts[r.Verdict][l], Name: r.Target.Name, Facts: facts(l, r), Groups: groups(l, r.Findings), Log: tail(r.Run.Log, 60<<10)}
	n := 0
	for _, s := range r.Run.Shots {
		if s.Img == nil {
			continue
		}
		n++
		name := fmt.Sprintf("%sshot-%d.png", prefix, n)
		full, err := encode(s.Img)
		if err != nil {
			return nil, p, err
		}
		if err := os.WriteFile(filepath.Join(dir, name), full, 0o644); err != nil {
			return nil, p, err
		}
		files = append(files, jsonShot{float64(s.At.Milliseconds()) / 1000, name, s.Blank, s.After})
		small, err := encode(shrink(s.Img, 640))
		if err != nil {
			return nil, p, err
		}
		ps := pageShot{Src: template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(small)), At: secs(l, s.At)}
		if s.Blank {
			ps.Blank = label(l, "blank")
		}
		if s.After != "" {
			ps.After = label(l, "after") + " " + s.After
		}
		p.Shots = append(p.Shots, ps)
	}
	return files, p, os.WriteFile(filepath.Join(dir, prefix+"log.txt"), []byte(r.Run.Log), 0o644)
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "…\n" + strings.ToValidUTF8(s[len(s)-n:], "")
}

func encode(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, img)
	return b.Bytes(), err
}

func shrink(img *image.RGBA, width int) image.Image {
	b := img.Bounds()
	if b.Dx() <= width {
		return img
	}
	out := image.NewRGBA(image.Rect(0, 0, width, max(1, b.Dy()*width/b.Dx())))
	draw.ApproxBiLinear.Scale(out, out.Bounds(), img, b, draw.Src, nil)
	return out
}
