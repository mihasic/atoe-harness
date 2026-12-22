package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Security -framework Cocoa -framework AVFoundation -framework AudioToolbox
#include <stdlib.h>
int storeSecret(const char *account,const char *text);
char *loadSecret(const char *account);
void startupError(const char *);
int beginAudio(void);
int endAudio(void *buf);
*/
import "C"
import (
	"os"
	"os/exec"
	"path/filepath"
	"unsafe"
)

func findAppBrowser() string {
	dirs := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	for _, dir := range dirs {
		for _, name := range []string{"Microsoft Edge", "Google Chrome", "Chromium"} {
			p := filepath.Join(dir, name+".app", "Contents", "MacOS", name)
			if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
				return p
			}
		}
	}
	return ""
}

func showStartupError(message string) {
	p := C.CString(message)
	defer C.free(unsafe.Pointer(p))
	C.startupError(p)
}

func openURL(url string) bool { return exec.Command("/usr/bin/open", url).Run() == nil }

type mic struct{ handle int }

func (m *mic) start() bool { m.handle = int(C.beginAudio()); return m.handle != 0 }
func (m *mic) stop() []byte {
	m.handle = 0
	buf := make([]byte, 640000)
	n := C.endAudio(unsafe.Pointer(&buf[0]))
	return buf[:int(n)]
}
func storeCredential(account, key string) bool {
	a := C.CString(account)
	defer C.free(unsafe.Pointer(a))
	p := C.CString(key)
	defer C.free(unsafe.Pointer(p))
	return C.storeSecret(a, p) != 0
}
func loadCredential(account string) string {
	a := C.CString(account)
	defer C.free(unsafe.Pointer(a))
	p := C.loadSecret(a)
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}
