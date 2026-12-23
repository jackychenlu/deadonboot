package boot

import (
	"archive/zip"
	"debug/elf"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// program writes the smallest file that counts as a program.
func program(t *testing.T, path string, k Kind) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	var data []byte
	switch k {
	case Windows:
		data = []byte("MZ and nothing else")
	case Linux:
		h := elf.Header64{Type: uint16(elf.ET_EXEC), Machine: uint16(elf.EM_X86_64), Version: 1, Ehsize: 64, Phentsize: 56, Shentsize: 64}
		copy(h.Ident[:], elf.ELFMAG)
		h.Ident[elf.EI_CLASS], h.Ident[elf.EI_DATA], h.Ident[elf.EI_VERSION] = 2, 1, 1
		data, _ = binary.Append(nil, binary.LittleEndian, h)
	}
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestFindGame(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]Kind
		want  string
		fails string
	}{
		{"one program", map[string]Kind{"Gumdrop.exe": Windows}, "Gumdrop.exe", ""},
		{"helpers beside it", map[string]Kind{"Gumdrop.exe": Windows, "UnityCrashHandler64.exe": Windows, "unins000.exe": Windows, "Gumdrop.console.exe": Windows}, "Gumdrop.exe", ""},
		{"in a folder", map[string]Kind{"Gumdrop 1.0/Gumdrop.exe": Windows, "readme.txt": ""}, "Gumdrop 1.0/Gumdrop.exe", ""},
		{"web", map[string]Kind{"index.html": "", "credits.html": ""}, "index.html", ""},
		{"desktop game with a web page inside", map[string]Kind{"game.exe": Windows, "manual/index.html": ""}, "game.exe", ""},
		{"both systems", map[string]Kind{"gumdrop.exe": Windows, "gumdrop": Linux}, map[string]string{"windows": "gumdrop.exe"}[runtime.GOOS] + map[string]string{"linux": "gumdrop"}[runtime.GOOS], ""},
		{"two games", map[string]Kind{"a.exe": Windows, "b.exe": Windows}, "", "more than one program"},
		{"two programs, one with data", map[string]Kind{"tool.exe": Windows, "gumdrop.exe": Windows, "gumdrop.pck": ""}, "gumdrop.exe", ""},
		{"nothing", map[string]Kind{"readme.txt": ""}, "", "found no game"},
		{"macOS", map[string]Kind{"Gumdrop.app/Contents/MacOS/gumdrop": ""}, "", "macOS"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.name == "both systems" && c.want == "" {
				t.Skip("no desktop builds here")
			}
			dir := t.TempDir()
			for f, k := range c.files {
				program(t, filepath.Join(dir, f), k)
			}
			tg, err := Open(dir)
			if c.fails != "" {
				if err == nil || !strings.Contains(err.Error(), c.fails) {
					t.Fatalf("got %v, want an error with %q", err, c.fails)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if rel, _ := filepath.Rel(dir, tg.Exe); filepath.ToSlash(rel) != c.want {
				t.Errorf("chose %s, want %s", rel, c.want)
			}
		})
	}
}

func TestEngine(t *testing.T) {
	for want, files := range map[string][]string{
		"Godot": {"g.exe", "g.pck"}, "Unity": {"g.exe", "UnityPlayer.dll", "g_Data/globalgamemanagers"},
		"Unreal": {"g.exe", "Engine/Binaries/x"}, "LÖVE": {"g.exe", "love.dll"}, "": {"g.exe"},
	} {
		dir := t.TempDir()
		for _, f := range files {
			k := Kind("")
			if f == "g.exe" {
				k = Windows
			}
			program(t, filepath.Join(dir, f), k)
		}
		tg, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		if tg.Engine != want {
			t.Errorf("%v: got %q, want %q", files, tg.Engine, want)
		}
	}
}

func TestUnityWithoutItsData(t *testing.T) {
	dir := t.TempDir()
	program(t, filepath.Join(dir, "Gumdrop.exe"), Windows)
	program(t, filepath.Join(dir, "UnityPlayer.dll"), "")
	tg, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f := tg.Inspect(); !has(f, "missing-companion") {
		t.Errorf("got %v", f)
	}
}

func zipOf(t *testing.T, mode os.FileMode, name string, data []byte) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "gumdrop.zip")
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	h := &zip.FileHeader{Name: name}
	h.SetMode(mode)
	w, err := z.CreateHeader(h)
	if err != nil {
		t.Fatal(err)
	}
	w.Write(data)
	z.Close()
	return out
}

func TestZip(t *testing.T) {
	src := filepath.Join(t.TempDir(), "gumdrop")
	program(t, src, Linux)
	data, _ := os.ReadFile(src)
	tg, err := Open(zipOf(t, 0o644, "Gumdrop/gumdrop", data))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && !has(tg.Inspect(), "not-executable") {
		t.Error("the lost execute permission was not reported")
	}
	tg.Close()
	if exists(tg.tmp) {
		t.Error("the unpacked copy is still there")
	}
}

func TestZipCannotLeaveItsFolder(t *testing.T) {
	for _, name := range []string{"../evil.exe", `..\evil.exe`, "/evil.exe"} {
		if _, err := Open(zipOf(t, 0o644, name, []byte("MZ.."))); err == nil || !strings.Contains(err.Error(), "leaves its folder") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
