package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) indexArg(e *syntax.Expr) ir.Value {
	v := b.eval(e, longType)
	if v.typ.kind != integer || v.typ.layout == ir.Word {
		e.Fail("expected an index representable as int64")
	}

	return b.cast(v.loc, ir.I64)
}

func (b *builder) contents(x value) (data, count ir.Value, elem *typ) {
	if x.mode == owned && x.binding == nil && !x.ephemeral {
		b.pos.Fail("bind the owner before accessing its contents")
	}
	elem = x.typ.elem.typ
	switch x.typ.kind {
	case array:
		return b.address(x.loc), ir.Int(x.typ.length), elem
	case text:
		elem = byteType
	case list, slice:
	default:
		b.pos.Fail("%s is not a collection", x.typ.name)
	}
	return x.loc.At(0, ir.Pointer), x.loc.At(8, ir.I64), elem
}

func (b *builder) element(data, index ir.Value, elem *typ) ir.Value {
	delta := index
	if elem.layout.Size != 1 {
		delta = b.op(ir.Mul, ir.I64, index, ir.Int(elem.layout.Size))
	}

	ptr := b.op(ir.Add, ir.Pointer, data, delta)
	return ptr.Deref(elem.layout)
}

func (b *builder) index(x value, e *syntax.Expr) value {
	defer b.protect(x)()
	i := b.indexArg(e)
	data, n, t := b.contents(x)
	item := x.typ.elementView(t)
	v := b.newResult(item)
	if item.mode == borrow {
		v.source = x.origin()
		v.ephemeral = x.ephemeral
	}

	fail, end := b.label(), b.label()
	b.branch(ir.If, b.op(ir.Ge, ir.Byte, b.cast(i, ir.Word), b.cast(n, ir.Word)), fail)
	b.copy(v.typ.payload(v.loc), b.element(data, i, t))
	b.zero(v.typ.flag(v.loc))
	b.jump(end)
	b.mark(fail)
	b.setError(v, "index out of bounds", errBounds)
	b.mark(end)
	return v
}

func (b *builder) newList(base *syntax.Expr, args []*syntax.Expr) value {
	if len(args) > 1 {
		b.pos.Fail("List.new expects an optional capacity")
	}

	s := b.resolve(b.file, &syntax.Type{
		Pos:  base.Pos,
		Name: "List",
		Args: base.Types,
	}, b.genericTypes())
	n := ir.Int(0)
	if len(args) != 0 {
		n = b.indexArg(args[0])
	}

	return b.runtimeResult(s, "atl_list_new", n, ir.Int(s.typ.elem.typ.layout.Size))
}

