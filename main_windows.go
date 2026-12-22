package main

import (
	"syscall"
	"unsafe"
)

var ui = syscall.NewLazyDLL("user32.dll")

//go:uintptrescapes
func win(name string, args ...uintptr) uintptr { r, _, _ := ui.NewProc(name).Call(args...); return r }
func str(s string) *uint16                     { p, _ := syscall.UTF16PtrFromString(s); return p }

func showStartupError(message string) {
	win("MessageBoxW", 0, uintptr(unsafe.Pointer(str(message))), uintptr(unsafe.Pointer(str("Atoe"))), 16)
}

func openURL(url string) bool {
	r, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(str("open"))), uintptr(unsafe.Pointer(str(url))), 0, 0, 1)
	return r > 32
}
