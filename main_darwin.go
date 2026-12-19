package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework QuartzCore -framework Security -framework Cocoa -framework AVFoundation -framework AudioToolbox
#include <stdlib.h>
int storeSecret(const char *account,const char *text);
char *loadSecret(const char *account);
int confirmAction(const char *,const char *);
void runStudio(int valid);
void setValue(int id, const char *s);
char *getValue(int id);
void lockUI(int on,int undo,int count);
void showControl(int id,int visible);
void notifyUI(void);
int launch(const char *url);
int beginAudio(void);
int endAudio(void *buf);
void timer(int start);
void allowStop(void);
*/
import "C"
import (
	"runtime"
	"strings"
	"unsafe"
)

func init() { runtime.LockOSThread() }
func main() {
	valid := C.int(1)
	if initLibrary() != nil {
		valid = 0
	}
	defer memories.close()
	C.runStudio(valid)
	if closePreview != nil {
		closePreview()
	}
}

//export studioEvent
func studioEvent(id C.int) {
	switch int(id) {
	case 0:

		refresh()
	case secret:
		flushKey()
	case keyNote:
		keyEdited()
	case done:
		finish()
	default:
		action(int(id))
	}
}
func label(id int, s string) {
	p := C.CString(s)
	defer C.free(unsafe.Pointer(p))
	C.setValue(C.int(id), p)
}
func read(id int) string { return strings.TrimSpace(C.GoString(C.getValue(C.int(id)))) }
func show(id int, on bool) {
	if on {
		C.showControl(C.int(id), 1)
	} else {
		C.showControl(C.int(id), 0)
	}
}
func notifyDone() { C.notifyUI() }
func busy(on bool) {
	var lock, canUndo C.int
	if on {
		lock = 1
	}
	if selected >= 0 && len(library[selected].History) > 1 {
		canUndo = 1
	}
	C.lockUI(lock, canUndo, C.int(len(library)))
}
func openURL(url string) bool {
	p := C.CString(url)
	defer C.free(unsafe.Pointer(p))
	return C.launch(p) != 0
}

type mic struct{ handle int }

func (m *mic) start() bool { m.handle = int(C.beginAudio()); return m.handle != 0 }
func (m *mic) stop() []byte {
	m.handle = 0
	buf := make([]byte, 640000)
	n := C.endAudio(unsafe.Pointer(&buf[0]))
	return buf[:int(n)]
}
func startTimer() { C.timer(1) }
func stopTimer()  { C.timer(0) }
func enableStop() { C.allowStop() }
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

func confirm(title, text string) bool {
	a, b := C.CString(title), C.CString(text)
	defer C.free(unsafe.Pointer(a))
	defer C.free(unsafe.Pointer(b))
	return C.confirmAction(a, b) != 0
}
