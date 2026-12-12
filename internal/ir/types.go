// Package ir is a typed, three-address representation shared by the analyzer
// and native backends. Indirect values designate memory through a pointer slot.
package ir

import "github.com/ArtoriaLabs/artoria-lang/internal/syntax"

type Kind uint8

type Type struct {
	Kind  Kind
	Size  int
	Align int
}

type Local struct {
	ID   int
	Type Type
	Name string
}

type Value struct {
	Type     Type
	Local    *Local
	Symbol   string
	Bits     uint64
	Offset   int
	Indirect bool
	Address  bool
}

type Label int

type Op uint8

type Inst struct {
	Op        Op
	Dst, X, Y Value
	Target    Label
	Func      string
	Args      []Value
	Pos       syntax.Pos
}

type Func struct {
	Name          string
	Pos           syntax.Pos
	Params        []Value
	Locals        []*Local
	Code          []Inst
	Labels        int
	Inline        bool
	Cold          bool
	ExternalInput bool
}

type Data struct {
	Name, Bytes string
	Type        Type
	Text        bool
}

type Program struct {
	Funcs         []*Func
	Globals       []Data
	Strings       map[string]Value
	Release       bool
	ExternalInput bool
}
