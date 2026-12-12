// Package compiler resolves names, checks ATL contracts and lowers functions to IR.
package compiler

import (
    "math/big"

    "github.com/ArtoriaLabs/artoria-lang/internal/ir"
    "github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

type Options struct {
    Release bool
    Test bool
    Library bool
}

type kind uint8
type mode uint8

type spec struct {
    typ *typ
    mode mode
    immutable bool
}

type typ struct {
    name string
    kind kind
    layout ir.Type
    elem spec
    length int
    record *record
    limits interval
}

type compositeKey struct {
    kind kind
    elem spec
    length int
}

type interval struct {
    lo,hi *big.Int
    nonzero bool
}

type program struct {
    options Options
    output *ir.Program
    files []*file
    primitives map[string]*typ
    composites map[compositeKey]*typ
    functions []*function
    records []*record
    globals []*global
    instances map[string]*function
    tests []*function
    main *function
}

type file struct {
    source *syntax.File
    symbols map[string]*symbol
    prefix string
}

type symbol struct {
    file *file
    decl *syntax.Decl
    fn *function
    record *record
    global *global
}

type field struct {
    spec
    decl syntax.Field
    offset int
}

type record struct {
    file *file
    decl *syntax.Decl
    typ *typ
    fields map[string]*field
    ordered []*field
    methods map[string]*function
    statics map[string]*global
    storage ir.Type
    resolving bool
}

type global struct {
    file *file
    decl *syntax.Decl
    binding *binding
    init bool
}

type parameter struct {
    spec
    name string
    pos syntax.Pos
}

type function struct {
    file *file
    decl *syntax.Decl
    receiver *record
    name string
    params []parameter
    result spec
    dependency string
    generics map[string]*typ
    code *ir.Func
}
