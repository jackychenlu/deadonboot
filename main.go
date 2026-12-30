// Command deadonboot starts a packaged game and says whether it boots.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackychenlu/deadonboot/internal/boot"
	"github.com/jackychenlu/deadonboot/internal/report"
)

const version = "0.1.0"

const usage = `deadonboot starts a packaged game, looks at it and says whether it boots.

  deadonboot [options] <build> [-- arguments for the game]

<build> is a folder, a .zip, a program or an index.html.

Options:
  --out DIR        where the report goes (default: deadonboot-report)
  --control BUILD  a build that is known to work. When yours fails, this one is
                   started too, to see whether the computer is the reason
  --play STEPS     what to press once the game has started, for example
                   "enter, wait 2s, click 50% 70%, hold right 2s"
  --watch 10s      how long to watch once there is a picture, and once more
                   after the last step
  --wait 45s       how long a picture may take to appear
  --strict         warnings fail the build too
  --json           print the result as JSON
  --lang en|zh-TW  language of the report
  --version        print the version

Exit code: 0 it boots, 1 the build is broken, 3 cannot tell because this
computer may be the reason, 2 wrong usage.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errs io.Writer) int {
	var gameArgs []string
	for i, a := range args {
		if a == "--" {
			args, gameArgs = args[:i], args[i+1:]
			break
		}
	}
	f := flag.NewFlagSet("deadonboot", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	dir := f.String("out", "deadonboot-report", "")
	control := f.String("control", "", "")
	play := f.String("play", "", "")
	watch := f.Duration("watch", 10*time.Second, "")
	wait := f.Duration("wait", 45*time.Second, "")
	strict := f.Bool("strict", false, "")
	asJSON := f.Bool("json", false, "")
	lang := f.String("lang", defaultLang(), "")
	showVersion := f.Bool("version", false, "")

	fail := func(code int, format string, a ...any) int {
		fmt.Fprintf(errs, "deadonboot: "+format+"\n", a...)
		return code
	}
	// Options may stand before or after the build.
	var builds []string
	for rest := args; ; {
		if err := f.Parse(rest); errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(out, usage)
			return 0
		} else if err != nil {
			return fail(2, "%v\nTry deadonboot --help", err)
		}
		if f.NArg() == 0 {
			break
		}
		builds = append(builds, f.Arg(0))
		rest = f.Args()[1:]
	}
	if *showVersion {
		fmt.Fprintln(out, "deadonboot", version)
		return 0
	}
	l := report.Lang(*lang)
	switch {
	case len(builds) == 0:
		fmt.Fprint(errs, usage)
		return 2
	case len(builds) > 1:
		return fail(2, "name one build, not %d. Arguments for the game go after --", len(builds))
	case l != report.English && l != report.Chinese:
		return fail(2, "--lang is en or zh-TW")
	case *watch < time.Second || *wait < time.Second:
		return fail(2, "--watch and --wait are at least 1s")
	}

	var steps []boot.Step
	played := false
	f.Visit(func(o *flag.Flag) { played = played || o.Name == "play" })
	if played {
		var err error
		if steps, err = boot.ParseSteps(*play); err != nil {
			return fail(2, "%v", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	r, err := boot.Check(ctx, builds[0], boot.Options{Args: gameArgs, Watch: *watch, Wait: *wait, Strict: *strict, Control: *control, Steps: steps,
		Say: func(s string) { fmt.Fprintln(errs, progress[s][l]) }})
	var machine *boot.MachineError
	switch {
	case ctx.Err() != nil:
		return fail(130, "stopped")
	case errors.As(err, &machine):
		return fail(3, "%v", err)
	case err != nil:
		return fail(2, "%v", err)
	}
	if err := report.Write(*dir, l, r); err != nil {
		return fail(2, "cannot write the report: %v", err)
	}
	if *asJSON {
		raw, err := report.JSON(r)
		if err != nil {
			return fail(2, "%v", err)
		}
		out.Write(raw)
	} else {
		fmt.Fprintf(out, "%s\n%s/report.html\n", report.Text(l, r), strings.TrimRight(*dir, `/\`))
	}
	return map[boot.Verdict]int{boot.Boots: 0, boot.Broken: 1, boot.CannotTell: 3}[r.Verdict]
}

var progress = map[string]map[report.Lang]string{
	"start":    {report.English: "Starting the game…", report.Chinese: "啟動遊戲…"},
	"window":   {report.English: "It opened. Watching…", report.Chinese: "打開了，觀察中…"},
	"play":     {report.English: "It started. Playing the steps…", report.Chinese: "啟動成功，照著操作…"},
	"fallback": {report.English: "Trying once more with simpler graphics…", report.Chinese: "改用比較簡單的繪圖方式再試一次…"},
	"control":  {report.English: "Starting the build that is known to work…", report.Chinese: "啟動確定能跑的版本來對照…"},
}

func defaultLang() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			if strings.HasPrefix(v, "zh_TW") || strings.HasPrefix(v, "zh_HK") {
				return "zh-TW"
			}
			return "en"
		}
	}
	return "en"
}
