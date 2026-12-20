package main

import (
	"runtime"
	"unicode/utf16"

	"strings"
	"syscall"
	"unsafe"
)

var ui = syscall.NewLazyDLL("user32.dll")

//go:uintptrescapes
func win(name string, args ...uintptr) uintptr { r, _, _ := ui.NewProc(name).Call(args...); return r }
func str(s string) *uint16                     { p, _ := syscall.UTF16PtrFromString(s); return p }

type class struct {
	style                              uint32
	fn                                 uintptr
	extra, windowExtra                 int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
}
type message struct {
	window  uintptr
	id      uint32
	w, l    uintptr
	time    uint32
	x, y    int32
	private uint32
}

var window, instance, font uintptr
var controls = map[int]uintptr{}

//go:uintptrescapes
func send(id int, msg, w, l uintptr) uintptr { return win("SendMessageW", controls[id], msg, w, l) }
func label(id int, s string) {
	if id == status {
		show(status, s != "")
	}
	if id == chat {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	win("SetWindowTextW", controls[id], uintptr(unsafe.Pointer(str(s))))
	if id == chat {
		n := uintptr(len(utf16.Encode([]rune(s))))
		send(chat, 0xb1, n, n)
		send(chat, 0xb7, 0, 0)
	}
}
func read(id int) string {
	var buf [801]uint16
	win("GetWindowTextW", controls[id], uintptr(unsafe.Pointer(&buf[0])), 801)
	return strings.TrimSpace(syscall.UTF16ToString(buf[:]))
}
func control(id int, kind, text string, style, x, y, w, h uintptr) {
	handle := win("CreateWindowExW", 0, uintptr(unsafe.Pointer(str(kind))), uintptr(unsafe.Pointer(str(text))), 0x50000000|style, x, y, w, h, window, uintptr(id), instance, 0)
	controls[id] = handle
	send(id, 0x30, font, 1)
}
func busy(on bool) {
	var enabled uintptr = 1
	if on {
		enabled = 0
	}
	for _, id := range []int{previous, nextGame, exitGame, publish, settings, create, play, talk, idea, apply, undo, secret, eye} {
		win("EnableWindow", controls[id], enabled)
	}
	win("ShowWindow", controls[cancel], 0)
	if !preferences && selected >= 0 {
		win("ShowWindow", controls[play], 5)
	}
	if len(library) == 1 {
		win("EnableWindow", controls[previous], 0)
		win("EnableWindow", controls[nextGame], 0)
	}
	if !on && selected >= 0 && len(library[selected].History) == 1 {
		win("EnableWindow", controls[undo], 0)
	}
}
func proc(hwnd, msg, w, l uintptr) uintptr {
	switch msg {
	case 0x10:
		flushKey()
		return win("DefWindowProcW", hwnd, msg, w, l)
	case 0x1c:
		if w == 0 {
			maskKey(true)
		}
		return win("DefWindowProcW", hwnd, msg, w, l)
	case 0x111:
		if int(w&65535) == secret && w>>16 == 0x300 {
			keyEdited()
			return 0
		}
		if l != 0 && w>>16 == 0 {
			action(int(w & 65535))
		}
	case 0x113:
		if recorder.handle != 0 {
			action(talk)
		}
	case done:
		finish()
	case 2:
		recorder.stop()
		if closePreview != nil {
			closePreview()
		}
		win("PostQuitMessage", 0)
	default:
		return win("DefWindowProcW", hwnd, msg, w, l)
	}
	return 0
}
func main() {
	runtime.LockOSThread()
	if initLibrary() != nil {
		win("MessageBoxW", 0, uintptr(unsafe.Pointer(str("Could not read games.json. Your games have been left untouched."))), uintptr(unsafe.Pointer(str("Atoe"))), 16)
		return
	}
	var restartExe string
	defer func() {
		memories.close()
		if restartExe != "" {
			_ = startExecutable(restartExe)
		}
	}()
	cleanupOldExecutable()
	go ensureBundledRuntime()
	go checkForUpdate()
	srv, err := newStudioServer()
	if err != nil {
		win("MessageBoxW", 0, uintptr(unsafe.Pointer(str("Could not start Atoe Studio."))), uintptr(unsafe.Pointer(str("Atoe"))), 16)
		return
	}
	defer srv.stop()
	launchStudioWindow(srv)
	srv.mu.Lock()
	restartExe = srv.restartPath
	srv.mu.Unlock()
}

func openURL(url string) bool {
	r, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(window, uintptr(unsafe.Pointer(str("open"))), uintptr(unsafe.Pointer(str(url))), 0, 0, 1)
	return r > 32
}

func show(id int, on bool) {
	if on {
		win("ShowWindow", controls[id], 5)
	} else {
		win("ShowWindow", controls[id], 0)
	}
}
func notifyDone() { win("PostMessageW", window, done, 0, 0) }

func enableStop() {
	win("ShowWindow", controls[play], 0)
	win("ShowWindow", controls[cancel], 5)
	win("EnableWindow", controls[talk], 1)
}

func startTimer() { win("SetTimer", window, 1, 20000, 0) }

func stopTimer() { win("KillTimer", window, 1) }

func confirm(title, text string) bool {
	return win("MessageBoxW", window, uintptr(unsafe.Pointer(str(text))), uintptr(unsafe.Pointer(str(title))), 0x134) == 6
}

var eyeProc uintptr

func maskKey(mask bool) {
	var char uintptr
	if mask {
		char = '*'
	}
	send(secret, 0xcc, char, 0)
	win("InvalidateRect", controls[secret], 0, 1)
}
func eyeEvents(hwnd, msg, w, l uintptr) uintptr {
	switch msg {
	case 0x201:
		maskKey(false)
	case 0x100:
		if w == 32 {
			maskKey(false)
		}
	case 0x202, 0x101, 0x215, 0x1f, 0x8, 0x18:
		maskKey(true)
	}
	return win("CallWindowProcW", eyeProc, hwnd, msg, w, l)
}
