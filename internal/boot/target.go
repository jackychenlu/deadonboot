package boot

import (
	"archive/zip"
	"bytes"
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Target is a build, ready to start.
type Target struct {
	Name   string
	Kind   Kind
	Engine string // "Godot", "Unity", "Unreal", "LÖVE" or ""
	Dir    string // the folder that holds the build
	Exe    string // the program, or the page of a web game
	NoExec bool   // a Linux program without the execute permission
	Zipped bool

	tmp string
}

// Close deletes the unpacked copy of a zip.
func (t *Target) Close() {
	if t.tmp != "" {
		removeAll(t.tmp)
	}
}

// Open finds the game in a file, a folder or a zip.
func Open(path string) (_ *Target, err error) {
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open the build: %w", err)
	}
	t := &Target{Name: filepath.Base(path)}
	defer func() {
		if err != nil {
			t.Close()
		}
	}()
	switch {
	case info.IsDir():
		t.Dir = path
	case strings.EqualFold(filepath.Ext(path), ".zip"):
		t.Zipped = true
		if t.tmp, err = os.MkdirTemp("", "deadonboot-zip-"); err != nil {
			return nil, err
		}
		if err = unzip(path, t.tmp); err != nil {
			return nil, fmt.Errorf("cannot unpack the zip: %w", err)
		}
		t.Dir = t.tmp
	default:
		t.Dir = filepath.Dir(path)
		if t.Kind = kindOf(path); t.Kind == "" {
			return nil, fmt.Errorf("%s is not a Windows program, a Linux program or a web page", t.Name)
		}
		t.Exe = path
	}
	if t.Exe == "" {
		if t.Exe, t.Kind, err = findGame(t.Dir); err != nil {
			return nil, err
		}
		t.Dir = filepath.Dir(t.Exe)
	}
	if t.Kind == Linux && runtime.GOOS != "windows" {
		if st, err := os.Stat(t.Exe); err == nil && st.Mode()&0o111 == 0 {
			t.NoExec = true
			if t.tmp != "" { // our own copy, so it is ours to fix
				if err := os.Chmod(t.Exe, 0o755); err != nil {
					return nil, err
				}
			}
		}
	}
	t.Engine = t.findEngine()
	return t, nil
}

// kindOf looks at the first bytes, since Linux programs have no fixed ending.
func kindOf(path string) Kind {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
		return Web
	case ".sh":
		return Linux
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	head := make([]byte, 4)
	if _, err := io.ReadFull(f, head); err != nil {
		return ""
	}
	if head[0] == 'M' && head[1] == 'Z' && strings.EqualFold(filepath.Ext(path), ".exe") {
		return Windows
	}
	if bytes.Equal(head, []byte(elf.ELFMAG)) {
		e, err := elf.NewFile(f)
		if err != nil {
			return ""
		}
		// A library is an ELF file too. Only programs name a loader, apart
		// from static ones, which are ET_EXEC.
		for _, p := range e.Progs {
			if p.Type == elf.PT_INTERP {
				return Linux
			}
		}
		if e.Type == elf.ET_EXEC {
			return Linux
		}
	}
	return ""
}

// Programs that ship next to a game and are not the game.
var helpers = []string{"unitycrashhandler", "crashpad", "crashreport", "crashhandler", "unins", "vc_redist", "vcredist",
	"dxsetup", "dxwebsetup", "ueprereqsetup", "notification_helper", "chrome-sandbox", "chrome_crashpad", "createdump", "oalinst"}

func isHelper(name string) bool {
	name = strings.ToLower(name)
	for _, h := range helpers {
		if strings.Contains(name, h) {
			return true
		}
	}
	return strings.HasSuffix(name, ".console.exe")
}

const maxDepth = 4

