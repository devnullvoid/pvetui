package extensions

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Discover validates packages in immediate subdirectories. Missing roots are
// empty catalogs. Invalid packages are reported separately from valid metadata.
func Discover(dir string) ([]Manifest, []error, error) {
	manifests := make([]Manifest, 0)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return manifests, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read plugin directory: %w", err)
	}

	var invalid []error
	for _, entry := range entries {
		if !entry.IsDir() || !identifier.MatchString(entry.Name()) {
			continue
		}
		manifest, err := ReadManifest(filepath.Join(dir, entry.Name()))
		if err != nil {
			invalid = append(invalid, fmt.Errorf("plugin %q: %w", entry.Name(), err))
			continue
		}
		if _, err := pluginExecutable(filepath.Join(dir, entry.Name()), manifest.ID); err != nil {
			invalid = append(invalid, fmt.Errorf("plugin %q: %w", entry.Name(), err))
			continue
		}
		manifests = append(manifests, manifest)
	}
	return manifests, invalid, nil
}
