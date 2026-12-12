package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) arity(name string, args []*syntax.Expr, n int) {
	if len(args) != n {
		b.pos.Fail("%s expects %d arguments, got %d", name, n, len(args))
	}
}

func (b *builder) invokeExpr(e *syntax.Expr) value {
	callee, args := e.Left, e.Args
	name := callee.Text
	if callee.Op == "name" {
		if sym := b.file.symbols[name]; sym != nil && sym.decl.Kind == "func" {
			fn := b.instantiate(sym, callee, args)
			return b.userCall(fn, nil, args)
		}

		if t := b.primitives[name]; t != nil {
			return b.convert(t, "", args)
		}
		switch name {
		case "move":
			b.arity(name, args, 1)
			v := b.eval(args[0], nil)
			return b.transfer(v, true)
		case "len":
			b.arity(name, args, 1)
			return b.length(b.eval(args[0], nil))
		case "print", "println", "eprintln":
			return b.print(name, args)
		case "assert":
			b.effect("assert")
			if len(args) < 1 || len(args) > 2 {
				e.Fail("assert expects a condition and optional literal message")
			}

			message := "assertion failed"
			if len(args) > 1 {
				if args[1].Op != "string" {
					args[1].Fail("assert message must be a string literal")
				}
				message = args[1].Text
			}

			test := b.truth(b.eval(args[0], nil))
			ok := b.label()
			b.branch(ir.If, test, ok)
			b.invoke("atl_assert_fail", b.message(message), b.site())
			b.mark(ok)
			return noValue()
		}
		e.Fail("unknown function %q", name)
	}

	if callee.Op == "?." {
		return b.optionalMember(callee, e)
	}

	if callee.Op != "." {
		e.Fail("expected a function or method")
	}

	base := callee.Left
	if base.Op == "name" && b.locals[base.Text] == nil {
		if t := b.primitives[base.Text]; t != nil && (name == "try_from" || name == "wrap") {
			return b.convert(t, name, args)
		}

		if t := b.primitives[base.Text]; t != nil && t.kind == floating && name == "parse" {
			b.arity(name, args, 1)
			text := b.eval(args[0], stringType)
			b.require(text, stringType)
			return b.runtimeResult(
				valueSpec(t),
				"atl_float_parse",
				b.address(text.loc),
				ir.Int(t.layout.Size),
			)
		}

		if t := b.primitives[base.Text]; t != nil && t.kind == floating && name == "from_bits" {
			b.arity(name, args, 1)
			word := b.floatWord(t)
			x := b.eval(args[0], word)
			b.require(x, word)
			return makeValue(t, b.op(ir.Bitcast, t.layout, x.loc, ir.Value{}))
		}

		if base.Text == "Thread" && name == "start" {
			return b.startThread(args)
		}

		if base.Text == "Arena" && name == "new" {
			b.arity("Arena.new", args, 1)
			return b.runtimeResult(
				valueSpec(arenaType),
				"atl_list_new",
				b.indexArg(args[0]),
				ir.Int(1),
			)
		}

		if base.Text == "Shared" && name == "adopt" {
			return b.adopt(base, args)
		}

		if base.Text == "List" && name == "new" {
			return b.newList(base, args)
		}

		if sym := b.file.symbols[base.Text]; sym != nil && sym.record != nil {
			r := b.receiverRecord(sym, base)
			if name == "new" {
				return b.construct(r, args, nil)
			}

			fn := r.method(name)
			if fn == nil || !fn.decl.Attrs.Has("static") {
				e.Fail("unknown static method %s.%s", base.Text, name)
			}

			return b.userCall(fn, nil, args)
		}

		if base.Text == "raw" && b.options.Runtime {
			return b.rawMemory(callee, args)
		}

		if base.Text == "os" || base.Text == "math" || base.Text == "hash" {
			return b.nativeCall(base.Text, name, args)
		}
	}

	return b.method(e, b.present(b.eval(base, nil)))
}

func (b *builder) method(e *syntax.Expr, x value) value {
	callee, args := e.Left, e.Args
	name := callee.Text
	if name == "take_string" && e == b.returnExpr && x.binding != nil {
		f := b.state[x.binding]
		f.onError = false
		b.state[x.binding] = f
	}

	if x.typ.kind == shared {
		return b.sharedMethod(x, name, args)
	}

	if x.typ.kind == thread {
		return b.joinThread(x, name, args)
	}

	if name == "destroy" {
		b.arity(name, args, 0)
		b.transfer(x, true)
		b.destroy(x)
		return noValue()
	}
	switch x.typ.kind {
	case arena:
		if name == "reset" {
			b.arity(name, args, 0)
			b.writable(x)
			b.zero(x.loc.At(8, ir.I64))
			return noValue()
		}
	case reprWriter:
		if name == "write" {
			b.writable(x)
			b.writeArgs(b.address(x.loc), args, false)
			return noValue()
		}
	case floating:
		if name == "bits" {
			b.arity(name, args, 0)
			word := b.floatWord(x.typ)
			return makeValue(word, b.op(ir.Bitcast, word.layout, x.loc, ir.Value{}))
		}
	case integer, decimal:
		return b.numberMethod(name, x, args)
	case result:
		return b.resultMethod(x, name, args)
	case failure:
		if name == "is_err_of" {
			b.arity(name, args, 1)
			return makeValue(boolType, b.errorMatch(x, args[0]))
		}

		if name == "error" {
			b.arity(name, args, 0)
			return value{
				spec: spec{
					typ:  stringType,
					mode: borrow,
				},
				loc:      x.loc.At(0, ir.Text),
				source:   x.origin(),
				readonly: true,
			}
		}
	case text, list, array, slice:
		if name == "read_le" || name == "write_le" || name == "append_le" {
			return b.byteOrder(x, callee, args)
		}

		return b.collectionMethod(x, name, args)
	case structure, resource, class, enumeration, contract:
		fn := x.typ.record.method(name)
		if fn != nil && !fn.decl.Attrs.Has("static") && name != "new" {
			return b.userCall(fn, &x, args)
		}
	}
	e.Fail("unknown method %s.%s", x.typ.name, name)
	return noValue()
}

