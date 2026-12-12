package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/compiler/numbers"
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

type binding struct {
	spec
	name                    string
	pos                     syntax.Pos
	loc                     ir.Value
	readonly, global, param bool
	iteration               bool
	pooled                  bool
	level                   int
	lastUse                 int
	source                  *binding
	depends                 *binding
	parent                  *binding
	field                   *field
	constant                *value
}

// Facts are path specific. Bindings, storage and declared contracts are shared.
type fact struct {
	bounds   numbers.Interval
	dead     bool
	deferred bool
	onError  bool
	tag      int
	locked   bool
}

type flow map[*binding]fact

type value struct {
	spec
	loc       ir.Value
	bounds    numbers.Interval
	binding   *binding
	source    *binding
	depends   *binding
	readonly  bool
	payload   bool
	pooled    bool
	ephemeral bool
	literal   bool
	pending   int
}

type loopScope struct {
	parent           *loopScope
	depth            int
	start, next, end ir.Label
	entry            flow
	breaks           []flow
}

type deferred struct {
	active   ir.Value
	onError  bool
	code     []ir.Inst
	captures []ir.Value
}

type builder struct {
	*program
	fn           *function
	file         *file
	code         *ir.Func
	pos          syntax.Pos
	exit         ir.Label
	ret          ir.Value
	locals       map[string]*binding
	state        flow
	level        int
	loop         *loopScope
	defers       []deferred
	repeated     []deferred
	deferStack   ir.Value
	temps        []ir.Value
	pending      map[int]syntax.Pos
	nextOwner    int
	uses         map[string]int
	repeats      []repetition
	step         int
	last         map[*syntax.Stmt]int
	handler      *binding
	replaced     []*binding
	returnExpr   *syntax.Expr
	base         *binding
	fieldOwners  map[*field]*binding
	subobjects   map[fieldKey]*binding
	loans        []loan
	mutations    int
	stale        map[*syntax.Expr]bool
	comparisons  map[*syntax.Expr]numbers.Interval
	genericCalls map[*syntax.Expr]*function
}

type loan struct {
	source  *binding
	mutable bool
}

type fieldKey struct {
	parent *binding
	field  *field
}

type repetition struct {
	start, end int
}
