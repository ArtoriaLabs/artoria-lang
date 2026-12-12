package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

type binding struct {
	spec
	name                    string
	pos                     syntax.Pos
	loc                     ir.Value
	readonly, global, param bool
	level                   int
	lastUse                 int
	source                  *binding
	constant                *value
}

// Facts are path specific. Bindings, storage and declared contracts are shared.
type fact struct {
	bounds   interval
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
	bounds    interval
	binding   *binding
	source    *binding
	readonly  bool
	payload   bool
	ephemeral bool
	literal   bool
}

type loopScope struct {
	parent           *loopScope
	depth            int
	start, next, end ir.Label
	entry            flow
	breaks           []flow
}

type deferred struct {
	active  ir.Value
	onError bool
	code    []ir.Inst
}

type builder struct {
	*program
	fn      *function
	file    *file
	code    *ir.Func
	pos     syntax.Pos
	exit    ir.Label
	ret     ir.Value
	locals  map[string]*binding
	state   flow
	level   int
	loop    *loopScope
	defers  []deferred
	temps   []ir.Value
	uses    map[string]int
	step    int
	last    map[*syntax.Stmt]int
	handler *binding
	loans   []loan
}

type loan struct {
	source  *binding
	mutable bool
}
