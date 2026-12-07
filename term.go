package main

import (
	"syscall"
	"unsafe"
)

// termWidth returns the width of the terminal on fd, or 0 if fd is not a
// terminal. TIOCGWINSZ fails on pipes and files, so this doubles as isatty.
func termWidth(fd uintptr) (int, bool) {
	var ws struct{ Row, Col, X, Y uint16 }
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws)))
	if errno != 0 {
		return 0, false
	}
	return int(ws.Col), true
}
