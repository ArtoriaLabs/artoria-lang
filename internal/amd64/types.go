// Package amd64 lowers ATL IR to GNU assembler in Intel syntax for Windows x64.
package amd64

import (
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
)

type emitter struct {
	strings.Builder
	program *ir.Program
	files   map[string]int
	number  int
	frame   frame
}

type location struct {
	first, last int
	stack       bool
	offset      int
	reg         string
}

type frame struct {
	places         []location
	saved, vectors []string
	vectorBase     int
	size           int
	total          int
}

type loop struct {
	start, end int
}