func findGame(dir string) (string, Kind, error) {
	type hit struct {
		path  string
		kind  Kind
		depth int
	}
	var hits []hit
	mac := false
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		depth := strings.Count(rel, string(filepath.Separator))
		if d.IsDir() {
			if strings.HasSuffix(d.Name(), ".app") {
				mac = true
				return filepath.SkipDir
			}
			if depth >= maxDepth || d.Name() == "__MACOSX" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || isHelper(d.Name()) {
			return nil
		}
		k := kindOf(p)
		if k == Web && !strings.EqualFold(d.Name(), "index.html") {
			k = ""
		}
		if k != "" {
			hits = append(hits, hit{p, k, depth})
		}
		return nil
	})
	if err != nil {
		return "", "", err
	}
	if len(hits) == 0 {
		if mac {
			return "", "", errors.New("this looks like a macOS build, which deadonboot cannot start")
		}
		return "", "", errors.New("found no game in there: no .exe, no Linux program and no index.html")
	}
	// A desktop build may carry web pages, so a program beats a page unless
	// the page is nearer the top. Then the build for this computer wins.
	rank := func(h hit) int {
		r := h.depth * 10
		switch {
		case h.kind == Web:
			r += 5
		case string(h.kind) != runtime.GOOS:
			r += 3
		}
		if strings.HasSuffix(strings.ToLower(h.path), ".sh") {
			r++
		}
		if hasPack(h.path) {
			r--
		}
		return r
	}
	sort.SliceStable(hits, func(i, j int) bool { return rank(hits[i]) < rank(hits[j]) })
	if len(hits) > 1 && rank(hits[0]) == rank(hits[1]) {
		var names []string
		for _, h := range hits {
			if rank(h) == rank(hits[0]) {
				rel, _ := filepath.Rel(dir, h.path)
				names = append(names, rel)
			}
		}
		return "", "", fmt.Errorf("found more than one program that could be the game; name the one to start: %s", strings.Join(names, ", "))
	}
	return hits[0].path, hits[0].kind, nil
}

func stem(path string) string { return strings.TrimSuffix(path, filepath.Ext(path)) }

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// hasPack says whether game data with the same name lies beside a program.
func hasPack(exe string) bool {
	return exists(stem(exe)+".pck") || exists(exe+".pck") || exists(stem(exe)+"_Data")
}

func (t *Target) findEngine() string {
	at := func(names ...string) bool {
		for _, n := range names {
			if m, _ := filepath.Glob(filepath.Join(globEscape(t.Dir), n)); len(m) > 0 {
				return true
			}
		}
		return false
	}
	if t.Kind == Web {
		switch {
		case at("*.pck", "*.audio.worklet.js"):
			return "Godot"
		case at("Build/*.loader.js", "Build/UnityLoader.js"):
			return "Unity"
		}
		return ""
	}
	switch {
	case at("UnityPlayer.dll", "UnityPlayer.so", "*_Data/globalgamemanagers", "*_Data/data.unity3d"):
		return "Unity"
	case at("*.pck") || tailIs(t.Exe, "GDPC"):
		return "Godot"
	case at("Engine/Binaries", "../../../Engine/Binaries"):
		return "Unreal"
	case at("love.dll", "liblove*.so", "lib/liblove*.so"):
		return "LÖVE"
	}
	return ""
}

func globEscape(s string) string {
	if runtime.GOOS == "windows" {
		return s // no escape exists there; a [ in the path only costs the engine name
	}
	return strings.NewReplacer(`\`, `\\`, `[`, `\[`, `*`, `\*`, `?`, `\?`).Replace(s)
}

func tailIs(path, want string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, len(want))
	if _, err := f.Seek(-int64(len(want)), io.SeekEnd); err != nil {
		return false
	}
	_, err = io.ReadFull(f, b)
	return err == nil && string(b) == want
}

// fallbackArgs asks an engine for its least demanding way to draw.
func (t *Target) fallbackArgs() []string {
	switch {
	case t.Kind == Web:
		return nil
	case t.Engine == "Godot":
		return []string{"--rendering-method", "gl_compatibility", "--rendering-driver", "opengl3"}
	case t.Engine == "Unity" && t.Kind == Windows:
		return []string{"-force-driver-type-warp"}
	}
	return nil
}

func unzip(path, dir string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("it holds a path that leaves its folder: %q", f.Name)
		}
		out := filepath.Join(dir, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(out, 0o755); err != nil {
				return err
			}
			continue
		}
		if !f.Mode().IsRegular() {
			continue // links could point anywhere
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := unzipOne(f, out); err != nil {
			return err
		}
	}
	return nil
}

func unzipOne(f *zip.File, out string) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644|f.Mode().Perm()&0o111)
	if err != nil {
		return err
	}
	if _, err = io.Copy(w, r); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}
