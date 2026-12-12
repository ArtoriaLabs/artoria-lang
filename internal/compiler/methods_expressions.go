package compiler

import (
	"maps"
	"math/big"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) eval(e *syntax.Expr, want *typ) value {
	v := b.expression(e, want)
	if v.mode == owned && v.binding == nil && v.pending == 0 &&
		!(v.ephemeral && v.typ == stringType) {
		if b.pending == nil {
			b.pending = make(map[int]syntax.Pos)
		}
		b.nextOwner++
		v.pending = b.nextOwner
		b.pending[v.pending] = e.Pos
	}

	return v
}

func (b *builder) expression(e *syntax.Expr, want *typ) value {
	old := b.pos
	b.pos = e.Pos
	defer func() {
		b.pos = old
	}()
	switch e.Op {
	case "integer", "float":
		return literalNumber(e, want, false)
	case "string":
		v := makeValue(stringType, b.output.String(e.Text))
		v.literal = true
		return v
	case "format":
		return b.format(e)
	case "name":
		switch e.Text {
		case "true", "false":
			return booleanValue(e.Text == "true")
		case "null":
			if want == nil || want.kind != nullable {
				e.Fail("null requires a nullable type")
			}

			v := makeValue(want, b.temp(want.layout))
			b.zero(v.loc)
			return v
		}
		if b.locals[e.Text] == nil && b.fn != nil && b.fn.receiver != nil {
			if n := b.fn.receiver.members[e.Text]; n != nil {
				return intValue(b.fn.receiver.typ, n)
			}
		}

		return b.read(b.lookup(e.Text))
	case "literal":
		return b.literal(e)
	case ".":
		return b.member(e)
	case "?.":
		return b.optionalMember(e)
	case "call":
		return b.invokeExpr(e)
	case "index":
		x := b.eval(e.Left, nil)
		return b.index(x, e.Right)
	case "unary":
		return b.unary(e, want)
	case "&&", "||":
		return b.logical(e)
	case "?":
		return b.ternary(e, want)
	case "??":
		return b.fallback(e, want)
	case "? return":
		t := b.returningResult()
		v := b.eval(e.Left, t)
		b.require(v, t)
		b.checkDependency(v)
		v = b.transfer(v, true)
		failed := b.label()
		b.branch(ir.If, t.flag(v.loc), failed)
		b.copy(b.ret, v.loc)
		b.exitWith(false)
		b.mark(failed)
		return v
	}
	op := operators[e.Op]
	if op == ir.Nop {
		e.Fail("unsupported expression %s", e.Op)
	}

	if op >= ir.Eq {
		want = nil
	}

	x := b.eval(e.Left, want)
	if x.typ.kind == nullable && (op == ir.Eq || op == ir.Ne) && e.Right.Op == "name" &&
		e.Right.Text == "null" {
		return makeValue(boolType, b.op(op, ir.Byte, x.typ.flag(x.loc), ir.Imm(ir.Byte, 0)))
	}

	if x.typ.kind == result {
		e.Fail("handle Result before using %s", e.Op)
	}
	x = b.freeze(b.present(x))
	if x.typ == stringType {
		defer b.protect(x)()
	}

	y := b.present(b.eval(e.Right, x.typ))
	return b.binaryOp(op, x, y)
}

func (b *builder) truth(v value) ir.Value {
	t := v.typ
	switch t.kind {
	case boolean:
		return v.loc
	case integer, floating, class, enumeration:
		return b.op(ir.Ne, ir.Byte, v.loc, ir.Imm(t.layout, 0))
	case text, list, slice:
		return b.op(ir.Ne, ir.Byte, v.loc.At(8, ir.I64), ir.Int(0))
	case array:
		return booleanValue(t.length > 0).loc
	case nullable:
		out := b.temp(ir.Byte)
		b.zero(out)
		end := b.label()
		b.branch(ir.Unless, t.flag(v.loc), end)
		b.copy(out, b.truth(makeValue(t.elem.typ, t.payload(v.loc))))
		b.mark(end)
		return out
	}
	b.pos.Fail("%s is not a condition", t.name)
	return ir.Value{}
}

