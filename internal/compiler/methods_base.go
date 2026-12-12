package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) requireBase() {
	if b.base == nil {
		return
	}

	f := b.state[b.base]
	if f.dead && (b.base.typ.record.needsInit || b.fn.decl.Name == "destroy" || f.tag < 0) {
		b.pos.Fail("base is uninitialized or destroyed")
	}
}

func (b *builder) baseReceiver() value {
	if b.fn == nil || b.fn.receiver == nil || b.fn.receiver.parent == nil || b.locals["this"] == nil {
		b.pos.Fail("base requires an instance method of a derived class")
	}
	b.requireBase()
	v := b.read(b.locals["this"])
	v.typ = b.fn.receiver.parent.typ
	return v
}

// The parent lives inside the same allocation. Only a successful parent
// constructor creates a cleanup obligation on the current control-flow path.
func (b *builder) baseStatement(expr *syntax.Expr) bool {
	call := expr
	var context []*syntax.Expr
	if expr.Op == "propagate" {
		call = expr.Left
	} else if expr.Op == "call" && expr.Left.Op == "." && expr.Left.Text == "return_err" {
		call = expr.Left.Left
		context = expr.Args
	}

	if call.Op != "call" || call.Left.Op != "." || call.Left.Left.Op != "name" ||
		call.Left.Left.Text != "base" {
		return false
	}

	switch call.Left.Text {
	case "destroy":
		if expr != call {
			expr.Fail("base.destroy() does not return a Result")
		}
		b.arity("base.destroy", call.Args, 0)
		b.writable(b.read(b.base.parent))
		v := b.read(b.base)
		b.transfer(v, true)
		b.destroyBase(v)
		b.state[b.base] = fact{
			dead: true,
			tag:  -1,
		}
		return true
	case "new":
		if b.fn.decl.Name != "new" || !b.state[b.base].dead || b.state[b.base].tag < 0 {
			expr.Fail("base.new is only valid once in a derived constructor")
		}
	default:
		return false
	}

	parent := b.base.typ.record
	fn := parent.methods["new"]
	if fn == nil {
		b.arity("base.new", call.Args, 0)
	} else {
		receiver := value{
			spec: spec{
				typ:  parent.typ,
				mode: mutable,
			},
			loc:    b.base.loc,
			source: b.base.parent,
		}
		params, source, ephemeral := b.arguments(fn, &receiver, call.Args)
		if ephemeral {
			expr.Fail("constructor would retain a temporary")
		}
		b.checkRetained(value{
			depends: source,
		})

		// A parent constructor must not downcast into uninitialized fields.
		header := b.deref(b.base.loc, ir.I64)
		b.copy(header, ir.Int(parent.id))
		out := b.callATL(fn, params)
		b.copy(header, ir.Int(b.fn.receiver.id))
		if out.typ.kind == result {
			if expr == call {
				expr.Fail("propagate a fallible parent constructor with base.new(...)?")
			}
			b.resultMethod(out, "return_err", context)
		}
	}

	if expr != call && (fn == nil || fn.result.typ.kind != result) {
		expr.Fail("base.new does not return a Result")
	}
	b.state[b.base] = fact{}
	return true
}

func (b *builder) destroyBase(v value) {
	parent := v.typ.record
	if fn := parent.methods["destroy"]; fn != nil {
		if fn.file != b.file && fn.decl.Attrs.Has("private") {
			b.pos.Fail("base.destroy is private")
		}

		header := b.deref(v.loc, ir.I64)
		b.copy(header, ir.Int(parent.id))
		b.invoke(fn.name, v.loc)
		b.copy(header, ir.Int(b.fn.receiver.id))
	}
}
