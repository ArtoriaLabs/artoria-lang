package project

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"path/filepath"
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (in *Input) digest() hash.Hash {
	h := sha256.New()
	addSource(h, in.root, in.manifest)
	return h
}

// A cached path list is sufficient while every byte in the original graph
// is unchanged. A missing file, a moved manifest or any edit forces discovery.
func (in *Input) Unchanged(files []string, digest string) bool {
	if len(files) == 0 || files[0] != in.Entry {
		return false
	}

	h := in.digest()
	for _, path := range files {
		data, err := readSource(path)
		if err != nil {
			return false
		}

		addSource(h, path, data)
	}

	return fmt.Sprintf("%x", h.Sum(nil)) == digest
}

func (in *Input) Load(symbols map[string]bool) (*Graph, error) {
	digest := in.digest()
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

		addSource(digest, path, data)
		file, err := syntax.Parse(path, string(data), symbols)
		if err != nil {
			return nil, err
		}

		seen[key] = file
		g.Files = append(g.Files, file)
		for _, im := range file.Imports {
			rel, ok := strings.CutPrefix(im.Module, in.module+".")
			std, standard := strings.CutPrefix(im.Module, "std.")
			if !ok && !standard {
				return nil, fmt.Errorf(
					"%s: import %q must start with module %q",
					im.Pos,
					im.Module,
					in.module,
				)
			}

			target := filepath.Join(in.root, strings.ReplaceAll(rel, ".", "/")+".atl")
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
	var err error
	g.Entry, err = visit(in.Entry)
	if err != nil {
		return nil, err
	}

	g.Digest = fmt.Sprintf("%x", digest.Sum(nil))
	return g, nil
}
