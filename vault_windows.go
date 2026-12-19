package main

import (
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var advapi = syscall.NewLazyDLL("advapi32.dll")

type credential struct {
	flags, kind     uint32
	target, comment *uint16
	written         syscall.Filetime
	size            uint32
	blob            *byte
	persist, count  uint32
	attributes      uintptr
	alias, user     *uint16
}

func storeCredential(account, key string) bool {
	target := str("Atoe/" + account)
	if key == "" {
		r, _, err := advapi.NewProc("CredDeleteW").Call(uintptr(unsafe.Pointer(target)), 1, 0)
		return r != 0 || err == syscall.Errno(1168)
	}
	data := []byte(key)
	defer clear(data)
	c := credential{kind: 1, target: target, size: uint32(len(data)), blob: &data[0], persist: 2, user: str(account)}
	r, _, _ := advapi.NewProc("CredWriteW").Call(uintptr(unsafe.Pointer(&c)), 0)
	return r != 0
}
func readCredTarget(name string) string {
	target := str(name)
	var c *credential
	r, _, _ := advapi.NewProc("CredReadW").Call(uintptr(unsafe.Pointer(target)), 1, 0, uintptr(unsafe.Pointer(&c)))
	if r == 0 {
		return ""
	}
	defer advapi.NewProc("CredFree").Call(uintptr(unsafe.Pointer(c)))
	if c.size > 800 {
		return ""
	}
	return strings.TrimSpace(string(unsafe.Slice(c.blob, c.size)))
}

func loadCredential(account string) string {
	if val := readCredTarget("Atoe/" + account); val != "" {
		return val
	}
	// Migrate from older versions or environment variables without losing the token.
	for _, legacy := range []string{"Poepsik/" + account, "poepsik/" + account, account} {
		if val := readCredTarget(legacy); val != "" {
			_ = storeCredential(account, val)
			return val
		}
	}
	if account == "OpenRouter" {
		if val := strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY")); val != "" {
			_ = storeCredential(account, val)
			return val
		}
	}
	return ""
}