func (b *builder) collectionMethod(x value, name string, args []*syntax.Expr) value {
	if x.mode == owned && x.binding == nil && !x.ephemeral {
		b.pos.Fail("bind the owner before calling %s", name)
	}
	switch name {
	case "get":
		b.arity(name, args, 1)
		defer b.protect(x)()
		i := b.indexArg(args[0])
		data, n, elem := b.contents(x)
		if elem.kind == nullable || x.typ.elem.mode != plain {
			b.pos.Fail("use checked indexing for borrowed or nullable elements")
		}

		t := b.composite(nullable, valueSpec(elem), 0)
		loc := b.temp(t.layout)
		absent, end := b.label(), b.label()
		b.branch(ir.If, b.op(ir.Ge, ir.Byte, b.cast(i, ir.Word), b.cast(n, ir.Word)), absent)
		b.copy(t.payload(loc), b.element(data, i, elem))
		b.copy(t.flag(loc), ir.Imm(ir.Byte, 1))
		b.jump(end)
		b.mark(absent)
		b.zero(loc)
		b.mark(end)
		return makeValue(t, loc)
	case "len":
		b.arity(name, args, 0)
		return b.length(x)
	case "clone":
		b.arity(name, args, 0)
		b.require(x, stringType)
		return b.runtimeResult(spec{
			typ:  stringType,
			mode: owned,
		}, "atl_clone", b.address(x.loc))
	case "view", "view_mut", "slice", "bytes", "text":
		return b.view(x, name, args)
	case "take_string":
		b.arity(name, args, 0)
		if x.typ.kind != list || x.typ.elem.typ != byteType {
			b.pos.Fail("take_string requires List<uint8>")
		}
		b.consume(x)
		return value{
			spec: spec{
				typ:  stringType,
				mode: owned,
			},
			loc: x.loc.At(0, ir.Text),
		}
	case "clear":
		b.arity(name, args, 0)
		if x.typ.kind != list {
			b.pos.Fail("clear requires a List")
		}
		b.writable(x)
		if x.typ.elem.mode == owned {
			b.dropTail(x, ir.Int(0))
		} else {
			b.zero(x.loc.At(8, ir.I64))
		}

		return noValue()
	case "pop":
		b.arity(name, args, 0)
		if x.typ.kind != list {
			b.pos.Fail("pop requires a List")
		}
		b.writable(x)
		return b.pop(x)
	case "truncate":
		b.arity(name, args, 1)
		if x.typ.kind != list {
			b.pos.Fail("truncate requires a List")
		}
		b.writable(x)
		defer b.protect(x)()
		n := b.indexArg(args[0])
		length := x.loc.At(8, ir.I64)
		v := b.newResult(valueSpec(voidType))
		fail, end := b.label(), b.label()
		b.branch(ir.If, b.op(ir.Gt, ir.Byte, b.cast(n, ir.Word), b.cast(length, ir.Word)), fail)
		if x.typ.elem.mode == owned {
			b.dropTail(x, b.snapshot(n))
		} else {
			b.copy(length, n)
		}
		b.zero(v.typ.flag(v.loc))
		b.jump(end)
		b.mark(fail)
		b.setError(v, "invalid list length", errBounds)
		b.mark(end)
		return v
	case "extend":
		b.arity(name, args, 1)
		if x.typ.kind != list {
			b.pos.Fail("extend requires a List")
		}

		if x.typ.elem.mode != plain {
			b.pos.Fail("extend would copy owners, append individual transfers")
		}
		b.writable(x)
		defer b.protect(x)()
		input := b.eval(args[0], nil)
		data, count, elem := b.contents(input)
		if elem != x.typ.elem.typ {
			b.pos.Fail("extend expects elements of type %s", x.typ.elem.typ.name)
		}

		if x.origin() != nil && input.origin() == x.origin() {
			b.pos.Fail("cannot extend a list using its own storage")
		}

		return b.runtimeResult(
			valueSpec(voidType),
			"atl_extend",
			b.address(x.loc),
			data,
			count,
			ir.Int(elem.layout.Size),
		)
	case "set":
		b.arity(name, args, 2)
		b.writable(x)
		if x.typ == stringType || x.typ.elem.mode == borrow || x.typ.elem.immutable {
			b.pos.Fail("cannot replace readonly elements")
		}

		defer b.protect(x)()
		index := b.snapshot(b.indexArg(args[0]))
		item := b.elementArgument(x.typ.elem, args[1])
		data, n, t := b.contents(x)
		v := b.newResult(valueSpec(voidType))
		fail, end := b.label(), b.label()
		b.branch(ir.If, b.op(ir.Ge, ir.Byte, b.cast(index, ir.Word), b.cast(n, ir.Word)), fail)
		dst := b.element(data, index, t)
		if x.typ.elem.mode == owned {
			b.destroy(makeValue(t, dst))
		}
		b.copy(dst, item.loc)
		b.zero(v.typ.flag(v.loc))
		b.jump(end)
		b.mark(fail)
		if x.typ.elem.mode == owned {
			b.destroy(item)
		}
		b.setError(v, "index out of bounds", errBounds)
		b.mark(end)
		return v
	case "append", "reserve":
		b.arity(name, args, 1)
		if x.typ.kind != list {
			b.pos.Fail("%s requires a List", name)
		}
		b.writable(x)
		defer b.protect(x)()
		width := ir.Int(x.typ.elem.typ.layout.Size)
		if name == "reserve" {
			capacity := b.indexArg(args[0])
			return b.runtimeResult(
				valueSpec(voidType),
				"atl_reserve",
				b.address(x.loc),
				capacity,
				width,
			)
		}

		item := b.elementArgument(x.typ.elem, args[0])
		result := b.runtimeResult(
			valueSpec(voidType),
			"atl_append",
			b.address(x.loc),
			b.address(item.loc),
			width,
		)
		if x.typ.elem.mode == owned {
			ok := b.label()
			b.branch(ir.Unless, result.typ.flag(result.loc), ok)
			b.destroy(item)
			b.mark(ok)
		}

		return result
	}
	b.pos.Fail("unknown collection method %s", name)
	return noValue()
}

func (b *builder) view(x value, name string, args []*syntax.Expr) value {
	data, n, elem := b.contents(x)
	if x.typ.kind == array && x.origin() == nil {
		x.ephemeral = true
	}

	t := stringType
	if x.typ != stringType {
		t = b.composite(slice, x.typ.elementView(elem), 0)
	}

	s := spec{
		typ:  t,
		mode: borrow,
	}
	if name != "slice" {
		switch name {
		case "view_mut":
			if x.typ == stringType || x.typ.elem.mode != plain || x.typ.elem.immutable {
				b.pos.Fail("mutable views require plain mutable elements")
			}
			b.writable(x)
			s.mode = mutable
		case "bytes":
			b.require(x, stringType)
			s.typ = b.composite(slice, valueSpec(byteType), 0)
		case "text":
			if elem != byteType || x.typ == stringType {
				b.pos.Fail("text requires a collection of bytes")
			}
			s.typ = stringType
		}
		b.arity(name, args, 0)
		loc := b.temp(s.typ.layout)
		b.copy(loc.At(0, ir.Pointer), data)
		b.copy(loc.At(8, ir.I64), n)
		return value{
			spec:      s,
			loc:       loc,
			source:    x.origin(),
			ephemeral: x.ephemeral,
		}
	}
	b.arity(name, args, 2)
	defer b.protect(x)()
	start := b.snapshot(b.indexArg(args[0]))
	stop := b.indexArg(args[1])
	v := b.newResult(s)
	v.source = x.origin()
	v.ephemeral = x.ephemeral
	fail, end := b.label(), b.label()
	b.branch(ir.If, b.op(ir.Gt, ir.Byte, b.cast(start, ir.Word), b.cast(stop, ir.Word)), fail)
	b.branch(ir.If, b.op(ir.Gt, ir.Byte, b.cast(stop, ir.Word), b.cast(n, ir.Word)), fail)
	b.copy(v.loc.At(0, ir.Pointer), b.address(b.element(data, start, elem)))
	b.copy(v.loc.At(8, ir.I64), b.op(ir.Sub, ir.I64, stop, start))
	b.zero(v.typ.flag(v.loc))
	b.jump(end)
	b.mark(fail)
	b.setError(v, "slice out of bounds", errBounds)
	b.mark(end)
	return v
}
