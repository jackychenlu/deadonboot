package main

import (
	"fmt"
	"image/color"
	"os"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

var (
	x      *xgb.Conn
	window xproto.Window
	pen    xproto.Gcontext
)

func open(w, h int) {
	var err error
	if x, err = xgb.NewConn(); err != nil {
		fmt.Fprintln(os.Stderr, "no display:", err)
		os.Exit(1)
	}
	screen := xproto.Setup(x).DefaultScreen(x)
	window, _ = xproto.NewWindowId(x)
	xproto.CreateWindow(x, screen.RootDepth, window, screen.Root, 0, 0, uint16(w), uint16(h), 0, xproto.WindowClassInputOutput, screen.RootVisual, 0, nil)
	pen, _ = xproto.NewGcontextId(x)
	xproto.CreateGC(x, pen, xproto.Drawable(window), 0, nil)
	xproto.MapWindow(x, window)
}

func fill(left, top, w, h int, c color.RGBA) {
	xproto.ChangeGC(x, pen, xproto.GcForeground, []uint32{uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)})
	xproto.PolyFillRectangle(x, xproto.Drawable(window), pen, []xproto.Rectangle{{X: int16(left), Y: int16(top), Width: uint16(w), Height: uint16(h)}})
}

func pump() {}

func dialog(title, text string) { fmt.Println(title, text) }
