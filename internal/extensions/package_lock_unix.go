//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package extensions

import (
	"os"
	"syscall"
)

func tryPackageLock(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}
