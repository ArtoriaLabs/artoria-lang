package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

// A little-endian scalar access on x64 is one unaligned load or store
// after the complete byte range has been checked.
func (b *builder) byteOrder(x value, callee *syntax.Expr, args []*syntax.Expr) value {
	name := callee.Text
	data, n, elem := b.contents(x)
	if elem != byteType {
		callee.Fail("%s requires bytes", name)
	}

	write := name != "read_le"
	if write {
		b.writable(x)
		if x.typ == stringType || x.typ.elem.immutable || len(callee.Types) != 0 {
			callee.Fail("expected writable bytes and an inferred scalar type")
		}
	}

	defer b.protect(x)()
	var index ir.Value
	var item value
	if name == "append_le" {
		b.arity(name, args, 1)
		if x.typ.kind != list {
			callee.Fail("append_le requires List<uint8>")
		}
		item = b.eval(args[0], nil)
	} else if write {
		b.arity(name, args, 2)
		index = b.snapshot(b.indexArg(args[0]))
		item = b.eval(args[1], nil)
	} else {
		b.arity(name, args, 1)
		if len(callee.Types) != 1 {
			callee.Fail("read_le requires a scalar type")
		}
		item.spec = b.resolve(b.file, callee.Types[0], b.genericTypes())
		index = b.indexArg(args[0])
	}

	if item.typ.kind != integer && item.typ.kind != floating || !write && item.mode != plain {
		callee.Fail("%s requires an integer or floating-point value", name)
	}

	width := ir.Int(item.typ.layout.Size)
	if name == "append_le" {
		return b.runtimeResult(
			valueSpec(voidType),
			"atl_extend",
			b.address(x.loc),
			b.address(item.loc),
			width,
			ir.Int(1),
		)
	}

	element := item.typ
	if write {
		element = voidType
	}

	out := b.newResult(valueSpec(element))
	fail, end := b.label(), b.label()
	b.branch(ir.If, b.op(ir.Lt, ir.Byte, n, width), fail)
	last := b.op(ir.Sub, ir.I64, n, width)
	b.branch(ir.If, b.op(ir.Gt, ir.Byte, b.cast(index, ir.Word), b.cast(last, ir.Word)), fail)
	ptr := b.op(ir.Add, ir.Pointer, data, index)
	loc := ptr.Deref(item.typ.layout)
	if write {
		b.copy(loc, item.loc)
	} else {
		b.copy(out.typ.payload(out.loc), loc)
	}
	b.zero(out.typ.flag(out.loc))
	b.jump(end)
	b.mark(fail)
	b.setError(out, "byte range out of bounds", errBounds)
	b.mark(end)
	return out
}
