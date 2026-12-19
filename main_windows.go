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
	defer memories.close()
	go ensureBundledRuntime()
	instance, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	c := class{icon: win("LoadIconW", instance, 1), fn: syscall.NewCallback(proc), instance: instance, background: 16, cursor: win("LoadCursorW", 0, 32512), name: str("AtoeStudio")}
	win("RegisterClassW", uintptr(unsafe.Pointer(&c)))
	window = win("CreateWindowExW", 0, uintptr(unsafe.Pointer(c.name)), uintptr(unsafe.Pointer(str("Atoe   /   Game studio"))), 0xca0000, 0x80000000, 0, 696, 666, 0, 0, instance, 0)
	if window == 0 {
		return
	}
	font, _, _ = syscall.NewLazyDLL("gdi32.dll").NewProc("CreateFontW").Call(23, 0, 0, 0, 500, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(str("Segoe UI"))))
	control(previous, "BUTTON", "◀", 65536, 24, 548, 84, 54)
	control(title, "STATIC", "", 0x201, 150, 12, 380, 54)
	control(nextGame, "BUTTON", "▶", 65536, 124, 548, 84, 54)
	control(create, "BUTTON", "+ New game", 65536, 24, 86, 630, 104)
	control(exitGame, "BUTTON", "‹ Exit", 65536, 24, 12, 116, 54)
	control(chat, "EDIT", "", 0xa00844, 24, 76, 630, 92)
	for i := 0; i < 4; i++ {
		control(slot0+i, "BUTTON", "", 65536, uintptr(24+324*(i%2)), uintptr(210+158*(i/2)), 306, 82)
	}
	control(talk, "BUTTON", "🎤   Talk", 65536, 24, 182, 400, 104)
	control(play, "BUTTON", "▶   Play", 65536, 438, 182, 216, 104)
	control(cancel, "BUTTON", "Cancel", 65536, 438, 182, 216, 104)
	control(status, "STATIC", "", 0x201, 16, 293, 646, 56)
	for _, art := range []struct {
		id         int
		x, y, size uintptr
	}{{mascot, 212, 230, 256}, {mascotSmall, 155, 4, 64}} {
		control(art.id, "STATIC", "", 3, art.x, art.y, art.size, art.size)
		icon := win("LoadImageW", instance, 1, 1, art.size, art.size, 0x8000)
		send(art.id, 0x170, icon, 0)
	}
	control(idea, "EDIT", "", 0xa11044, 24, 354, 630, 82)
	send(idea, 0xc5, 800, 0)
	control(optionA, "BUTTON", "", 65536, 24, 354, 306, 82)
	control(optionB, "BUTTON", "", 65536, 348, 354, 306, 82)
	control(skipChoice, "BUTTON", "Skip", 65536, 24, 452, 182, 76)
	control(delegateChoice, "BUTTON", "You pick!", 65536, 220, 452, 434, 76)
	control(undo, "BUTTON", "↶  Undo", 65536, 24, 452, 182, 76)
	control(apply, "BUTTON", "★   Make it!", 65536, 220, 452, 434, 76)
	control(publish, "BUTTON", "↑  Publish", 65536, 24, 548, 182, 54)
	control(settings, "BUTTON", "Settings", 65536, 456, 548, 198, 54)
	control(keyHint, "STATIC", "OpenRouter key", 0, 24, 12, 630, 36)
	control(secret, "EDIT", "", 0x8100a0, 24, 66, 540, 62)
	send(secret, 0xc5, 512, 0)
	maskKey(true)
	control(eye, "BUTTON", "👁", 65536, 576, 66, 78, 62)
	eyeProc = win("SetWindowLongPtrW", controls[eye], ^uintptr(3), syscall.NewCallback(eyeEvents))
	control(keyNote, "STATIC", "", 0, 24, 146, 630, 56)
	control(githubHint, "STATIC", "GitHub", 0, 24, 360, 630, 38)
	control(connect, "BUTTON", "Log in with GitHub", 65536, 24, 412, 630, 80)

	refresh()
	win("ShowWindow", window, 1)
	var m message
	for win("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0) > 0 {
		if win("IsDialogMessageW", window, uintptr(unsafe.Pointer(&m))) == 0 {
			win("TranslateMessage", uintptr(unsafe.Pointer(&m)))
			win("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
		}
	}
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
