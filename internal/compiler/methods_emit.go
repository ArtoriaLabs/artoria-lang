package compiler

import "github.com/ArtoriaLabs/artoria-lang/internal/ir"

func (b *builder) emit(ins ir.Inst) {
	ins.Pos = b.pos
	b.code.Code = append(b.code.Code, ins)
}

func (b *builder) label() ir.Label {
	return b.code.Label()
}

func (b *builder) mark(l ir.Label) {
	b.emit(ir.Inst{
		Op:     ir.Mark,
		Target: l,
	})
}

func (b *builder) jump(l ir.Label) {
	b.emit(ir.Inst{
		Op:     ir.Jump,
		Target: l,
	})
}

func (b *builder) branch(op ir.Op, v ir.Value, l ir.Label) {
	b.emit(ir.Inst{
		Op:     op,
		X:      v,
		Target: l,
	})
}

func (b *builder) temp(t ir.Type) ir.Value {
	return b.code.Local("", t)
}

func (b *builder) copy(dst, src ir.Value) {
	if dst == src {
		return
	}

	if dst.Type.Size != src.Type.Size {
		panic("copy size mismatch")
	}
	b.emit(ir.Inst{
		Op:  ir.Copy,
		Dst: dst,
		X:   src,
	})
}

func (b *builder) zero(dst ir.Value) {
	b.emit(ir.Inst{
		Op:  ir.Zero,
		Dst: dst,
	})
}

func (b *builder) snapshot(v ir.Value) ir.Value {
	if v.IsConst() || v.Address {
		return v
	}

	t := b.temp(v.Type)
	b.copy(t, v)
	return t
}

func (b *builder) freeze(v value) value {
	if v.binding != nil || v.source != nil || v.loc.Indirect {
		v.loc = b.snapshot(v.loc)
	}

	return v
}

func (b *builder) address(v ir.Value) ir.Value {
	if !v.Indirect {
		if v.IsConst() || v.Address {
			v = b.snapshotToSlot(v)
		}

		return v.Addr()
	}

	offset := v.Offset
	v.Offset = 0
	v.Type = ir.Pointer
	v.Indirect = false
	if offset != 0 {
		return b.op(ir.Add, ir.Pointer, v, ir.Int(offset))
	}

	return v
}

func (b *builder) snapshotToSlot(v ir.Value) ir.Value {
	dst := b.temp(v.Type)
	b.copy(dst, v)
	return dst
}

func (b *builder) deref(v ir.Value, t ir.Type) ir.Value {
	if v.Indirect || v.Offset != 0 && !v.Address || v.IsConst() || v.Type != ir.Pointer {
		v = b.snapshotToSlot(v)
	}

	return v.Deref(t)
}

func (b *builder) op(op ir.Op, t ir.Type, x, y ir.Value) ir.Value {
	dst := b.temp(t)
	b.emit(ir.Inst{
		Op:  op,
		Dst: dst,
		X:   x,
		Y:   y,
	})
	return dst
}

func (b *builder) cast(v ir.Value, t ir.Type) ir.Value {
	if v.Type == t {
		return v
	}

	return b.op(ir.Convert, t, v, ir.Value{})
}

func (b *builder) call(name string, t ir.Type, args ...ir.Value) ir.Value {
	var dst ir.Value
	if t.Kind != ir.Invalid {
		dst = b.temp(t)
	}
	b.emit(ir.Inst{
		Op:   ir.Call,
		Func: name,
		Dst:  dst,
		Args: args,
	})
	return dst
}

func (b *builder) invoke(name string, args ...ir.Value) {
	b.call(name, ir.Type{}, args...)
}

func (b *builder) callATL(fn *function, args []ir.Value) value {
	if fn.decl.Attrs.Has("extern") {
		b.effect(fn.name)
	}

	s := fn.result
	var loc ir.Value
	if s.typ.layout.Kind == ir.Block {
		loc = b.temp(s.typ.layout)
		b.invoke(fn.name, append([]ir.Value{
			loc.Addr(),
		}, args...)...)
	} else {
		loc = b.call(fn.name, s.typ.layout, args...)
	}

	return value{
		spec:   s,
		loc:    loc,
		bounds: s.typ.limits,
	}
}

func (b *builder) site() ir.Value {
	if b.options.Release {
		return ir.Imm(ir.Pointer, 0)
	}

	return b.output.String(b.pos.String()).Addr()
}

func (b *builder) message(text string) ir.Value {
	return b.output.String(text).Addr()
}
