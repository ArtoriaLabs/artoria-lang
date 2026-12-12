package compiler

import (
	"maps"
	"math/big"
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) statement(s *syntax.Stmt) bool {
	switch s.Op {
	case "var", "const":
		b.declareLocal(s)
		return true
	case "defer":
		b.schedule(s)
		return true
	case "for", "while":
		return b.iterate(s)
	}
	checkAttrs(s.Attrs, "")
	switch s.Op {
	case "return":
		b.returnValue(s.Right)
		return false
	case "return_err":
		b.returnError(s.Right)
		return false
	case "block":
		return b.block(s.Body)
	case "expr":
		if b.base != nil && b.baseStatement(s.Left) {
			return true
		}

		v := b.eval(s.Left, nil)
		if v.typ.kind == result {
			s.Fail("unhandled Result, propagate, inspect or explicitly ignore the error")
		}

		if v.typ != voidType {
			s.Fail("unused value of type %s", v.spec)
		}
	case "if":
		return b.conditional(s)
	case "switch_err", "switch":
		return b.dispatch(s)
	case "break", "continue":
		b.loopExit(s)
		return false
	default:
		b.assign(s)
	}
	return true
}

func (b *builder) declareLocal(s *syntax.Stmt) {
	checkName(s.Pos, s.Name)
	checkAttrs(s.Attrs, "borrow borrow_mut owned readonly allocator")
	declared := b.resolve(b.file, s.Type, b.genericTypes())
	var v value
	if a := s.Attrs.Get("allocator"); a != nil {
		v = b.allocate(s, a)
	} else if s.Right == nil {
		if s.Op == "const" || s.Type == nil || declared.mode != plain ||
			!declared.typ.plainData() && declared.typ != stringType {
			s.Fail("initializer required for %s", s.Name)
		}
		v = makeValue(declared.typ, b.temp(declared.typ.layout))
		b.zero(v.loc)
	} else {
		v = b.eval(s.Right, declared.typ)
	}

	if v.typ == voidType {
		s.Fail("cannot bind a void expression")
	}

	if s.Type != nil {
		v = b.coerce(v, declared.typ)
	} else {
		declared = v.spec
		if v.typ.plainData() {
			declared.mode = plain
		}
	}

	explicit := access(s.Attrs)
	if explicit == plain && s.Type != nil {
		explicit = access(s.Type.Attrs)
	}

	if explicit != plain {
		declared.mode = explicit
	}

	if v.immutable {
		declared.immutable = true
	}

	sym := &binding{
		spec:     declared,
		name:     s.Name,
		pos:      s.Pos,
		readonly: s.Attrs.Has("readonly") || s.Op == "const",
	}
	f := fact{
		bounds: v.bounds,
	}
	if v.typ.kind == result && s.Right != nil && s.Right.Op == "? return" {
		f.tag = -1
	}

	if s.Op == "const" && !v.loc.IsConst() && !v.literal {
		s.Fail("const requires a constant initializer")
	}
	switch declared.mode {
	case owned:
		sym.depends = v.depends
		sym.pooled = v.pooled
		if v.mode != owned {
			s.Fail("expected owned initializer for %s", s.Name)
		}

		if v.ephemeral && v.typ.kind == result {
			s.Fail("borrowed result would outlive a temporary")
		}
		b.transfer(v, false)
		if v.typ.kind == result && v.source != nil {
			sym.source = v.source
		}
	case borrow, mutable:
		b.requireComplete(v)
		if v.ephemeral || v.mode == owned && v.binding == nil {
			s.Fail("borrow would outlive its temporary owner")
		}

		if declared.mode == mutable {
			b.writable(v)
			b.invalidate(v)
		}
		sym.source = v.origin()
		if v.mode == owned && explicit == plain {
			s.Fail("use @borrow to alias an owner")
		}

		if (explicit != plain || declared.mode == mutable) && (v.binding != nil || v.source != nil) &&
			v.typ.kind != class &&
			v.typ.kind != slice &&
			v.typ.kind != contract &&
			!v.typ.optionalRef() &&
			v.typ.kind != text {
			sym.loc = v.loc
		}
	default:
		if v.mode == owned {
			s.Fail("an owner cannot be copied")
		}

		if v.mode != plain && !v.typ.plainData() || v.ephemeral {
			s.Fail("borrowed storage requires a borrow binding")
		}
	}
	if s.Op == "const" {
		sym.constant = &v
	} else if !sym.loc.Valid() {
		sym.loc = b.code.Local(s.Name, v.typ.layout)
		b.copy(sym.loc, v.loc)
	}
	b.bind(sym, f)
}

