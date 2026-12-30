package extensions

import (
	"fmt"
	"os"
)

// Keep the lock file in place so concurrent processes always lock the same
// inode. The operating system releases the lock when the handle closes.
func lockPackageDirectory(dir string) (*os.File, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open plugin directory: %w", err)
	}
	defer func() { _ = root.Close() }()

	file, err := root.OpenFile(".package-lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open plugin package lock: %w", err)
	}
	if err := tryPackageLock(file); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("lock plugin directory: %w", err)
	}
	return file, nil
}
