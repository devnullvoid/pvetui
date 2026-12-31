package extensions

import (
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

func verifyPackageExecutable(dir, name, goos, goarch string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open staged plugin directory: %w", err)
	}
	defer func() { _ = root.Close() }()

	file, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("open staged executable: %w", err)
	}
	defer func() { _ = file.Close() }()

	if !matchesExecutablePlatform(file, goos, goarch) {
		return fmt.Errorf("plugin requires a native executable for %s/%s", goos, goarch)
	}
	return nil
}

// Read only the fixed-size executable headers. Package validation never
// invokes downloaded code or parses arbitrary section tables.
func matchesExecutablePlatform(file io.ReaderAt, goos, goarch string) bool {
	var header [64]byte
	if _, err := file.ReadAt(header[:], 0); err != nil {
		return false
	}
	le := binary.LittleEndian
	switch goos {
	case "linux":
		machine := map[string]elf.Machine{"386": elf.EM_386, "amd64": elf.EM_X86_64, "arm": elf.EM_ARM, "arm64": elf.EM_AARCH64}[goarch]
		class := elf.ELFCLASS64
		if goarch == "386" || goarch == "arm" {
			class = elf.ELFCLASS32
		}
		fileType := elf.Type(le.Uint16(header[16:18]))
		osABI := elf.OSABI(header[7])
		return machine != elf.EM_NONE && string(header[:4]) == elf.ELFMAG &&
			elf.Class(header[4]) == class && elf.Data(header[5]) == elf.ELFDATA2LSB &&
			(osABI == elf.ELFOSABI_NONE || osABI == elf.ELFOSABI_LINUX) &&
			(fileType == elf.ET_EXEC || fileType == elf.ET_DYN) &&
			elf.Machine(le.Uint16(header[18:20])) == machine
	case "darwin":
		cpu := map[string]macho.Cpu{"amd64": macho.CpuAmd64, "arm64": macho.CpuArm64}[goarch]
		return cpu != 0 && le.Uint32(header[:4]) == macho.Magic64 &&
			macho.Cpu(le.Uint32(header[4:8])) == cpu && macho.Type(le.Uint32(header[12:16])) == macho.TypeExec
	case "windows":
		machine := map[string]uint16{"386": pe.IMAGE_FILE_MACHINE_I386, "amd64": pe.IMAGE_FILE_MACHINE_AMD64, "arm64": pe.IMAGE_FILE_MACHINE_ARM64}[goarch]
		offset := le.Uint32(header[60:64])
		if machine == 0 || string(header[:2]) != "MZ" || offset < uint32(len(header)) {
			return false
		}
		var coff [24]byte
		if _, err := file.ReadAt(coff[:], int64(offset)); err != nil {
			return false
		}
		characteristics := le.Uint16(coff[22:24])
		return string(coff[:4]) == "PE\x00\x00" && le.Uint16(coff[4:6]) == machine &&
			characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE != 0 && characteristics&pe.IMAGE_FILE_DLL == 0
	default:
		return false
	}
}
