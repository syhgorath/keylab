//go:build darwin || linux

package main

import (
	"os"
	"syscall"
	"unsafe"
)

// pendingOutput: slave uca yazılmış, master'dan henüz okunmamış bayt sayısı (öğrenilemezse 0).
func pendingOutput(slave *os.File) int {
	var n int32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, slave.Fd(), uintptr(syscall.TIOCOUTQ), uintptr(unsafe.Pointer(&n))); errno != 0 {
		return 0
	}
	return int(n)
}
