package project

import (
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"path/filepath"
)

func manifest(start string) (*module, []byte, error) {
	for dir := start; ; dir = filepath.Dir(dir) {
		path := filepath.Join(dir, "atl.mod")
		data, err := os.ReadFile(path)
		if err == nil {
			m, err := parseManifest(path, data)
			return m, data, err
		}

		if !errors.Is(err, os.ErrNotExist) {
			return nil, nil, err
		}

		if filepath.Dir(dir) == dir {
			return &module{
				root: start,
				name: filepath.Base(start),
			}, nil, nil
		}
	}
}

func Open(entry string) (*Input, error) {
	entry, err := filepath.Abs(entry)
	if err != nil {
		return nil, err
	}

	m, manifestData, err := manifest(filepath.Dir(entry))
	if err != nil {
		return nil, err
	}

	return &Input{
		Entry:    entry,
		main:     m,
		manifest: manifestData,
	}, nil
}

func addSource(h hash.Hash, path string, data []byte) {
	fmt.Fprintf(h, "%d:%s%d:", len(path), path, len(data))
	h.Write(data)
}

// Embedded loads a self-contained module without extracting it into the
// build directory or doing a parent-directory search for its manifest.
func Embedded(files fs.ReadFileFS) (*Input, error) {
	data, err := files.ReadFile("atl.mod")
	if err != nil {
		return nil, err
	}

	m, err := parseManifest("atl.mod", data)
	if err != nil {
		return nil, err
	}

	return &Input{
		Entry:    "main.atl",
		main:     m,
		manifest: data,
		files:    files,
	}, nil
}
