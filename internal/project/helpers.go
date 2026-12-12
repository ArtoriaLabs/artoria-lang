package project

import (
	"errors"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
	"github.com/ArtoriaLabs/artoria-lang/stdlib"
)

func manifest(start string) (string, string, []byte, error) {
	for dir := start; ; dir = filepath.Dir(dir) {
		path := filepath.Join(dir, "atl.mod")
		data, err := os.ReadFile(path)
		if err == nil {
			var name string
			for i, line := range strings.Split(string(data), "\n") {
				line, _, _ = strings.Cut(line, "//")
				fields := strings.Fields(line)
				if len(fields) == 0 {
					continue
				}

				if len(fields) != 2 || fields[0] != "module" || name != "" {
					return "", "", nil, fmt.Errorf(
						"%s:%d: expected 'module NAME' (external dependencies are not supported yet)",
						path,
						i+1,
					)
				}
				name = fields[1]
				if !syntax.ValidName(name) || name == "std" {
					return "", "", nil, fmt.Errorf(
						"%s:%d: invalid or reserved module name %q",
						path,
						i+1,
						name,
					)
				}
			}
			if name == "" {
				return "", "", nil, fmt.Errorf("%s: missing module name", path)
			}

			return dir, name, data, nil
		}

		if !errors.Is(err, os.ErrNotExist) {
			return "", "", nil, err
		}

		if filepath.Dir(dir) == dir {
			return start, filepath.Base(start), nil, nil
		}
	}
}

func Open(entry string) (*Input, error) {
	entry, err := filepath.Abs(entry)
	if err != nil {
		return nil, err
	}

	root, module, manifestData, err := manifest(filepath.Dir(entry))
	if err != nil {
		return nil, err
	}

	return &Input{
		Entry:    entry,
		root:     root,
		module:   module,
		manifest: manifestData,
	}, nil
}

func addSource(h hash.Hash, path string, data []byte) {
	fmt.Fprintf(h, "%d:%s%d:", len(path), path, len(data))
	h.Write(data)
}

func readSource(path string) ([]byte, error) {
	if name, ok := strings.CutPrefix(path, "std:/"); ok {
		return stdlib.Files.ReadFile(name)
	}

	return os.ReadFile(path)
}
