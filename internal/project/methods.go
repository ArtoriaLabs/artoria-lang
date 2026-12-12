package project

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
	"github.com/ArtoriaLabs/artoria-lang/stdlib"
)

func (in *Input) digest() hash.Hash {
	h := sha256.New()
	addSource(h, in.main.root, in.manifest)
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
		data, err := in.readSource(path)
		if err != nil {
			return false
		}

		addSource(h, path, data)
	}

	return fmt.Sprintf("%x", h.Sum(nil)) == digest
}

func (in *Input) Load(symbols map[string]bool) (*Graph, error) {
	g := &Graph{
		Imports: make(map[*syntax.File][]*syntax.File),
	}
	l := &loader{
		input:   in,
		graph:   g,
		digest:  in.digest(),
		symbols: symbols,
		files:   make(map[string]int),
		modules: map[string]*module{
			strings.ToLower(in.main.root): in.main,
		},
	}

	var err error
	g.Entry, err = l.load(in.Entry, in.main)
	if err != nil {
		return nil, err
	}

	// Files form a queue. Discover all direct imports in source order
	// before processing their imports, including cycles across modules.
	for i := 0; i < len(g.Files); i++ {
		file := g.Files[i]
		for _, im := range file.Imports {
			loaded, err := l.resolve(l.owners[i], im.Module)
			if err != nil {
				return nil, fmt.Errorf("%s: importing %s: %w", im.Pos, im.Module, err)
			}

			g.Imports[file] = append(g.Imports[file], loaded)
		}
	}

	g.Digest = fmt.Sprintf("%x", l.digest.Sum(nil))
	return g, nil
}

func (in *Input) readSource(path string) ([]byte, error) {
	if name, ok := strings.CutPrefix(path, "std:/"); ok {
		return stdlib.Files.ReadFile(name)
	}

	if in.files != nil {
		return in.files.ReadFile(filepath.ToSlash(path))
	}

	return os.ReadFile(path)
}

func (l *loader) read(path string) ([]byte, error) {
	data, err := l.input.readSource(path)
	if err != nil {
		return nil, err
	}

	l.graph.Inputs = append(l.graph.Inputs, path)
	addSource(l.digest, path, data)
	return data, nil
}

func (l *loader) load(path string, owner *module) (*syntax.File, error) {
	key := strings.ToLower(path)
	if i, ok := l.files[key]; ok {
		if l.owners[i] != owner {
			return nil, fmt.Errorf("ambiguous module for %s", path)
		}

		return l.graph.Files[i], nil
	}

	data, err := l.read(path)
	if err != nil {
		return nil, err
	}

	file, err := syntax.Parse(path, string(data), l.symbols)
	if err != nil {
		return nil, err
	}

	l.files[key] = len(l.graph.Files)
	l.graph.Files = append(l.graph.Files, file)
	l.owners = append(l.owners, owner)
	return file, nil
}

func (l *loader) resolve(from *module, name string) (*syntax.File, error) {
	prefix, suffix, ok := strings.Cut(name, ".")
	if !ok {
		return nil, fmt.Errorf("expected module.file")
	}

	relative := strings.ReplaceAll(suffix, ".", "/") + ".atl"
	if prefix == "std" {
		return l.load("std:/"+relative, nil)
	}

	if from == nil {
		return nil, fmt.Errorf("standard library cannot import %q", prefix)
	}

	if prefix == from.name {
		return l.load(filepath.Join(from.root, relative), from)
	}

	root, ok := from.requires[prefix]
	if !ok {
		return nil, fmt.Errorf("module %q has no dependency named %q", from.name, prefix)
	}

	key := strings.ToLower(root)
	m := l.modules[key]
	if m == nil {
		path := filepath.Join(root, "atl.mod")
		data, err := l.read(path)
		if err != nil {
			return nil, err
		}

		m, err = parseManifest(path, data)
		if err != nil {
			return nil, err
		}

		l.modules[key] = m
	}

	return l.load(filepath.Join(m.root, relative), m)
}
