package driver

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Skip relative entries and PATHEXT scripts. A target tool must be an
// executable, even if PATH contains scripts bearing the same name.
func findTool(name string) (string, error) {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(dir) {
			path := filepath.Join(dir, name)
			if exists(path) {
				return path, nil
			}
		}
	}

	return "", fmt.Errorf("Windows x64 GNU binutils %s is required on PATH", name)
}

func findTools(cache string) (*toolchain, error) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return nil, fmt.Errorf("the bootstrap toolchain targets Windows amd64")
	}

	assembler, err := findTool("as.exe")
	if err != nil {
		return nil, err
	}

	linker, err := findTool("ld.exe")
	if err != nil {
		return nil, err
	}

	system := filepath.Join(os.Getenv("SystemRoot"), "System32")
	if !filepath.IsAbs(system) {
		return nil, fmt.Errorf("expected an absolute SystemRoot")
	}

	if cache == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}

		cache = filepath.Join(dir, "Artoria", "cache")
	}
	cache, err = filepath.Abs(cache)
	if err != nil {
		return nil, err
	}

	if err = os.MkdirAll(cache, 0755); err != nil {
		return nil, err
	}

	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}

	id, err := compilerID(exe)
	if err != nil {
		return nil, err
	}

	// The compiler ID includes every embedded runtime and standard library
	// source. A change to the code generator also invalidates runtime.o.
	h := sha256.New()
	fmt.Fprintf(h, "windows-amd64 %q", id)
	for _, path := range []string{
		assembler,
		linker,
		filepath.Join(system, "kernel32.dll"),
		filepath.Join(system, "bcrypt.dll"),
	} {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}

		fmt.Fprintf(h, "%q %d %d", path, info.Size(), info.ModTime().UnixNano())
	}
	key := fmt.Sprintf("%x", h.Sum(nil))
	return &toolchain{
		assembler: assembler,
		linker:    linker,
		system:    system,
		cache:     cache,
		identity:  key,
		runtime:   filepath.Join(cache, key+".o"),
	}, nil
}
