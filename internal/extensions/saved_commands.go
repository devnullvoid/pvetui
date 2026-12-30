package extensions

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func savedCommandDir(dir string, input Input, scope string) string {
	target := scope
	if scope == "guest" && input.Guest != nil {
		target = input.Guest.Type
	}
	switch target {
	case "node", "lxc", "qemu":
		return filepath.Join(filepath.Dir(filepath.Dir(dir)), "plugin-data", filepath.Base(dir), target)
	default:
		return ""
	}
}

func savedCommandID(command string) string {
	return fmt.Sprintf("saved:%x", sha256.Sum256([]byte(command)))
}

func loadSavedCommands(dir string) (map[string]string, error) {
	commands := make(map[string]string)
	if dir == "" {
		return commands, nil
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return commands, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list saved commands: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open saved commands: %w", err)
	}
	defer func() { _ = root.Close() }()
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || len(name) != 64 {
			continue
		}
		file, err := root.Open(name)
		if err != nil {
			return nil, fmt.Errorf("open saved command: %w", err)
		}
		data, readErr := io.ReadAll(io.LimitReader(file, 4097))
		_ = file.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read saved command: %w", readErr)
		}
		command := string(data)
		id := savedCommandID(command)
		if len(command) <= 4096 && id == "saved:"+name && strings.TrimSpace(command) != "" && !strings.ContainsAny(command, "\x00\r\n") {
			commands[id] = command
		}
	}
	return commands, nil
}

func saveCommand(dir, command string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create saved command storage: %w", err)
	}
	file, err := os.CreateTemp(dir, ".command-*")
	if err != nil {
		return fmt.Errorf("create saved command: %w", err)
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, writeErr := io.WriteString(file, command)
	closeErr := file.Close()
	if writeErr != nil {
		return fmt.Errorf("write saved command: %w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close saved command: %w", closeErr)
	}
	path := filepath.Join(dir, strings.TrimPrefix(savedCommandID(command), "saved:"))
	if err := os.Rename(file.Name(), path); err != nil {
		if data, readErr := os.ReadFile(filepath.Clean(path)); readErr == nil && string(data) == command { // #nosec G304 -- path is a digest inside plugin storage.
			return nil
		}
		return fmt.Errorf("publish saved command: %w", err)
	}
	return nil
}

func deleteSavedCommand(dir, command string) error {
	root, err := os.OpenRoot(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open saved command directory: %w", err)
	}
	defer func() { _ = root.Close() }()
	name := strings.TrimPrefix(savedCommandID(command), "saved:")
	if err := root.Remove(name); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("delete saved command: %w", err)
	}
	return nil
}
