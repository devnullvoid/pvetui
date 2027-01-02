package extensions

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/blang/semver"
)

const receiptName = ".registry.json"

type packageReceipt struct {
	Version    string `json:"version"`
	Index      string `json:"registry"`
	Repository string `json:"repository"`
}

func checkPackageUpdate(dir string, next packageReceipt) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("inspect installed plugin: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("installed plugin must be a directory")
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open installed plugin: %w", err)
	}
	defer func() { _ = root.Close() }()
	receipt, err := root.Lstat(receiptName)
	if os.IsNotExist(err) {
		return fmt.Errorf("package has no registry receipt. Reinstall it from the registry to enable updates")
	}
	if err != nil {
		return fmt.Errorf("inspect registry receipt: %w", err)
	}
	if !receipt.Mode().IsRegular() || receipt.Size() > maxManifestBytes {
		return fmt.Errorf("invalid installed registry receipt")
	}
	file, err := root.Open(receiptName)
	if err != nil {
		return fmt.Errorf("open registry receipt: %w", err)
	}
	defer func() { _ = file.Close() }()

	var current packageReceipt
	dec := json.NewDecoder(io.LimitReader(file, maxManifestBytes))
	if err := dec.Decode(&current); err != nil {
		return fmt.Errorf("read registry receipt: %w", err)
	}
	if current.Index != next.Index || current.Repository != next.Repository {
		return fmt.Errorf("update must come from the original registry and source repository")
	}
	installed, err := semver.Parse(current.Version)
	if err != nil {
		return fmt.Errorf("invalid installed plugin version")
	}
	candidate, err := semver.Parse(next.Version)
	if err != nil || !installed.LT(candidate) {
		return fmt.Errorf("release %s is not newer than installed version %s", next.Version, current.Version)
	}
	return nil
}

func writePackageReceipt(dir string, receipt packageReceipt) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open staged plugin: %w", err)
	}
	defer func() { _ = root.Close() }()
	data, err := json.Marshal(receipt)
	if err != nil {
		return fmt.Errorf("encode registry receipt: %w", err)
	}
	if err := root.WriteFile(receiptName, data, 0o600); err != nil {
		return fmt.Errorf("write staged registry receipt: %w", err)
	}
	return nil
}

// The backup lives outside the temporary staging directory, so failed cleanup
// or an interrupted activation cannot delete the previous installation.
func activatePackage(staged, active, previous string, update bool) error {
	if update {
		if err := os.Rename(active, previous); err != nil {
			return fmt.Errorf("back up installed plugin: %w", err)
		}
	}
	if err := os.Rename(staged, active); err != nil {
		activationErr := fmt.Errorf("activate staged plugin: %w", err)
		if update {
			if rollbackErr := os.Rename(previous, active); rollbackErr != nil {
				return errors.Join(activationErr, fmt.Errorf("restore previous package from %q: %w", previous, rollbackErr))
			}
		}
		return activationErr
	}
	if update {
		// A later mutation can clean up a backup still in use by a running process.
		_ = os.RemoveAll(previous)
	}
	return nil
}

// Recover a previous update interrupted between the two directory renames.
func recoverPackage(active, previous string) error {
	info, err := os.Lstat(previous)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect package backup: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("package backup %q must be a directory", previous)
	}
	if activeInfo, err := os.Lstat(active); os.IsNotExist(err) {
		if err := os.Rename(previous, active); err != nil {
			return fmt.Errorf("restore package backup: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("inspect active package: %w", err)
	} else if !activeInfo.IsDir() {
		return fmt.Errorf("active package %q must be a directory before discarding the backup", active)
	} else if err := os.RemoveAll(previous); err != nil {
		return fmt.Errorf("clean up package backup: %w", err)
	}
	return nil
}
