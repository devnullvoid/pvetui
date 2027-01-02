package extensions

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const maxBundleBytes = 512 << 20

// InstallBundle verifies a ZIP and stages every included plugin before
// activating any. It preserves installed packages and existing plugin data.
func InstallBundle(root string, archive io.Reader, digest string) ([]Manifest, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create plugin directory: %w", err)
	}
	lock, err := lockPackageDirectory(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = lock.Close() }()

	stage, err := os.MkdirTemp(root, ".install-")
	if err != nil {
		return nil, fmt.Errorf("stage plugin bundle: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage) }()

	pkg, file, err := openVerifiedZIP(stage, archive, digest, maxBundleBytes)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	packages, err := bundlePackages(pkg.File)
	if err != nil {
		return nil, err
	}
	ids := slices.Sorted(maps.Keys(packages))
	manifests := make([]Manifest, 0, len(ids))
	for _, id := range ids {
		if err := recoverPackage(filepath.Join(root, id), filepath.Join(root, ".previous-"+id)); err != nil {
			return nil, err
		}
		if err := requireUninstalledPackage(root, id); err != nil {
			return nil, err
		}
		manifest, err := stagePackageEntries(stage, id, packages[id], runtime.GOOS, runtime.GOARCH)
		if err != nil {
			return nil, fmt.Errorf("bundle plugin %q: %w", id, err)
		}
		manifests = append(manifests, manifest)
	}
	if err := activateBundle(stage, root, ids); err != nil {
		return nil, err
	}
	return manifests, nil
}

func bundlePackages(entries []*zip.File) (map[string][]*zip.File, error) {
	packages := make(map[string][]*zip.File)
	remaining := uint64(maxBundleBytes)
	for _, entry := range entries {
		id, name, ok := strings.Cut(entry.Name, "/")
		if !ok || !identifier.MatchString(id) || !filepath.IsLocal(id) || strings.Contains(name, "/") {
			return nil, fmt.Errorf("unexpected entry in plugin bundle: %q", entry.Name)
		}
		if entry.UncompressedSize64 > remaining {
			return nil, fmt.Errorf("plugin bundle expanded size exceeds %d bytes", maxBundleBytes)
		}
		remaining -= entry.UncompressedSize64
		packages[id] = append(packages[id], entry)
	}
	if len(packages) == 0 {
		return nil, fmt.Errorf("plugin bundle is empty")
	}
	return packages, nil
}

func activateBundle(stage, root string, ids []string) error {
	for i, id := range ids {
		if err := os.Rename(filepath.Join(stage, id), filepath.Join(root, id)); err != nil {
			failure := fmt.Errorf("activate bundle plugin %q: %w", id, err)
			for _, installed := range slices.Backward(ids[:i]) {
				if rollbackErr := os.Rename(filepath.Join(root, installed), filepath.Join(stage, installed)); rollbackErr != nil {
					failure = errors.Join(failure, fmt.Errorf("revert bundle plugin %q: %w", installed, rollbackErr))
				}
			}
			return failure
		}
	}
	return nil
}
