//go:build darwin

package platform

import (
	"os"
	"syscall"
	"unsafe"
)

// IsTerminal: f gerçek bir terminal mi (tcgetattr başarılı mı). /dev/null, boru ve dosya terminal DEĞİLDİR.
func IsTerminal(f *os.File) bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(syscall.TIOCGETA), uintptr(unsafe.Pointer(&t)))
	return errno == 0
}