func (b *builder) userCall(fn *function, receiver *value, args []*syntax.Expr) value {
	params, source, ephemeral := b.arguments(fn, receiver, args)
	out := b.callATL(fn, params)
	if fn.pooled || fn.decl.Attrs.Has("depends") {
		out.pooled = fn.pooled
		if ephemeral {
			b.pos.Fail("returned owner would depend on a temporary")
		}
		out.depends = source
		return out
	}
	out.source = source
	out.ephemeral = ephemeral
	return out
}

func (b *builder) arguments(
	fn *function,
	receiver *value,
	args []*syntax.Expr,
) ([]ir.Value, *binding, bool) {
	if fn.file != b.file && fn.decl.Attrs.Has("private") {
		b.pos.Fail("method %s is private", fn.decl.Name)
	}

	skip := 0
	if receiver != nil {
		skip = 1
	}
	b.arity(fn.decl.Name, args, len(fn.params)-skip)
	start := len(b.loans)
	var source *binding
	var ephemeral bool
	var owners []value
	params := make([]ir.Value, 0, len(fn.params))
	for i, param := range fn.params {
		var v value
		if i < skip {
			v = *receiver
		} else {
			v = b.eval(args[i-skip], param.typ)
		}
		v = b.coerce(v, param.typ)
		b.requireComplete(v)
		arg := v.loc
		switch param.mode {
		case owned:
			if v.depends != nil {
				b.pos.Fail("cannot pass an owner with a retained dependency")
			}

			if v.immutable && !param.immutable {
				b.pos.Fail("cannot discard @immutable")
			}

			if v.binding != nil {
				b.pos.Fail("use move(%s) to pass an owner", v.binding.name)
			}
			owners = append(owners, v)
			arg = b.freeze(v).loc
		case borrow, mutable:
			if v.mode == owned && v.binding == nil && !v.ephemeral {
				b.pos.Fail("bind the owner before borrowing it")
			}

			if param.mode == mutable {
				b.writable(v)
				b.invalidate(v)
			}

			if param.name == fn.dependency {
				source = v.origin()
				ephemeral = v.ephemeral
				if v.mode == plain && v.typ == stringType && v.source == nil {
					source = nil
				}
			}

			if root := v.origin(); root != nil {
				// A reserved mutable argument may be read to compute a later
				// value argument, but cannot alias another borrow at the call.
				for _, earlier := range b.loans[start:] {
					if earlier.mutable && earlier.source.overlaps(root) {
						b.pos.Fail("conflicting argument borrows of %q", root.name)
					}
				}
				b.loans = append(b.loans, loan{
					root,
					param.mode == mutable,
				})
			}

			if param.typ.kind != class {
				arg = b.address(arg)
			}
		case plain:
			if v.mode == owned || v.mode != plain && !v.typ.plainData() {
				b.pos.Fail("cannot copy %s into %s", v.spec, param.name)
			}
			arg = b.freeze(v).loc
		}
		if arg.Type.Kind == ir.Block {
			arg = b.address(arg)
		}
		params = append(params, arg)
	}
	b.loans = b.loans[:start]
	for _, v := range owners {
		b.transfer(v, false)
	}
	return params, source, ephemeral
}

func (b *builder) invalidate(v value) {
	root := v.origin()
	if _, tracked := b.state[root]; tracked {
		b.mutations++
		f := b.state[root]
		f.bounds = root.typ.limits
		f.tag = 0
		b.state[root] = f
	}
}

func (b *builder) destroy(v value) {
	switch v.typ.kind {
	case shared:
		b.releaseShared(v)
	case arena:
		b.invoke("atl_list_drop", b.address(v.loc))
	case text:
		b.invoke("atl_text_drop", b.address(v.loc))
	case list:
		if v.typ.elem.mode == owned {
			b.dropTail(v, ir.Int(0))
		}
		b.invoke("atl_list_drop", b.address(v.loc))
	case resource:
		b.invoke(v.typ.record.methods["destroy"].name, b.address(v.loc))
	case class:
		if b.base != nil && v.binding == b.base {
			b.destroyBase(v)
			return
		}

		if fn := v.typ.record.methods["destroy"]; fn != nil {
			b.invoke(fn.name, v.loc)
		}

		if !v.pooled {
			b.invoke("atl_free", v.loc)
		}
	default:
		b.pos.Fail("%s has no destroy method", v.typ.name)
	}
}
