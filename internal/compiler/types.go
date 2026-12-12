// Package compiler resolves names, checks ATL contracts and lowers functions to IR.
package compiler

import (
	"math/big"

	"github.com/ArtoriaLabs/artoria-lang/internal/compiler/numbers"
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

type Options struct {
	Release bool
	Test    bool
	Library bool
	Runtime bool
}

type kind uint8
type mode uint8

type spec struct {
	typ       *typ
	mode      mode
	immutable bool
}

type typ struct {
	name   string
	kind   kind
	layout ir.Type
	elem   spec
	length int
	record *record
	limits numbers.Interval
}

type compositeKey struct {
	kind   kind
	elem   spec
	length int
}

type program struct {
	options            Options
	output             *ir.Program
	files              []*file
	primitives         map[string]*typ
	composites         map[compositeKey]*typ
	functions          []*function
	records            []*record
	globals            []*global
	instances          map[string]*function
	specializedRecords map[string]*record
	layoutDepth        int
	prepared           int
	preparing          bool
	tests              []*function
	main               *function
}

type file struct {
	source  *syntax.File
	symbols map[string]*symbol
	prefix  string
}

type symbol struct {
	file   *file
	decl   *syntax.Decl
	fn     *function
	record *record
	global *global
}

type field struct {
	spec
	owner  *record
	decl   syntax.Field
	offset int
}

type record struct {
	parent     *record
	subclassed bool
	needsInit  bool
	needsDrop  bool
	id         int
	tables     map[*typ]ir.Value
	castIndex  string
	file       *file
	decl       *syntax.Decl
	typ        *typ
	fields     map[string]*field
	members    map[string]*big.Int
	ordered    []*field
	methods    map[string]*function
	statics    map[string]*global
	storage    ir.Type
	resolving  bool
	generics   map[string]*typ
	arguments  []*typ
}

type global struct {
	file    *file
	decl    *syntax.Decl
	binding *binding
	init    bool
}

type parameter struct {
	spec
	name     string
	pos      syntax.Pos
	readonly bool
}

type function struct {
	file       *file
	decl       *syntax.Decl
	receiver   *record
	name       string
	params     []parameter
	result     spec
	dependency string
	pooled     bool
	effect     string
	worker     bool
	generics   map[string]*typ
	code       *ir.Func
}
