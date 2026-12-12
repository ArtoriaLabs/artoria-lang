package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) format(e *syntax.Expr) value {
	out := b.temp(ir.Text)
	b.zero(out)
	b.temps = append(b.temps, out)
	writer := b.temp(writerType.layout)
	b.zero(writer)
	// The writer publishes its current allocation to out, including partial
	// text. An early return from a nested expression can therefore drop it.
	b.copy(writer.At(0, ir.Pointer), out.Addr())
	b.writeArgs(writer.Addr(), e.Args, false)
	b.invoke("atl_format_end", writer.Addr())
	return value{
		spec: spec{
			typ:  stringType,
			mode: owned,
		},
		loc:       out,
		ephemeral: true,
	}
}

func (b *builder) print(name string, args []*syntax.Expr) value {
	b.effect(name)
	target := 0
	if name == "eprintln" {
		target = 1
	}

	writer := b.temp(writerType.layout)
	b.zero(writer)
	b.copy(writer.At(16, ir.I64), ir.Int(target))
	b.writeArgs(writer.Addr(), args, name != "print")
	if name != "print" {
		b.invoke("atl_write_text", writer.Addr(), b.message("\n"))
	}

	return noValue()
}

func (b *builder) writeArgs(writer ir.Value, args []*syntax.Expr, spaces bool) {
	for i, arg := range args {
		v := b.eval(arg, nil)
		if i != 0 && spaces {
			b.invoke("atl_write_text", writer, b.message(" "))
		}
		b.write(writer, v)
	}
}

func (b *builder) writeRepr(writer ir.Value, v value, fn *function) {
	if fn.decl.Attrs.Has("private") || fn.decl.Attrs.Has("static") || fn.result.typ != voidType ||
		len(fn.params) != 2 || fn.params[0].mode == mutable || fn.params[1].typ != writerType ||
		fn.params[1].mode != mutable || fn.params[1].readonly {
		fn.decl.Fail("expected a public @readonly func repr(@borrow_mut out ReprWriter)")
	}
	b.requireComplete(v)
	receiver := v.loc
	if v.typ.kind != enumeration && v.typ.kind != class {
		receiver = b.address(receiver)
	}
	b.invoke(fn.name, receiver, writer)
}

func (b *builder) write(writer ir.Value, v value) {
	if v.mode == owned && v.binding == nil && !v.ephemeral {
		b.pos.Fail("bind the owner before formatting it")
	}

	if v.typ.record != nil {
		if fn := v.typ.record.method("repr"); fn != nil {
			b.writeRepr(writer, v, fn)
			return
		}
	}

	if v.typ.kind == enumeration {
		v.typ = v.typ.elem.typ
	}
	switch v.typ.kind {
	case integer:
		name := "atl_write_u64"
		if v.typ.layout.Kind == ir.Signed {
			name = "atl_write_i64"
		}
		b.invoke(name, writer, v.loc)
	case boolean:
		b.invoke("atl_write_bool", writer, v.loc)
	case floating:
		b.invoke(
			"atl_write_float",
			writer,
			b.cast(v.loc, doubleType.layout),
			ir.Int(v.typ.layout.Size),
		)
	case text:
		b.invoke("atl_write_text", writer, b.address(v.loc))
	case decimal:
		b.invoke("atl_write_decimal", writer, b.address(v.loc))
	case failure:
		b.invoke("atl_write_error", writer, b.address(v.loc))
	case nullable:
		none, end := b.label(), b.label()
		b.branch(ir.Unless, v.typ.flag(v.loc), none)
		b.write(writer, b.unwrapped(v))
		b.jump(end)
		b.mark(none)
		b.invoke("atl_write_text", writer, b.message("null"))
		b.mark(end)
	default:
		b.pos.Fail("cannot format %s", v.spec)
	}
}
