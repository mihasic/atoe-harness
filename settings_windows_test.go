package main

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func TestWindowsReveal(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	window = win("CreateWindowExW", 0, uintptr(unsafe.Pointer(str("STATIC"))), 0, 0, 0, 0, 640, 180, 0, 0, instance, 0)
	if window == 0 {
		t.Fatal("no test window")
	}
	defer win("DestroyWindow", window)
	control(secret, "EDIT", "test", 0x8100a0, 0, 0, 540, 62)
	control(eye, "BUTTON", "eye", 65536, 550, 0, 78, 62)
	eyeProc = win("SetWindowLongPtrW", controls[eye], ^uintptr(3), syscall.NewCallback(eyeEvents))
	if eyeProc == 0 {
		t.Fatal("failed to attach eye button")
	}
	maskKey(true)
	check := func(expected uintptr) {
		if got := send(secret, 0xd2, 0, 0); got != expected {
			t.Fatalf("mask = %d, want %d", got, expected)
		}
	}
	check('*')
	send(eye, 0x201, 1, 1)
	check(0)
	send(eye, 0x202, 0, 1)
	check('*')
	send(eye, 0x100, 32, 0)
	check(0)
	send(eye, 0x8, 0, 0)
	check('*')
}
