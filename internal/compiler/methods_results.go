package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) newResult(s spec) value {
	t := b.resultType(s)
	return makeValue(t, b.temp(t.layout))
}

// Native helpers return a byte discriminator and write the active payload
// into caller storage. The tag's offset varies with the concrete success type.
func (b *builder) runtimeResult(s spec, name string, args ...ir.Value) value {
	v := b.newResult(s)
	params := append([]ir.Value{
		v.loc.Addr(),
		b.site(),
	}, args...)
	flag := b.call(name, ir.Byte, params...)
	b.copy(v.typ.flag(v.loc), flag)
	return v
}

func (b *builder) setError(v value, message string, code int) {
	b.invoke("atl_error", b.address(v.loc), b.message(message), b.site(), ir.Int(code), ir.Int(0))
	b.copy(v.typ.flag(v.loc), ir.Imm(ir.Byte, 1))
}

func (b *builder) returningResult() *typ {
	if b.fn == nil || b.fn.result.typ.kind != result {
		b.pos.Fail("error propagation requires a Result return type")
	}

	return b.fn.result.typ
}

func (b *builder) resultMember(v value, name string) value {
	if v.binding == nil {
		b.pos.Fail("bind the Result before inspecting it")
	}

	f := b.state[v.binding]
	switch name {
	case "error":
		if f.tag != -1 {
			b.pos.Fail(".error requires a proven failure, check .is_error() first")
		}

		return value{
			spec: spec{
				typ:  errorType,
				mode: borrow,
			},
			loc:      v.loc.At(0, errorType.layout),
			source:   v.binding,
			readonly: true,
		}
	case "value":
		if f.tag != 1 || v.typ.elem.typ == voidType {
			b.pos.Fail(".value requires a proven success, check .is_error() first")
		}

		return value{
			spec:     v.typ.elem,
			loc:      v.typ.payload(v.loc),
			binding:  v.binding,
			payload:  true,
			depends:  v.depends,
			pooled:   v.pooled,
			readonly: true,
			bounds:   v.typ.elem.typ.limits,
		}
	}
	b.pos.Fail("Result has no member %q", name)
	return noValue()
}

func (b *builder) errorMatch(v value, target *syntax.Expr) ir.Value {
	if target.Op != "." || target.Left.Op != "name" || target.Left.Text != "errors" ||
		errorsByName[target.Text] == 0 {
		target.Fail("expected an error identity such as errors.Overflow")
	}

	failed := ir.Imm(ir.Byte, 1)
	if v.typ.kind == result {
		failed = v.typ.flag(v.loc)
	}

	return b.call(
		"atl_matches",
		ir.Byte,
		b.address(v.loc),
		failed,
		ir.Int(errorsByName[target.Text]),
	)
}

func (b *builder) resultMethod(v value, name string, args []*syntax.Expr) value {
	switch name {
	case "on_error":
		b.arity(name, args, 1)
		b.observeError(v, args[0])
		return v
	case "is_error", "is_err_of":
		if v.binding == nil {
			b.pos.Fail("bind the Result before inspecting it")
		}

		if name == "is_err_of" {
			b.arity(name, args, 1)
			return makeValue(boolType, b.errorMatch(v, args[0]))
		}
		b.arity(name, args, 0)
		return makeValue(boolType, b.snapshot(v.typ.flag(v.loc)))
	case "ignore_error":
		b.arity(name, args, 0)
		if v.typ.elem.mode == owned && (v.binding == nil || b.state[v.binding].tag != -1) {
			b.pos.Fail("cannot discard an owned success payload")
		}
		b.consume(v)
		ok := b.label()
		b.branch(ir.Unless, v.typ.flag(v.loc), ok)
		b.invoke("atl_error_drop", b.address(v.loc))
		b.mark(ok)
		return noValue()
	case "return_err":
		t := b.returningResult()
		if len(args) > 1 || len(args) == 1 && args[0].Op != "string" {
			b.pos.Fail(".return_err() takes an optional literal context")
		}
		b.consume(v)
		success := b.label()
		b.branch(ir.Unless, v.typ.flag(v.loc), success)
		b.copy(b.ret.At(0, errorType.layout), v.loc.At(0, errorType.layout))
		if len(args) == 1 {
			b.invoke("atl_wrap", b.address(b.ret), b.message(args[0].Text), b.site())
		}
		b.copy(t.flag(b.ret), ir.Imm(ir.Byte, 1))
		b.exitWith(true)
		b.mark(success)
		s := v.typ.elem
		return value{
			spec:      s,
			loc:       v.typ.payload(v.loc),
			source:    v.source,
			depends:   v.depends,
			pooled:    v.pooled,
			bounds:    s.typ.limits,
			ephemeral: v.ephemeral,
		}
	}
	b.pos.Fail("unknown Result method %q", name)
	return noValue()
}

func (b *builder) observeError(v value, name *syntax.Expr) {
	sym := b.file.symbols[name.Text]
	if name.Op != "name" || len(name.Types) != 0 || sym == nil || sym.fn == nil {
		name.Fail("on_error expects a named function")
	}

	fn := sym.fn
	if fn.result.typ != voidType || len(fn.params) != 1 || fn.params[0].typ != errorType ||
		fn.params[0].mode != borrow {
		name.Fail("on_error requires a function taking Error and returning nothing")
	}

	ok := b.label()
	b.branch(ir.Unless, v.typ.flag(v.loc), ok)
	b.callATL(fn, []ir.Value{
		b.address(v.loc),
	})
	b.mark(ok)
}

