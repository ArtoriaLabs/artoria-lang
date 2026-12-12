// Package project reads a closed graph of ATL files, preserving import order.
package project

import "github.com/ArtoriaLabs/artoria-lang/internal/syntax"

type Graph struct {
    Entry *syntax.File
    Files []*syntax.File
    Imports map[*syntax.File][]*syntax.File
    Digest string
}