func (b *builder) logical(e *syntax.Expr) value {
	base := len(b.temps)
	x := b.eval(e.Left, nil)
	out := b.snapshotToSlot(b.truth(x))
	b.releaseSince(base)
	end := b.label()
	if e.Op == "&&" {
		b.branch(ir.Unless, out, end)
	} else {
		b.branch(ir.If, out, end)
	}

	skip := maps.Clone(b.state)
	b.refine(e.Left, e.Op == "&&")
	before := b.mutations
	b.copy(out, b.truth(b.eval(e.Right, nil)))
	if b.mutations != before {
		// A later mutable call may invalidate a test made on the left.
		// Keep the right-hand proof and conservatively drop the earlier one.
		if b.stale == nil {
			b.stale = make(map[*syntax.Expr]bool)
		}
		b.stale[e] = true
	}
	b.releaseSince(base)
	b.mark(end)
	b.state = b.join(skip, b.state)
	return makeValue(boolType, out)
}

func (b *builder) ternary(e *syntax.Expr, want *typ) value {
	base := len(b.temps)
	test := b.truth(b.eval(e.Left, nil))
	b.releaseSince(base)
	no, end := b.label(), b.label()
	b.branch(ir.Unless, test, no)
	before := maps.Clone(b.state)
	b.refine(e.Left, true)
	x := b.eval(e.Right, want)
	if x.typ == voidType || x.mode != plain || x.ephemeral {
		e.Fail("conditional expression requires plain values")
	}

	out := b.snapshotToSlot(x.loc)
	b.releaseSince(base)
	yes := b.state
	b.jump(end)
	b.mark(no)
	b.state = before
	b.refine(e.Left, false)
	y := b.eval(e.Other, x.typ)
	b.require(y, x.typ)
	if y.mode != plain || y.ephemeral {
		e.Fail("conditional expression requires plain values")
	}
	b.copy(out, y.loc)
	b.releaseSince(base)
	b.mark(end)
	b.state = b.join(yes, b.state)
	return makeValue(x.typ, out)
}

func (b *builder) present(v value) value {
	if v.typ.kind == nullable && v.binding != nil && b.state[v.binding].tag == 1 {
		v.loc = v.typ.payload(v.loc)
		v.typ = v.typ.elem.typ
		v.bounds = v.typ.limits
		v.readonly = true
	}

	return v
}

func (b *builder) coerce(v value, t *typ) value {
	if v.typ == t {
		return v
	}

	if t.kind == nullable && t.elem.typ == v.typ {
		if v.mode != plain || v.ephemeral {
			b.pos.Fail("nullable storage requires a plain value")
		}

		dst := b.temp(t.layout)
		b.copy(t.payload(dst), v.loc)
		b.copy(t.flag(dst), ir.Imm(ir.Byte, 1))
		return makeValue(t, dst)
	}
	v = b.present(v)
	b.require(v, t)
	return v
}

func (b *builder) fallback(e *syntax.Expr, want *typ) value {
	base := len(b.temps)
	v := b.eval(e.Left, nil)
	if v.typ.kind != nullable {
		e.Fail("?? requires a nullable value")
	}

	t := v.typ.elem.typ
	out := b.temp(t.layout)
	absent, end := b.label(), b.label()
	b.branch(ir.Unless, v.typ.flag(v.loc), absent)
	b.copy(out, v.typ.payload(v.loc))
	b.jump(end)
	b.mark(absent)
	skip := maps.Clone(b.state)
	y := b.eval(e.Right, t)
	b.require(y, t)
	if y.mode != plain || y.ephemeral || t.kind == class {
		e.Fail("?? requires plain values")
	}
	b.copy(out, y.loc)
	b.releaseSince(base)
	b.mark(end)
	b.state = b.join(skip, b.state)
	return makeValue(t, out)
}

func (b *builder) assignAbsent(s *syntax.Stmt, dst value) {
	t := dst.typ
	if t.kind != nullable {
		s.Fail("??= requires nullable storage")
	}

	end := b.label()
	b.branch(ir.If, t.flag(dst.loc), end)
	skip := maps.Clone(b.state)
	v := b.coerce(b.eval(s.Right, t.elem.typ), t)
	b.copy(dst.loc, v.loc)
	b.releaseTemps()
	b.mark(end)
	b.state = b.join(skip, b.state)
}

func (b *builder) length(v value) value {
	if v.typ.kind == array {
		return intValue(longType, big.NewInt(int64(v.typ.length)))
	}
	switch v.typ.kind {
	case list, slice, text:
		return makeValue(longType, b.snapshot(v.loc.At(8, ir.I64)))
	}
	b.pos.Fail("%s has no length", v.typ.name)
	return noValue()
}
