//go:build windows

package ui

import (
	"os"
	"sync"
	"syscall"
	"unsafe"
)

const enableVirtualTerminalProcessing = 0x0004

var (
	vtOnce    sync.Once
	vtEnabled bool

	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode             = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode             = kernel32.NewProc("SetConsoleMode")
	procGetConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
)

type coord struct {
	X int16
	Y int16
}

type smallRect struct {
	Left   int16
	Top    int16
	Right  int16
	Bottom int16
}

type consoleScreenBufferInfo struct {
	Size              coord
	CursorPosition    coord
	Attributes        uint16
	Window            smallRect
	MaximumWindowSize coord
}

// EnableVirtualTerminal 为 Windows 控制台开启 ANSI VT 转义处理。
func EnableVirtualTerminal() bool {
	vtOnce.Do(func() {
		okOut := enableHandleVT(os.Stdout.Fd())
		okErr := enableHandleVT(os.Stderr.Fd())
		vtEnabled = okOut || okErr
	})
	return vtEnabled
}

func enableHandleVT(fd uintptr) bool {
	var mode uint32
	r1, _, _ := procGetConsoleMode.Call(fd, uintptr(unsafe.Pointer(&mode)))
	if r1 == 0 {
		return false
	}
	if mode&enableVirtualTerminalProcessing != 0 {
		return true
	}
	r2, _, _ := procSetConsoleMode.Call(fd, uintptr(mode|enableVirtualTerminalProcessing))
	return r2 != 0
}

func osTerminalSize() (cols, rows int, ok bool) {
	for _, f := range []*os.File{os.Stdout, os.Stderr} {
		var info consoleScreenBufferInfo
		r1, _, _ := procGetConsoleScreenBufferInfo.Call(f.Fd(), uintptr(unsafe.Pointer(&info)))
		if r1 != 0 {
			c := int(info.Window.Right-info.Window.Left) + 1
			r := int(info.Window.Bottom-info.Window.Top) + 1
			if c > 0 && r > 0 {
				return c, r, true
			}
		}
	}
	return 0, 0, false
}
