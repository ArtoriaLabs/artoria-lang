package driver

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/native"
)

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}

	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}

	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func findTools(cache string) (*toolchain, error) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return nil, fmt.Errorf("the bootstrap toolchain targets Windows amd64")
	}

	gcc, err := exec.LookPath("gcc")
	if err != nil {
		return nil, fmt.Errorf(
			"Windows x64 MinGW gcc is required for assembly and linking: %w",
			err,
		)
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

	info, err := os.Stat(gcc)
	if err != nil {
		return nil, err
	}

	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}

	id, err := hashFile(exe)
	if err != nil {
		return nil, err
	}

	h := sha256.New()
	fmt.Fprintf(h, "windows-amd64 gcc %s %d %d", gcc, info.Size(), info.ModTime().UnixNano())
	files, err := native.Files.ReadDir("runtime")
	if err != nil {
		return nil, err
	}

	for _, f := range files {
		data, err := native.Files.ReadFile("runtime/" + f.Name())
		if err != nil {
			return nil, err
		}

		fmt.Fprintf(h, "%s:%d:", f.Name(), len(data))
		h.Write(data)
	}
	key := fmt.Sprintf("%x", h.Sum(nil))
	return &toolchain{
		gcc:      gcc,
		cache:    cache,
		identity: id + key,
		runtime:  filepath.Join(cache, key+".o"),
	}, nil
}

func exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() != 0
}

func publish(src, dest string) error {
	if err := os.Rename(src, dest); err != nil && !exists(dest) {
		return err
	}

	return nil
}

func CopyOutput(src, dest string) error {
	if !strings.EqualFold(filepath.Ext(dest), ".exe") {
		return fmt.Errorf("executable output must end in .exe")
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}

	input, err := os.Open(src)
	if err != nil {
		return err
	}

	defer input.Close()
	output, err := os.CreateTemp(filepath.Dir(dest), ".atl-*.exe")
	if err != nil {
		return err
	}

	defer os.Remove(output.Name())
	_, copyErr := io.Copy(output, input)
	if err = output.Close(); err != nil {
		return err
	}

	if copyErr != nil {
		return copyErr
	}

	return os.Rename(output.Name(), dest)
}

func runtimeSources(dir string) (string, error) {
	sources, err := fs.Sub(native.Files, "runtime")
	if err != nil {
		return "", err
	}

	if err = os.CopyFS(dir, sources); err != nil {
		return "", err
	}

	path := filepath.Join(dir, "runtime.c")
	err = os.WriteFile(path, []byte(`#include "os.c"
#include "text.c"
#include "error.c"
#include "list.c"
#include "defer.c"
#include "decimal.c"
`), 0644)
	return path, err
}
