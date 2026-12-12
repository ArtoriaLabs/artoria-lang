package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (t *typ) elementView(elem *typ) spec {
	s := valueSpec(elem)
	if t.elem.mode != plain {
		s.mode = borrow
	}
	s.immutable = t.elem.immutable
	return s
}

// Ownership passes to the operation before it can fail. The caller never
// regains a moved value based on the runtime tag of the returned Result.
func (b *builder) elementArgument(elem spec, arg *syntax.Expr) value {
	item := b.coerce(b.eval(arg, elem.typ), elem.typ)
	if elem.mode == owned {
		if item.depends != nil || item.immutable && !elem.immutable {
			arg.Fail("cannot discard an element dependency or @immutable")
		}
		item = b.transfer(item, false)
	}
	item.loc = b.snapshotToSlot(item.loc)
	return item
}

// Remove the slot from the live prefix before calling its destructor.
// A plain list never emits this loop.
func (b *builder) dropTail(x value, keep ir.Value) {
	count := x.loc.At(8, ir.I64)
	start, end := b.label(), b.label()
	b.mark(start)
	b.branch(ir.If, b.op(ir.Eq, ir.Byte, count, keep), end)
	b.copy(count, b.op(ir.Sub, ir.I64, count, ir.Int(1)))
	t := x.typ.elem.typ
	loc := b.element(x.loc.At(0, ir.Pointer), count, t)
	b.destroy(makeValue(t, loc))
	b.jump(start)
	b.mark(end)
}

func (b *builder) pop(x value) value {
	out := b.newResult(x.typ.elem)
	count := x.loc.At(8, ir.I64)
	empty, end := b.label(), b.label()
	b.branch(ir.Unless, count, empty)
	b.copy(count, b.op(ir.Sub, ir.I64, count, ir.Int(1)))
	item := b.element(x.loc.At(0, ir.Pointer), count, x.typ.elem.typ)
	b.copy(out.typ.payload(out.loc), item)
	b.zero(out.typ.flag(out.loc))
	b.jump(end)
	b.mark(empty)
	b.setError(out, "pop from empty list", errBounds)
	b.mark(end)
	return out
}

func (b *builder) changeList(x value, name string, args []*syntax.Expr) value {
	if name == "insert" {
		b.arity(name, args, 2)
	} else {
		b.arity(name, args, 1)
	}

	elem := x.typ.elem
	width := ir.Int(elem.typ.layout.Size)
	listAddr := b.address(x.loc)
	switch name {
	case "remove", "swap_remove":
		index := b.indexArg(args[0])
		swap := booleanValue(name == "swap_remove")
		return b.runtimeResult(elem, "atl_list_take", listAddr, index, width, swap.loc)
	case "resize":
		if elem.mode != plain || !elem.typ.plainData() {
			b.pos.Fail("resize requires a list of plain values")
		}

		n := b.indexArg(args[0])
		return b.runtimeResult(valueSpec(voidType), "atl_resize", listAddr, n, width)
	case "reserve":
		capacity := b.indexArg(args[0])
		return b.runtimeResult(valueSpec(voidType), "atl_reserve", listAddr, capacity, width)
	}

	var index ir.Value
	if name == "insert" {
		index = b.snapshot(b.indexArg(args[0]))
	}

	item := b.elementArgument(elem, args[len(args)-1])
	var out value
	switch name {
	case "append_reserved":
		out = b.appendReserved(x, item)
	case "insert":
		out = b.runtimeResult(
			valueSpec(voidType),
			"atl_list_insert",
			listAddr,
			index,
			b.address(item.loc),
			width,
		)
	default:
		out = b.runtimeResult(
			valueSpec(voidType),
			"atl_append",
			listAddr,
			b.address(item.loc),
			width,
		)
	}

	if elem.mode == owned {
		ok := b.label()
		b.branch(ir.Unless, out.typ.flag(out.loc), ok)
		b.destroy(item)
		b.mark(ok)
	}

	return out
}

func (b *builder) appendReserved(x, item value) value {
	out := b.newResult(valueSpec(voidType))
	count := x.loc.At(8, ir.I64)
	capacity := x.loc.At(16, ir.I64)
	full, end := b.label(), b.label()
	b.branch(ir.If, b.op(ir.Ge, ir.Byte, count, capacity), full)
	dst := b.element(x.loc.At(0, ir.Pointer), count, item.typ)
	b.copy(dst, item.loc)
	b.copy(count, b.op(ir.Add, ir.I64, count, ir.Int(1)))
	b.zero(out.typ.flag(out.loc))
	b.jump(end)
	b.mark(full)
	b.setError(out, "list capacity exceeded", errBounds)
	b.mark(end)
	return out
}
