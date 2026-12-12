package project

import (
	"crypto/sha256"
	"errors"
	"fmt"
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

func Load(entry string, symbols map[string]bool) (*Graph, error) {
	entry, err := filepath.Abs(entry)
	if err != nil {
		return nil, err
	}

	root, module, manifestData, err := manifest(filepath.Dir(entry))
	if err != nil {
		return nil, err
	}

	digest := sha256.New()
	fmt.Fprintf(digest, "%d:%s", len(manifestData), manifestData)
	g := &Graph{
		Imports: make(map[*syntax.File][]*syntax.File),
	}
	seen := make(map[string]*syntax.File)
	var visit func(string) (*syntax.File, error)
	visit = func(path string) (*syntax.File, error) {
		key := strings.ToLower(path)
		if file := seen[key]; file != nil {
			return file, nil
		}

		data, err := readSource(path)
		if err != nil {
			return nil, err
		}

		fmt.Fprintf(digest, "%d:%s%d:%s", len(path), path, len(data), data)
		file, err := syntax.Parse(path, string(data), symbols)
		if err != nil {
			return nil, err
		}

		seen[key] = file
		g.Files = append(g.Files, file)
		for _, im := range file.Imports {
			rel, ok := strings.CutPrefix(im.Module, module+".")
			std, standard := strings.CutPrefix(im.Module, "std.")
			if !ok && !standard {
				return nil, fmt.Errorf(
					"%s: import %q must start with module %q",
					im.Pos,
					im.Module,
					module,
				)
			}

			target := filepath.Join(root, strings.ReplaceAll(rel, ".", "/")+".atl")
			if standard {
				target = "std:/" + strings.ReplaceAll(std, ".", "/") + ".atl"
			}

			loaded, err := visit(target)
			if err != nil {
				return nil, fmt.Errorf("%s: importing %s: %w", im.Pos, im.Module, err)
			}

			g.Imports[file] = append(g.Imports[file], loaded)
		}
		return file, nil
	}
	g.Entry, err = visit(entry)
	if err != nil {
		return nil, err
	}

	g.Digest = fmt.Sprintf("%x", digest.Sum(nil))
	return g, nil
}

func readSource(path string) ([]byte, error) {
	if name, ok := strings.CutPrefix(path, "std:/"); ok {
		return stdlib.Files.ReadFile(name)
	}

	return os.ReadFile(path)
}
