package main

import (
	"image/color"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")

	registerClass = user32.NewProc("RegisterClassExW")
	createWindow  = user32.NewProc("CreateWindowExW")
	defWindowProc = user32.NewProc("DefWindowProcW")
	peekMessage   = user32.NewProc("PeekMessageW")
	dispatch      = user32.NewProc("DispatchMessageW")
	getDC         = user32.NewProc("GetDC")
	fillRect      = user32.NewProc("FillRect")
	messageBox    = user32.NewProc("MessageBoxW")
	solidBrush    = gdi32.NewProc("CreateSolidBrush")
	deleteObject  = gdi32.NewProc("DeleteObject")
	flush         = gdi32.NewProc("GdiFlush")

	dc uintptr
)

func init() { runtime.LockOSThread() }

type class struct {
	Size, Style            uint32
	Proc                   uintptr
	ClsExtra, WndExtra     int32
	Instance, Icon, Cursor uintptr
	Background             uintptr
	Menu, Name             *uint16
	SmallIcon              uintptr
}

func open(w, h int) {
	name, _ := windows.UTF16PtrFromString("Gumdrop")
	c := class{Proc: windows.NewCallback(proc), Name: name}
	c.Size = uint32(unsafe.Sizeof(c))
	registerClass.Call(uintptr(unsafe.Pointer(&c)))
	const popup, visible = 0x80000000, 0x10000000
	hwnd, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), popup|visible, 0, 0, uintptr(w), uintptr(h), 0, 0, 0, 0)
	if hwnd == 0 {
		panic(err)
	}
	dc, _, _ = getDC.Call(hwnd)
}

func proc(h, msg, w, l uintptr) uintptr {
	const keyDown, keyUp, buttonDown = 0x100, 0x101, 0x201
	switch {
	case msg == buttonDown:
		clicked, clickX, clickY = true, int(int16(l)), int(int16(l>>16))
	case (msg == keyDown || msg == keyUp) && w == 0x0D:
		enterDown = msg == keyDown
	case (msg == keyDown || msg == keyUp) && w == 0x27:
		rightDown = msg == keyDown
	}
	r, _, _ := defWindowProc.Call(h, msg, w, l)
	return r
}

func fill(left, top, w, h int, c color.RGBA) {
	brush, _, _ := solidBrush.Call(uintptr(c.R) | uintptr(c.G)<<8 | uintptr(c.B)<<16)
	r := [4]int32{int32(left), int32(top), int32(left + w), int32(top + h)}
	fillRect.Call(dc, uintptr(unsafe.Pointer(&r)), brush)
	deleteObject.Call(brush)
}

func pump() {
	flush.Call()
	var msg [64]byte
	for {
		if got, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1); got == 0 {
			return
		}
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func dialog(title, text string) {
	a, _ := windows.UTF16PtrFromString(text)
	b, _ := windows.UTF16PtrFromString(title)
	messageBox.Call(0, uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), 0x10)
}
