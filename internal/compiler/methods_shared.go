package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) adopt(base *syntax.Expr, args []*syntax.Expr) value {
	b.arity(base.Text+".adopt", args, 1)
	handle := b.resolve(b.file, &syntax.Type{
		Pos:  base.Pos,
		Name: base.Text,
		Args: base.Types,
	}, b.genericTypes())
	elem := handle.typ.elem
	target := b.eval(args[0], elem.typ)
	b.require(target, elem.typ)
	if target.pooled || target.depends != nil {
		args[0].Fail("adoption requires an independent heap allocation")
	}

	if target.immutable && !elem.immutable {
		args[0].Fail("cannot discard @immutable on adoption")
	}

	// Adoption consumes its input on both paths. Failure to allocate a
	// header still invokes the target's ordinary destructor.
	target = b.transfer(target, false)
	out := b.runtimeResult(handle, "atl_shared_new", target.loc)
	ready := b.label()
	b.branch(ir.Unless, out.typ.flag(out.loc), ready)
	b.destroy(target)
	b.mark(ready)
	return out
}

func (b *builder) sharedMethod(x value, name string, args []*syntax.Expr) value {
	b.arity(name, args, 0)
	if name == "release" {
		b.consume(x)
		b.destroy(x)
		return noValue()
	}

	if x.mode == owned && x.binding == nil {
		b.pos.Fail("bind the shared handle before calling %s", name)
	}

	header := x.loc.At(0, ir.Pointer)
	switch name {
	case "retain":
		out := makeValue(x.typ, b.temp(x.typ.layout))
		b.copy(out.loc.At(0, ir.Pointer), b.call("atl_shared_retain", ir.Pointer, header))
		return out
	case "value":
		elem := x.typ.elem
		elem.mode = borrow
		return value{
			spec:     elem,
			loc:      b.deref(header, ir.Pointer),
			source:   x.origin(),
			readonly: true,
		}
	}
	b.pos.Fail("unknown Shared method %s", name)
	return noValue()
}

func (b *builder) releaseShared(v value) {
	target := b.call("atl_shared_release", ir.Pointer, v.loc.At(0, ir.Pointer))
	done := b.label()
	b.branch(ir.Unless, target, done)
	b.destroy(makeValue(v.typ.elem.typ, target))
	b.mark(done)
}
