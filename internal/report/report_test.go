package report

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackychenlu/deadonboot/internal/boot"
)

// Every code that the boot package can produce needs words in both languages.
func TestEveryFindingHasWords(t *testing.T) {
	files, _ := filepath.Glob("../boot/*.go")
	code := regexp.MustCompile(`(?:Finding\{(?:Code: )?|see\(|[cC]ode :?= |^\s*\{)"([a-z]+(?:-[a-z]+)+|killed|crash)"`)
	seen := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(src), "\n") {
			for _, m := range code.FindAllStringSubmatch(line, -1) {
				seen[m[1]] = true
			}
		}
	}
	if len(seen) < 25 {
		t.Fatalf("found only %d codes; has the source changed shape?", len(seen))
	}
	for c := range seen {
		for _, l := range []Lang{English, Chinese} {
			if say[c][l].title == "" {
				t.Errorf("%s has no words in %s", c, l)
			}
		}
	}
	for c := range say {
		if !seen[c] {
			t.Errorf("nothing produces %s any more", c)
		}
	}
	for k, v := range labels {
		if v[English] == "" || v[Chinese] == "" {
			t.Errorf("label %s lacks a language", k)
		}
	}
}

func sample() *boot.Result {
	img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	return &boot.Result{
		Target:  &boot.Target{Name: "<b>gum</b>", Kind: boot.Linux},
		Machine: boot.Machine{System: "Linux", Graphics: "OpenGL 4.5"},
		Run: boot.Run{Window: true, WindowAt: time.Second, Took: 9 * time.Second, Log: "</pre><script>alert(1)</script>\x1b[31m",
			Shots: []boot.Shot{{At: 1500 * time.Millisecond, Img: img, Blank: true}, {At: 2 * time.Second}}},
		Verdict:  boot.Broken,
		Findings: []boot.Finding{{Code: "black-screen", Blame: boot.Symptom, Detail: []string{"\x1b[31m#000000"}}},
		Started:  time.Now(),
	}
}

func TestWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	r := sample()
	r.Control = sample()
	r.Control.Verdict = boot.Boots
	if err := Write(dir, Chinese, r); err != nil {
		t.Fatal(err)
	}
	page, _ := os.ReadFile(filepath.Join(dir, "report.html"))
	for _, want := range []string{`lang="zh-TW"`, "這個成品有問題。", "遊戲開得起來。", "畫面是黑的", "data:image/png;base64,", "&lt;b&gt;gum"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Contains(string(page), "<script>") || strings.Contains(string(page), "<b>") || strings.Contains(string(page), "ZgotmplZ") {
		t.Error("text from the game became part of the page")
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "report.json"))
	var j struct {
		Verdict string
		Shots   []struct{ File string }
		Control struct {
			Verdict string
			Shots   []struct{ File string }
		}
	}
	if err := json.Unmarshal(raw, &j); err != nil {
		t.Fatal(err)
	}
	if j.Verdict != "broken" || j.Control.Verdict != "boots" || len(j.Shots) != 1 || len(j.Control.Shots) != 1 {
		t.Errorf("got %+v", j)
	}
	for _, f := range []string{"log.txt", "control-log.txt", j.Shots[0].File, j.Control.Shots[0].File} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
}

func TestTextCannotSteerTheTerminal(t *testing.T) {
	s := Text(English, sample())
	if strings.Contains(s, "\x1b") {
		t.Error("an escape code got through")
	}
	if !strings.Contains(s, "The screen is black") {
		t.Error(s)
	}
}
