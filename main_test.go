package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUsage(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 2, "<build> is"},
		{[]string{"--help"}, 0, "Exit code"},
		{[]string{"--version"}, 0, "deadonboot " + version},
		{[]string{"--nonsense", "x"}, 2, "nonsense"},
		{[]string{"a", "b"}, 2, "name one build"},
		{[]string{"--lang", "fr", "a"}, 2, "--lang"},
		{[]string{"--watch", "0s", "a"}, 2, "at least 1s"},
		{[]string{"--play", "entr", "a"}, 2, "no key called entr"},
		{[]string{"--play", "", "a"}, 2, "--play is empty"},
		{[]string{"no-such-folder"}, 2, "cannot open the build"},
	} {
		var out, errs bytes.Buffer
		if code := run(c.args, &out, &errs); code != c.code || !strings.Contains(out.String()+errs.String(), c.want) {
			t.Errorf("%v: code %d, %s%s", c.args, code, &out, &errs)
		}
	}
}

func TestExitCodes(t *testing.T) {
	if runtime.GOOS != "windows" {
		if _, err := exec.LookPath("Xvfb"); err != nil || runtime.GOOS != "linux" {
			t.Skip("needs Windows, or Linux with Xvfb")
		}
	}
	exe := filepath.Join(t.TempDir(), "Gumdrop.exe")
	if out, err := exec.Command("go", "build", "-o", exe, "./internal/testgame").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for fault, want := range map[string]int{"ok": 0, "missing-file": 1, "no-graphics": 3} {
		dir := t.TempDir()
		var out, errs bytes.Buffer
		code := run([]string{exe, "--json", "--out", dir, "--watch", "2s", "--wait", "6s", "--", fault}, &out, &errs)
		if code != want {
			t.Errorf("%s: code %d, want %d\n%s%s", fault, code, want, &out, &errs)
		}
		if !json.Valid(out.Bytes()) {
			t.Errorf("%s: not JSON: %s", fault, &out)
		}
		if _, err := os.Stat(filepath.Join(dir, "report.html")); err != nil {
			t.Error(err)
		}
	}
}
