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
			fn := b.instantiate(sym, callee.Types)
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

	if callee.Op != "." {
		e.Fail("expected a function or method")
	}

	base := callee.Left
	if base.Op == "name" && b.locals[base.Text] == nil {
		if t := b.primitives[base.Text]; t != nil && (name == "try_from" || name == "wrap") {
			return b.convert(t, name, args)
		}

		if base.Text == "List" && name == "new" {
			return b.newList(base, args)
		}

		if sym := b.file.symbols[base.Text]; sym != nil && sym.record != nil {
			r := sym.record
			if name == "new" {
				return b.newClass(r, args)
			}

			fn := r.methods[name]
			if fn == nil || !fn.decl.Attrs.Has("static") {
				e.Fail("unknown static method %s.%s", base.Text, name)
			}

			return b.userCall(fn, nil, args)
		}

		if base.Text == "os" || base.Text == "math" || base.Text == "hash" {
			return b.nativeCall(base.Text, name, args)
		}
	}

	x := b.present(b.eval(base, nil))
	if name == "take_string" && e == b.returnExpr && x.binding != nil {
		f := b.state[x.binding]
		f.onError = false
		b.state[x.binding] = f
	}

	if name == "destroy" {
		b.arity(name, args, 0)
		b.transfer(x, true)
		b.destroy(x)
		return noValue()
	}
	switch x.typ.kind {
	case integer, decimal:
		return b.numberMethod(name, x, args)
	case result:
		return b.resultMethod(x, name, args)
	case failure:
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
		return b.collectionMethod(x, name, args)
	case structure, class, enumeration:
		fn := x.typ.record.methods[name]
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
	if fn.decl.Attrs.Has("depends") {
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
	case text:
		b.invoke("atl_text_drop", b.address(v.loc))
	case list:
		if v.typ.elem.mode == owned {
			b.dropTail(v, ir.Int(0))
		}
		b.invoke("atl_list_drop", b.address(v.loc))
	case class:
		if fn := v.typ.record.methods["destroy"]; fn != nil {
			b.invoke(fn.name, v.loc)
		}
		b.invoke("free", v.loc)
	default:
		b.pos.Fail("%s has no destroy method", v.typ.name)
	}
}
