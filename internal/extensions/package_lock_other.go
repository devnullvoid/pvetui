//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly && !windows

package extensions

import (
	"fmt"
	"os"
)

func tryPackageLock(_ *os.File) error {
	return fmt.Errorf("plugin package management is unavailable on this platform")
}
