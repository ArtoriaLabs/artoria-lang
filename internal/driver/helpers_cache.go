package driver

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Go's standard Windows linker puts its content-based build ID at the start
// of .text. A custom linker or a missing ID falls back to the full digest.
func compilerID(exe string) (string, error) {
	f, err := os.Open(exe)
	if err != nil {
		return "", err
	}

	defer f.Close()
	var header [32768]byte
	n, err := io.ReadFull(f, header[:])
	if err == nil {
		_, tail, found := bytes.Cut(header[:n], []byte("\xff Go build ID: \""))
		if found {
			id, _, complete := bytes.Cut(tail, []byte("\"\n \xff"))
			if complete && len(id) > 0 {
				return string(id), nil
			}
		}
	}

	return hashFile(exe)
}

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

	return copyFile(src, dest)
}

func copyFile(src, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}

	input, err := os.Open(src)
	if err != nil {
		return err
	}

	defer input.Close()
	output, err := os.CreateTemp(filepath.Dir(dest), ".atl-*"+filepath.Ext(dest))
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
