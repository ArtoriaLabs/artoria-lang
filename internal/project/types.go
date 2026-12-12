// Package project reads a closed graph of ATL files, preserving import order.
package project

import (
	"hash"
	"io/fs"

	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

type Input struct {
	Entry    string
	main     *module
	manifest []byte
	files    fs.ReadFileFS
}

type Graph struct {
	Entry   *syntax.File
	Files   []*syntax.File
	Inputs  []string
	Imports map[*syntax.File][]*syntax.File
	Digest  string
}

type module struct {
	root     string
	name     string
	requires map[string]string
}

type loader struct {
	input   *Input
	graph   *Graph
	digest  hash.Hash
	symbols map[string]bool
	files   map[string]int
	modules map[string]*module
	owners  []*module
}
