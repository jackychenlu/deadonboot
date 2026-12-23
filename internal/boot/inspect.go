package boot

import (
	"debug/elf"
	"debug/pe"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// Inspect looks for missing parts without starting anything.
func (t *Target) Inspect() []Finding {
	var out []Finding
	if t.NoExec {
		f := Finding{Code: "not-executable", Blame: Game, Detail: []string{filepath.Base(t.Exe)}}
		if t.tmp != "" {
			f.Blame = Warn // unpacked and put right, so the rest can be checked
		}
		out = append(out, f)
	}
	if t.Engine == "Unity" && t.Kind != Web {
		data := stem(t.Exe) + "_Data"
		if !exists(data) {
			out = append(out, Finding{Code: "missing-companion", Blame: Game, Detail: []string{filepath.Base(data)}})
		}
	}
	var lost []string
	switch t.Kind {
	case Linux:
		lost = elfMissing(t.Exe)
	case Windows:
		lost = peMissing(t.Exe)
	}
	var theirs, system []string
	for _, l := range lost {
		if isSystemLib(t.Kind, l) {
			system = append(system, l)
		} else {
			theirs = append(theirs, l)
		}
	}
	if len(theirs) > 0 {
		out = append(out, Finding{Code: "missing-library", Blame: Game, Detail: theirs})
	}
	if len(system) > 0 {
		out = append(out, Finding{Code: "missing-system-library", Blame: This, Detail: system})
	}
	return out
}

// Libraries that a game may expect to find on a player's computer. Everything
// else has to come with the game.
var (
	linuxSystem = regexp.MustCompile(`^(ld-linux.*|lib(c|m|dl|rt|pthread|util|resolv|gcc_s|stdc\+\+|z|GL|GLX|EGL|GLESv2|GLESv1_CM|OpenGL|GLU|GLdispatch|vulkan|drm|gbm|asound|pulse|pulse-simple|pipewire-0\.3|jack|udev|dbus-1|fontconfig|freetype|expat|uuid|xkbcommon|xkbcommon-x11|glib-2\.0|gobject-2\.0|gio-2\.0|gtk-3|gdk-3|gtk-x11-2\.0|gdk-x11-2\.0|atomic)|libX.*|libxcb.*|libwayland-.*)\.so(\..*)?$`)

	windowsSystem = regexp.MustCompile(`(?i)^(api-ms-win-.*|ext-ms-.*|kernel32|kernelbase|ntdll|user32|gdi32|gdiplus|advapi32|shell32|shlwapi|ole32|oleaut32|comctl32|comdlg32|winmm|ws2_32|wsock32|version|imm32|setupapi|hid|dwmapi|uxtheme|crypt32|bcrypt|secur32|iphlpapi|dbghelp|psapi|userenv|winhttp|wininet|msvcrt|ucrtbase|avrt|cfgmgr32|powrprof|propsys|opengl32|glu32|vulkan-1|d3d9|d3d10|d3d11|d3d12|dxgi|d2d1|dwrite|dcomp|dsound|dinput8|dinput|xinput1_4|xinput9_1_0|xaudio2_9|mf|mfplat|mfreadwrite|mfcore|evr|avifil32|msacm32|ddraw|wintrust|netapi32|rpcrt4|winspool)\.(dll|drv)$`)
)

func isSystemLib(k Kind, name string) bool {
	if k == Windows {
		return windowsSystem.MatchString(name)
	}
	return linuxSystem.MatchString(name)
}

// elfMissing follows the libraries a Linux program is linked to, the way the
// loader does, and returns those that are not there.
func elfMissing(exe string) []string {
	if runtime.GOOS != "linux" {
		return nil
	}
	if f, err := elf.Open(exe); err != nil {
		return nil // a script
	} else {
		native := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}[runtime.GOARCH]
		same := f.Machine == native && f.Class == elf.ELFCLASS64
		f.Close()
		if !same {
			return nil // starting it says so more clearly
		}
	}
	system := ldCache()
	gameDir := filepath.Dir(exe)
	lost := map[string]bool{}
	seen := map[string]bool{}
	queue := []string{exe}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		f, err := elf.Open(at)
		if err != nil {
			continue
		}
		libs, _ := f.ImportedLibraries()
		var dirs []string
		for _, tag := range []elf.DynTag{elf.DT_RPATH, elf.DT_RUNPATH} {
			paths, _ := f.DynString(tag)
			for _, p := range paths {
				for _, d := range strings.Split(p, ":") {
					d = strings.NewReplacer("${ORIGIN}", filepath.Dir(at), "$ORIGIN", filepath.Dir(at)).Replace(d)
					dirs = append(dirs, d)
				}
			}
		}
		f.Close()
	next:
		for _, l := range libs {
			for _, d := range dirs {
				if p := filepath.Join(d, l); exists(p) {
					if !seen[p] && strings.HasPrefix(p, gameDir) {
						queue = append(queue, p)
					}
					seen[p] = true
					continue next
				}
			}
			if !system[l] && !strings.HasPrefix(l, "ld-linux") {
				lost[l] = true
			}
		}
	}
	return keys(lost)
}

