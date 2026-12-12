package amd64

import (
	"strconv"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
)

func Assembly(p *ir.Program) string {
	e := emitter{
		program: p,
		files:   map[string]int{},
	}
	e.WriteString(".intel_syntax noprefix\n")
	for _, g := range p.Globals {
		e.global(g)
	}
	e.WriteString(".text\n")
	for i, f := range p.Funcs {
		e.number = i
		e.function(f)
	}
	return e.String()
}

func width(n int) string {
	switch n {
	case 1:
		return "BYTE PTR "
	case 2:
		return "WORD PTR "
	case 4:
		return "DWORD PTR "
	case 8:
		return "QWORD PTR "
	case 16:
		return "XMMWORD PTR "
	}
	panic("invalid operand width")
}

func part(r string, n int) string {
	if n == 8 {
		return r
	}

	index := n / 2
	if alias, ok := aliases[r]; ok {
		return alias[index]
	}

	return r + []string{"b", "w", "d"}[index]
}

func memory(reg string, delta int) string {
	if delta == 0 {
		return "[" + reg + "]"
	}

	return "[" + reg + "+" + strconv.Itoa(delta) + "]"
}

func precision(t ir.Type) string {
	if t.Size == 4 {
		return "ss"
	}

	return "sd"
}

func xmm(i int) string {
	return "xmm" + strconv.Itoa(i)
}
