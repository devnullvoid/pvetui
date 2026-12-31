package extensions

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

const maxPackageBytes = 128 << 20

// InstallPackage verifies a single-plugin ZIP against a trusted SHA-256 digest,
// validates its manifest and native executable, and publishes it in root.
func InstallPackage(root, id string, archive io.Reader, digest string) (Manifest, error) {
	return installPackage(root, id, archive, digest, nil, false)
}

func installPackage(root, id string, archive io.Reader, digest string, receipt *packageReceipt, update bool) (Manifest, error) {
	if !identifier.MatchString(id) || !filepath.IsLocal(id) {
		return Manifest{}, fmt.Errorf("invalid plugin ID %q", id)
	}

	if !update {
		if err := os.MkdirAll(root, 0o700); err != nil {
			return Manifest{}, fmt.Errorf("create plugin directory: %w", err)
		}
	}
	lock, err := lockPackageDirectory(root)
	if err != nil {
		return Manifest{}, err
	}
	defer func() { _ = lock.Close() }()

	dest := filepath.Join(root, id)
	previous := filepath.Join(root, ".previous-"+id)
	if err := recoverPackage(dest, previous); err != nil {
		return Manifest{}, err
	}
	if update {
		if err := checkPackageUpdate(dest, *receipt); err != nil {
			return Manifest{}, err
		}
	} else if err := requireUninstalledPackage(root, id); err != nil {
		return Manifest{}, err
	}

	stage, err := os.MkdirTemp(root, ".install-")
	if err != nil {
		return Manifest{}, fmt.Errorf("stage plugin package: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage) }()

	manifest, err := stagePackage(stage, id, archive, digest, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return Manifest{}, err
	}
	dir := filepath.Join(stage, id)
	if receipt != nil {
		if err := writePackageReceipt(dir, *receipt); err != nil {
			return Manifest{}, err
		}
	}
	if err := activatePackage(dir, dest, previous, update); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

func stagePackage(stage, id string, archive io.Reader, digest, goos, goarch string) (Manifest, error) {
	pkg, file, err := openVerifiedZIP(stage, archive, digest, maxPackageBytes)
	if err != nil {
		return Manifest{}, err
	}
	defer func() { _ = file.Close() }()
	return stagePackageEntries(stage, id, pkg.File, goos, goarch)
}

func openVerifiedZIP(stage string, archive io.Reader, digest string, limit int64) (*zip.Reader, *os.File, error) {
	decoded, err := hex.DecodeString(digest)
	if err != nil || len(decoded) != sha256.Size {
		return nil, nil, fmt.Errorf("plugin checksum must be a 64-digit SHA-256 hex digest")
	}

	file, err := os.CreateTemp(stage, "archive-*.zip")
	if err != nil {
		return nil, nil, fmt.Errorf("create staged archive: %w", err)
	}
	keepOpen := false
	defer func() {
		if !keepOpen {
			_ = file.Close()
		}
	}()

	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(archive, limit+1))
	if err != nil {
		return nil, nil, fmt.Errorf("copy plugin archive: %w", err)
	}
	if size > limit {
		return nil, nil, fmt.Errorf("plugin archive exceeds %d bytes", limit)
	}
	if !bytes.Equal(hash.Sum(nil), decoded) {
		return nil, nil, fmt.Errorf("plugin archive SHA-256 checksum mismatch")
	}
	pkg, err := zip.NewReader(file, size)
	if err != nil {
		return nil, nil, fmt.Errorf("open plugin ZIP: %w", err)
	}
	keepOpen = true
	return pkg, file, nil
}

func stagePackageEntries(stage, id string, entries []*zip.File, goos, goarch string) (Manifest, error) {
	dir := filepath.Join(stage, id)
	if err := os.Mkdir(dir, 0o700); err != nil {
		return Manifest{}, fmt.Errorf("create staged plugin directory: %w", err)
	}
	executable := executableNameForOS("pvetui-plugin-"+id, goos)
	if err := unpackPackage(entries, dir, id, executable); err != nil {
		return Manifest{}, err
	}
	manifest, err := ReadManifest(dir)
	if err != nil {
		return Manifest{}, err
	}
	if err := verifyPackageExecutable(dir, executable, goos, goarch); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

func unpackPackage(entries []*zip.File, dir, id, executable string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open staged plugin directory: %w", err)
	}
	defer func() { _ = root.Close() }()

	seen := make(map[string]bool, 5)
	for _, entry := range entries {
		if seen[entry.Name] {
			return fmt.Errorf("duplicate entry in plugin ZIP: %q", entry.Name)
		}
		seen[entry.Name] = true
		if entry.Name == id+"/" && entry.Mode().IsDir() {
			continue
		}
		switch entry.Name {
		case id + "/manifest.json":
			if err := copyPackageEntry(entry, root, "manifest.json", 0o600, maxManifestBytes); err != nil {
				return err
			}
		case id + "/" + executable:
			if err := copyPackageEntry(entry, root, executable, 0o700, maxPackageBytes); err != nil {
				return err
			}
		case id + "/LICENSE", id + "/THIRD_PARTY_LICENSES.md":
			if err := copyPackageEntry(entry, root, filepath.Base(entry.Name), 0o600, 1<<20); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unexpected entry in plugin ZIP: %q", entry.Name)
		}
	}
	if !seen[id+"/manifest.json"] || !seen[id+"/"+executable] {
		return fmt.Errorf("plugin ZIP must contain the manifest and %s in its %q directory", executable, id)
	}
	return nil
}

func copyPackageEntry(entry *zip.File, root *os.Root, name string, mode fs.FileMode, limit uint32) error {
	if !entry.Mode().IsRegular() || entry.UncompressedSize64 > uint64(limit) {
		return fmt.Errorf("invalid file or size in plugin ZIP: %q", entry.Name)
	}
	source, err := entry.Open()
	if err != nil {
		return fmt.Errorf("open plugin ZIP entry %q: %w", entry.Name, err)
	}
	defer func() { _ = source.Close() }()

	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("create plugin file %q: %w", entry.Name, err)
	}
	written, copyErr := io.Copy(file, io.LimitReader(source, int64(limit)+1))
	closeErr := file.Close()
	if copyErr != nil {
		return fmt.Errorf("read plugin ZIP entry %q: %w", entry.Name, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close plugin file %q: %w", entry.Name, closeErr)
	}
	if written > int64(limit) {
		return fmt.Errorf("plugin ZIP entry %q exceeds %d bytes", entry.Name, limit)
	}
	return nil
}

func requireUninstalledPackage(root, id string) error {
	_, err := os.Lstat(filepath.Join(root, id))
	if err == nil {
		return fmt.Errorf("plugin %q is already installed", id)
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("inspect plugin installation: %w", err)
	}
	return nil
}

// RemovePackage removes the package directory for id. Plugin data lives
// alongside root and is preserved for a subsequent installation.
func RemovePackage(root, id string) error {
	if !identifier.MatchString(id) || !filepath.IsLocal(id) {
		return fmt.Errorf("invalid plugin ID %q", id)
	}
	lock, err := lockPackageDirectory(root)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()

	path := filepath.Join(root, id)
	if err := recoverPackage(path, filepath.Join(root, ".previous-"+id)); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect installed plugin %q: %w", id, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("installed plugin %q must be a directory", id)
	}

	stage, err := os.MkdirTemp(root, ".remove-")
	if err != nil {
		return fmt.Errorf("stage plugin removal: %w", err)
	}
	if err := os.Rename(path, filepath.Join(stage, id)); err != nil {
		_ = os.Remove(stage)
		return fmt.Errorf("deactivate plugin %q: %w", id, err)
	}
	if err := os.RemoveAll(stage); err != nil {
		return fmt.Errorf("plugin %q was deactivated but cleanup of %q failed: %w", id, stage, err)
	}
	return nil
}