func (b *builder) exitWith(failed bool) {
	var released []*binding
	for _, sym := range b.replaced {
		f := b.state[sym]
		if !f.dead {
			if f.locked {
				b.pos.Fail("cannot replace %s while a deferred call borrows its error", sym.name)
			}
			b.invoke("atl_error_drop", b.address(sym.loc))
			f.dead = true
			b.state[sym] = f
			released = append(released, sym)
		}
	}
	b.checkExit(failed)
	for _, sym := range released {
		f := b.state[sym]
		f.dead = false
		b.state[sym] = f
	}
	b.dropTemps()
	b.jump(b.exit)
}

func (b *builder) finish(failed bool) {
	t := b.fn.result.typ
	if t.kind == result {
		if failed {
			b.copy(t.flag(b.ret), ir.Imm(ir.Byte, 1))
		} else {
			b.zero(t.flag(b.ret))
		}
	}
	b.exitWith(failed)
}

func (b *builder) returnError(expr *syntax.Expr) {
	t := b.returningResult()
	code := 0
	target := expr
	if expr.Op == "call" {
		target = expr.Left
	}

	if target.Op == "." && target.Left.Op == "name" && target.Left.Text == "errors" {
		code = errorsByName[target.Text]
		if code == 0 {
			target.Fail("unknown error identity %s", target.Text)
		}

		if expr.Op != "call" {
			b.setError(value{
				spec: valueSpec(t),
				loc:  b.ret,
			}, target.Text, code)
			b.exitWith(true)
			return
		}
		b.arity(target.Text, expr.Args, 1)
		expr = expr.Args[0]
	}

	v := b.eval(expr, stringType)
	b.require(v, stringType)
	own := 0
	if v.mode == owned {
		b.transfer(v, true)
		own = 1
	} else if !v.literal {
		expr.Fail("return_err requires static text or an owned message, use an f-string")
	}
	b.invoke("atl_error", b.address(b.ret), b.address(v.loc), b.site(), ir.Int(code), ir.Int(own))
	b.finish(true)
}

func (b *builder) returnValue(expr *syntax.Expr) {
	s := b.fn.result
	if expr == nil && b.handler != nil {
		expr = &syntax.Expr{
			Pos:  b.pos,
			Op:   "name",
			Text: b.handler.name,
		}
	}

	if expr == nil {
		if s.typ != voidType && (s.typ.kind != result || s.typ.elem.typ != voidType) {
			b.pos.Fail("expected return value of type %s", s)
		}
		b.finish(false)
		return
	}

	if s.typ == voidType {
		expr.Fail("this function returns nothing")
	}

	if expr.Op == "?" {
		b.conditionalReturn(expr)
		return
	}

	b.returnExpr = expr
	v := b.eval(expr, expected(s.typ))
	b.returnExpr = nil
	if v.typ == s.typ && s.typ.kind == result {
		b.checkDependency(v)
		tag := b.state[v.binding].tag
		b.transfer(v, true)
		b.copy(b.ret, v.loc)
		if tag == 0 && b.fn.receiver != nil && b.fn.decl.Name == "new" {
			// A forwarded Result can be either exit. On failure the caller
			// frees the outer allocation without running the destructor.
			if b.base != nil {
				b.obligation(b.base, b.state[b.base], true)
			}
			for _, field := range b.fieldOwners {
				b.obligation(field, b.state[field], true)
			}
		}
		b.exitWith(tag == -1)
		return
	}

	dst := b.ret
	if s.typ.kind == result {
		dst = s.typ.payload(dst)
		s = s.typ.elem
	}
	v = b.coerce(v, s.typ)
	if s.mode == owned {
		b.checkRetained(v)
		if v.binding != nil && b.state[v.binding].onError {
			f := b.state[v.binding]
			f.onError = false
			b.state[v.binding] = f
		}
		b.transfer(v, true)
	} else if s.mode == borrow || v.typ == stringType {
		b.checkDependency(v)
	} else if v.mode == owned {
		expr.Fail("cannot return an owner as %s", s)
	}

	if v.immutable && !s.immutable && s.mode == owned {
		expr.Fail("cannot discard @immutable")
	}

	if s.typ != voidType {
		b.copy(dst, v.loc)
	}
	b.finish(false)
}

func (b *builder) checkDependency(v value) {
	b.checkRetained(v)
	if v.typ.kind == result {
		if v.source == nil && !v.ephemeral {
			return
		}
	} else if v.literal || v.mode == plain && v.typ == stringType && v.source == nil {
		return
	}

	source := v.origin()
	for source != nil && source.parent != nil {
		source = source.parent
	}
	if v.ephemeral || source == nil || !source.param || source.mode == owned ||
		source.name != b.fn.dependency {
		b.pos.Fail(
			"returned borrow must refer to static storage or its declared @borrow(parameter) source",
		)
	}
}

func (b *builder) checkRetained(v value) {
	if v.pooled != b.fn.pooled {
		b.pos.Fail("arena allocation must match the returned owner's @allocator contract")
	}

	if v.depends != nil &&
		((!b.fn.pooled && !b.fn.decl.Attrs.Has("depends")) || v.depends != b.locals[b.fn.dependency]) {
		b.pos.Fail(
			"return would erase a dependency on %s, declare @depends(parameter)",
			v.depends.name,
		)
	}
}

func (b *builder) dropTemps() {
	for i := len(b.temps) - 1; i >= 0; i-- {
		b.invoke("atl_text_drop", b.address(b.temps[i]))
	}
}

func (b *builder) releaseTemps() {
	b.releaseSince(0)
}

func (b *builder) releaseSince(base int) {
	for i := len(b.temps) - 1; i >= base; i-- {
		b.invoke("atl_text_drop", b.address(b.temps[i]))
	}
	b.temps = b.temps[:base]
}
