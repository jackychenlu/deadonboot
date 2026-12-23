// Command testgame is Gumdrop, a tiny original game that deadonboot's tests
// start. The file fault.txt beside it names the way in which it goes wrong.
package main

import (
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var (
	night = color.RGBA{24, 20, 46, 255}
	pink  = color.RGBA{255, 105, 160, 255}
	black = color.RGBA{0, 0, 0, 255}
	grey  = color.RGBA{128, 128, 128, 255}
)

func main() {
	here, _ := os.Executable()
	here = filepath.Dir(here)
	mode := "ok"
	if b, err := os.ReadFile(filepath.Join(here, "fault.txt")); err == nil {
		mode = strings.TrimSpace(string(b))
	}
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	fmt.Println("Gumdrop starts:", mode)
	switch mode {
	case "no-window":
		time.Sleep(time.Hour)
	case "no-graphics":
		fmt.Fprintln(os.Stderr, "Gumdrop: failed to create an OpenGL context")
		os.Exit(1)
	case "missing-file", "wrong-capitals":
		if _, err := os.Open(filepath.Join(here, "art", "hero.png")); err != nil {
			fmt.Fprintln(os.Stderr, `Could not open file "art/hero.png"`)
			os.Exit(1)
		}
	case "missing-file-goes-on":
		fmt.Fprintln(os.Stderr, "Failed to load image: art/cloud.png")
	case "someone-else":
		fmt.Fprintln(os.Stderr, `Cannot open file "C:\Users\mochi\Desktop\hero.png"`)
		os.Exit(1)
	case "no-settings-yet":
		fmt.Fprintln(os.Stderr, "Could not open settings.cfg, using defaults")
	case "launcher":
		c := exec.Command(os.Args[0], "ok")
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Start(); err != nil {
			panic(err)
		}
		return
	case "killed":
		p, _ := os.FindProcess(os.Getpid())
		p.Kill()
		time.Sleep(time.Hour)
	case "dialog":
		dialog("Gumdrop", "The candy store is closed.")
		return
	case "freeze":
		open(320, 240)
		fill(0, 0, 320, 240, pink)
		time.Sleep(time.Hour) // never answers its window again
	}
	const w, h = 640, 400
	open(w, h)
	start := time.Now()
	for i := 0; ; i++ {
		t := time.Since(start)
		switch {
		case mode == "black", mode == "slow" && t < 3*time.Second, mode == "blank-later" && t > 2*time.Second:
			fill(0, 0, w, h, black)
		case mode == "flat":
			fill(0, 0, w, h, grey)
		case mode == "tiny-text":
			fill(0, 0, w, h, black)
			fill(20, 20, 60, 8, pink) // about as many pixels as a short word
		default:
			fill(0, 0, w, h, night)
			x := 40 + i*3%(w-120)
			if mode == "still" {
				x = 40
			}
			fill(x, 160, 60, 60, pink)
		}
		pump()
		if t > time.Second {
			switch mode {
			case "crash":
				var candy *struct{ sugar int }
				candy.sugar++
			case "quit":
				return
			case "error-code":
				os.Exit(7)
			}
		}
		time.Sleep(16 * time.Millisecond)
	}
}