func ldCache() map[string]bool {
	have := map[string]bool{}
	for _, bin := range []string{"ldconfig", "/sbin/ldconfig", "/usr/sbin/ldconfig"} {
		out, err := exec.Command(bin, "-p").Output()
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(out), "\n") {
			if name, _, ok := strings.Cut(strings.TrimSpace(line), " ("); ok {
				have[name] = true
			}
		}
		break
	}
	for _, g := range []string{"/lib/*.so*", "/usr/lib/*.so*", "/lib64/*.so*", "/usr/lib64/*.so*", "/lib/*-linux-gnu/*.so*", "/usr/lib/*-linux-gnu/*.so*"} {
		m, _ := filepath.Glob(g)
		for _, p := range m {
			have[filepath.Base(p)] = true
		}
	}
	return have
}

// peMissing does the same for a Windows program.
func peMissing(exe string) []string {
	system := systemDLLs()
	if len(system) == 0 {
		return nil
	}
	local := map[string]string{}
	entries, _ := os.ReadDir(filepath.Dir(exe))
	for _, e := range entries {
		local[strings.ToLower(e.Name())] = filepath.Join(filepath.Dir(exe), e.Name())
	}
	lost := map[string]bool{}
	seen := map[string]bool{}
	queue := []string{exe}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for _, l := range peImports(at) {
			low := strings.ToLower(l)
			if seen[low] {
				continue
			}
			seen[low] = true
			if p, ok := local[low]; ok {
				queue = append(queue, p)
			} else if !system[low] && !strings.HasPrefix(low, "api-ms-win-") && !strings.HasPrefix(low, "ext-ms-") {
				lost[l] = true
			}
		}
	}
	return keys(lost)
}

func peImports(path string) []string {
	f, err := pe.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	// debug/pe leaves ImportedLibraries empty; the symbols name their file.
	syms, _ := f.ImportedSymbols()
	set := map[string]bool{}
	for _, s := range syms {
		if i := strings.LastIndex(s, ":"); i >= 0 {
			set[s[i+1:]] = true
		}
	}
	return keys(set)
}

func systemDLLs() map[string]bool {
	var dirs []string
	if runtime.GOOS == "windows" {
		dirs = []string{filepath.Join(os.Getenv("SystemRoot"), "System32")}
	} else {
		dirs, _ = filepath.Glob("/usr/lib/*/wine/x86_64-windows")
		for _, d := range []string{"/opt/wine-stable/lib64/wine/x86_64-windows", "/opt/wine-staging/lib64/wine/x86_64-windows",
			"/opt/wine-devel/lib64/wine/x86_64-windows", "/usr/lib64/wine/x86_64-windows", "/usr/lib/wine/x86_64-windows"} {
			if exists(d) {
				dirs = append(dirs, d)
			}
		}
	}
	have := map[string]bool{}
	for _, d := range dirs {
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			have[strings.ToLower(e.Name())] = true
		}
	}
	return have
}

func keys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// explainMissing looks for the reason a file was not found: a name that
// differs only in capitals, or a path from someone else's computer.
func (t *Target) explainMissing(name string) string {
	clean := strings.ReplaceAll(strings.TrimPrefix(strings.TrimPrefix(name, "res://"), "./"), `\`, "/")
	if m := regexp.MustCompile(`^([A-Za-z]:/(Users|Documents and Settings)/|/home/|/Users/)`).FindString(clean); m != "" && !strings.HasPrefix(clean, filepath.ToSlash(t.Dir)) {
		return "elsewhere"
	}
	clean = strings.TrimPrefix(clean, filepath.ToSlash(t.Dir)+"/")
	clean = strings.TrimPrefix(clean, "/")
	found, n := "", 0
	filepath.WalkDir(t.Dir, func(p string, d fs.DirEntry, err error) error {
		if n++; err != nil || n > 50000 {
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(t.Dir, p)
		rel = filepath.ToSlash(rel)
		if rel != clean && strings.EqualFold(rel, clean) {
			found = rel
			return filepath.SkipAll
		}
		return nil
	})
	return found
}
