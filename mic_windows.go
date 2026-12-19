package main

import (
	"syscall"
	"unsafe"
)

// WinMM retains the buffer and header until unprepare. Both live on the Windows heap.
var mm = syscall.NewLazyDLL("winmm.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")

type header struct {
	data           uintptr
	size, recorded uint32
	user           uintptr
	flags, loops   uint32
	next, reserved uintptr
}
type mic struct{ handle, mem uintptr }

func (m *mic) call(name string) uintptr {
	r, _, _ := mm.NewProc("waveIn"+name).Call(m.handle, m.mem, unsafe.Sizeof(header{}))
	return r
}
func (m *mic) start() bool {
	format := [10]uint16{1, 1, 16000, 0, 32000, 0, 2, 16}
	r, _, _ := mm.NewProc("waveInOpen").Call(uintptr(unsafe.Pointer(&m.handle)), 0xffffffff, uintptr(unsafe.Pointer(&format)), 0, 0, 0)
	if r != 0 {
		return false
	}
	const size = 20 * 32000
	m.mem, _, _ = kernel.NewProc("GlobalAlloc").Call(0x40, size+unsafe.Sizeof(header{}))
	if m.mem != 0 {
		h := (*header)(unsafe.Pointer(m.mem))
		h.size = size
		h.data = m.mem + unsafe.Sizeof(header{})
		if m.call("PrepareHeader") == 0 && m.call("AddBuffer") == 0 && m.call("Start") == 0 {
			return true
		}
	}
	m.stop()
	return false
}
func (m *mic) stop() []byte {
	var pcm []byte
	if m.handle != 0 {
		mm.NewProc("waveInReset").Call(m.handle)
		if m.mem != 0 {
			h := (*header)(unsafe.Pointer(m.mem))
			if h.recorded <= h.size {
				pcm = append(pcm, unsafe.Slice((*byte)(unsafe.Pointer(h.data)), h.recorded)...)
			}
			if m.call("UnprepareHeader") == 0 {
				kernel.NewProc("GlobalFree").Call(m.mem)
			}
		}
		mm.NewProc("waveInClose").Call(m.handle)
		*m = mic{}
	}
	return pcm
}