func (b *builder) assign(s *syntax.Stmt) {
	if b.initializeField(s) {
		return
	}

	if s.Left.Op != "name" && s.Left.Op != "." {
		s.Fail("assignment requires a local or field, use .set(index, value) for checked indexing")
	}

	if s.Op == "=" && s.Left.Op == "name" {
		if s.Left.Text == "_" {
			v := b.eval(s.Right, nil)
			if v.mode == owned || !v.typ.plainData() {
				s.Fail("_ can discard only a plain value, handle errors and owners explicitly")
			}

			return
		}

		sym := b.lookup(s.Left.Text)
		if sym.mode == owned && b.state[sym].dead && !sym.readonly {
			v := b.eval(s.Right, sym.typ)
			b.require(v, sym.typ)
			if v.depends != sym.depends || v.source != sym.source {
				s.Fail("cannot change stored dependencies during reassignment")
			}
			b.transfer(v, false)
			b.copy(sym.loc, v.loc)
			b.state[sym] = fact{
				bounds: v.bounds,
			}
			return
		}
	}

	dst := b.eval(s.Left, nil)
	b.writable(dst)
	if dst.mode == owned || dst.payload {
		s.Fail("cannot overwrite a live owner or Result payload")
	}

	if s.Op == "??=" {
		b.assignAbsent(s, dst)
		return
	}

	x := dst
	if s.Op != "=" {
		x = b.freeze(x)
	}

	v := b.coerce(b.eval(s.Right, dst.typ), dst.typ)
	if v.mode == owned || v.ephemeral || v.mode != plain && !v.typ.plainData() {
		s.Fail("assignment would copy owned or borrowed storage")
	}

	if s.Op != "=" {
		v = b.binaryOp(operators[strings.TrimSuffix(s.Op, "=")], x, v)
	}
	b.copy(dst.loc, v.loc)
	if dst.binding != nil && !dst.binding.global {
		if dst.mode == mutable {
			b.invalidate(dst)
		}

		f := b.state[dst.binding]
		f.bounds = v.bounds
		f.tag = 0
		b.state[dst.binding] = f
	}
}

func (b *builder) conditional(s *syntax.Stmt) bool {
	other, end := b.label(), b.label()
	cond := b.eval(s.Right, nil)
	test := b.truth(cond)
	b.releaseTemps()
	b.branch(ir.Unless, test, other)
	before := maps.Clone(b.state)
	b.refine(s.Right, true)
	yes := b.block(s.Body)
	var left flow
	if yes {
		left = b.state
		b.jump(end)
	}
	b.mark(other)
	b.state = before
	b.refine(s.Right, false)
	no := b.block(s.Else)
	if !no {
		b.state = nil
	}
	b.state = b.join(left, b.state)
	b.mark(end)
	return yes || no
}

func (b *builder) refine(e *syntax.Expr, yes bool) {
	if e.Op == "unary" && e.Text == "!" {
		b.refine(e.Left, !yes)
		return
	}

	if e.Op == "&&" && yes || e.Op == "||" && !yes {
		if !b.stale[e] {
			b.refine(e.Left, yes)
		}
		b.refine(e.Right, yes)
		return
	}

	if e.Op == "call" && e.Left.Op == "." && e.Left.Left.Op == "name" {
		s := b.locals[e.Left.Left.Text]
		if s != nil && s.typ.kind == result &&
			(e.Left.Text == "is_error" || e.Left.Text == "is_err_of" && yes) {
			f := b.state[s]
			f.tag = 1
			if yes {
				f.tag = -1
			}
			b.state[s] = f
		}

		return
	}

	if e.Op == "name" {
		s := b.locals[e.Text]
		if s != nil && s.typ.kind == integer && s.mode == plain && s.source == nil {
			op := "=="
			if yes {
				op = "!="
			}

			f := b.state[s]
			f.bounds = f.bounds.Refine(op, new(big.Int))
			b.state[s] = f
		}

		if yes && s != nil && s.typ.kind == nullable && (s.mode != mutable || s.typ.optionalRef()) {
			f := b.state[s]
			f.tag = 1
			b.state[s] = f
		}

		return
	}

	if operators[e.Op] < ir.Eq || e.Left.Op != "name" {
		return
	}

	s := b.locals[e.Left.Text]
	if s == nil || !s.typ.optionalRef() && (s.mode == mutable || s.source != nil) {
		return
	}

	f := b.state[s]
	op := e.Op
	if !yes {
		op = map[string]string{
			"==": "!=",
			"!=": "==",
			"<":  ">=",
			"<=": ">",
			">":  "<=",
			">=": "<",
		}[op]
	}

	if n, ok := b.comparisons[e]; ok && s.typ.kind == integer && s.mode == plain {
		f.bounds = f.bounds.Constrain(op, n)
	}

	if s.typ.kind == nullable && e.Right.Op == "name" && e.Right.Text == "null" {
		f.tag = 1
		if op == "==" {
			f.tag = -1
		}
	}
	b.state[s] = f
}
