package boot

import (
	"context"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// MachineError means that the check itself cannot run on this computer.
type MachineError struct{ Msg string }

func (e *MachineError) Error() string { return e.Msg }

// view is what the desktop shows of the game at one moment.
type view struct {
	img     *image.RGBA // nil without a window
	dialogs []string
	hung    bool
}

// stage is a place for a desktop game to run: one per operating system.
type stage interface {
	// command builds the process, with its environment.
	command(t *Target, args []string) *exec.Cmd
	started(cmd *exec.Cmd)
	look() view
	hand
	// alive says whether processes that the game started are still there.
	alive() bool
	stop()
	close()
}

const (
	tick      = 400 * time.Millisecond
	keepShots = 6
)

func runNative(ctx context.Context, t *Target, home string, o Options) (Machine, Run, error) {
	if err := os.MkdirAll(home, 0o755); err != nil {
		return Machine{}, Run{}, err
	}
	st, m, err := newStage(ctx, t, home)
	if err != nil {
		return m, Run{}, err
	}
	defer st.close()

	var r Run
	args := append([]string{}, o.Args...)
	if t.Engine == "Unity" {
		args = append(args, "-logFile", "-") // Unity's log otherwise goes to a file of its own
	}
	cmd := st.command(t, args)
	r.Command = append([]string{filepath.Base(t.Exe)}, args...)
	if t.NoExec && t.tmp == "" {
		r.Failed = "permission denied"
		return m, r, nil
	}
	// A plain file, not a pipe: a launcher may end while the game it started
	// keeps writing.
	logPath := filepath.Join(home, "output.txt")
	out, err := os.Create(logPath)
	if err != nil {
		return m, r, err
	}
	defer out.Close()
	cmd.Stdout, cmd.Stderr = out, out
	began := time.Now()
	if err := cmd.Start(); err != nil {
		r.Failed = err.Error()
		return m, r, nil
	}
	st.started(cmd)
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	defer func() {
		st.stop()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}()

	var player *player
	defer func() { player.stop() }()
	var hungSince time.Duration
	var before *image.RGBA
	clock := time.NewTicker(tick)
	defer clock.Stop()
watch:
	for {
		select {
		case <-ctx.Done():
			break watch
		case <-clock.C:
		}
		ended := false
		select {
		case <-done:
			ended = true
		default:
		}
		v := st.look()
		now := time.Since(began)
		player.update(&r)
		if ended && v.img == nil && (cmd.ProcessState.ExitCode() != 0 || !st.alive()) {
			r.Exited, r.ExitAt = true, now
			r.ExitCode, r.Signal = exitOf(cmd.ProcessState)
			r.Dialogs = v.dialogs
			break
		}
		if v.img != nil {
			if !r.Window {
				r.Window, r.WindowAt = true, now
				o.Say("window")
			}
			s := look(v.img, before)
			s.At, s.After = now, r.lastStep()
			before = v.img
			r.Shots = append(r.Shots, s)
			if len(r.Shots)%(8*keepShots) == 0 {
				thin(r.Shots, 4*keepShots)
			}
		}
		if !v.hung {
			hungSince = 0
		} else if hungSince == 0 {
			hungSince = now
		}
		r.Hung = hungSince != 0 && now-hungSince >= 5*time.Second
		r.Dialogs = v.dialogs
		limit := o.Wait
		if r.Window {
			limit = r.WindowAt + o.Watch
			// A black or busy window may still be loading.
			busy := r.Shots[len(r.Shots)-1].Blank || hungSince != 0
			if busy {
				limit = max(limit, o.Wait)
			}
			limit = player.limit(limit, o, &r, busy)
		}
		if now >= limit {
			if player != nil || !r.ready(o) {
				break
			}
			o.Say("play")
			r.LogBefore = readSome(logPath)
			player = startPlaying(ctx, st, o.Steps, began)
		}
	}
	player.stop()
	player.update(&r)
	r.Took = time.Since(began)
	thin(r.Shots, keepShots)
	st.stop()
	r.Log = gatherLogs(logPath, home, t.Dir, began)
	return m, r, nil
}

// gatherLogs reads what the game printed, then the log files that it wrote.
func gatherLogs(out, home, dir string, since time.Time) string {
	var b strings.Builder
	b.WriteString(readSome(out))
	left := 8
	for _, root := range []string{home, dir} {
		base := strings.Count(root, string(filepath.Separator))
		filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || left == 0 {
				return nil
			}
			if d.IsDir() {
				if strings.Count(p, string(filepath.Separator))-base > 9 || d.Name() == "windows" && strings.Contains(p, "drive_c") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.EqualFold(filepath.Ext(p), ".log") {
				return nil
			}
			if info, err := d.Info(); err == nil && info.Mode().IsRegular() && info.ModTime().After(since.Add(-time.Second)) && info.Size() > 0 {
				left--
				b.WriteString("\n--- " + d.Name() + " ---\n" + readSome(p))
			}
			return nil
		})
	}
	return strings.ToValidUTF8(strings.ReplaceAll(b.String(), "\r\n", "\n"), "?")
}

// readSome returns the start and the end of a long file.
func readSome(path string) string {
	const head, tail = 200 << 10, 600 << 10
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return ""
	}
	if info.Size() <= head+tail {
		b, _ := io.ReadAll(f)
		return string(b)
	}
	a, z := make([]byte, head), make([]byte, tail)
	n, _ := f.ReadAt(a, 0)
	k, _ := f.ReadAt(z, info.Size()-tail)
	return string(a[:n]) + "\n[… cut …]\n" + string(z[:k])
}
