package compiler

import (
	"fmt"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

// Build an index only for types used as dynamic cast targets. Record
// order is the order in which the opaque IDs were assigned, including late
// generic specializations. The runtime can binary search without sorting.
func (p *program) castIndexes() {
	for _, target := range p.records {
		if target.castIndex == "" {
			continue
		}

		if target.typ.kind == class {
			// IDs are dense and local to one executable. One bit per type
			// supports arbitrary declaration order and late specializations.
			bits := make([]byte, len(p.records)/8+1)
			for _, r := range p.records {
				if r.derives(target) {
					bits[r.id/8] |= 1 << (r.id % 8)
				}
			}
			p.output.Globals = append(p.output.Globals, ir.Data{
				Name:     target.castIndex,
				ReadOnly: true,
				Type:     ir.Aggregate(len(bits), 1),
				Bytes:    string(bits),
			})
			continue
		}

		tables := make([]string, 0)
		for _, r := range p.records {
			if table := r.tables[target.typ]; table.Valid() {
				tables = append(tables, table.Symbol)
			}
		}
		p.output.Globals = append(p.output.Globals, ir.Data{
			Name:       target.castIndex,
			ReadOnly:   true,
			TypeIndex:  true,
			Type:       ir.Aggregate(8*(1+len(tables)), 8),
			Header:     len(tables),
			References: tables,
		})
	}
}

func (b *builder) unwrapped(v value) value {
	t := v.typ
	v.typ = t.elem.typ
	v.bounds = v.typ.limits
	if t.optionalRef() && (v.typ.kind == structure || v.typ.kind == resource) {
		v.loc = b.deref(v.loc.At(0, ir.Pointer), v.typ.layout)
	} else {
		v.loc = t.payload(v.loc)
	}

	return v
}

func (b *builder) checkedCast(e *syntax.Expr) value {
	v := b.eval(e.Left, nil)
	t := b.resolve(b.file, e.Type, b.genericTypes()).typ
	if !v.typ.optionalRef() {
		return b.castView(v, t, e.Op == "is")
	}

	absent, end := b.label(), b.label()
	b.branch(ir.Unless, v.typ.flag(v.loc), absent)
	out := b.castView(b.unwrapped(v), t, e.Op == "is")
	out.loc = b.snapshotToSlot(out.loc)
	b.jump(end)
	b.mark(absent)
	b.zero(out.loc)
	b.mark(end)
	return out
}

// A concrete test compares one ID. A cross-interface cast needs the target
// method table for that ID. Static conversions need neither lookup.
func (b *builder) compatibility(v value, target *typ) (ir.Value, ir.Value) {
	if v.typ == target {
		return booleanValue(true).loc, v.loc.At(8, ir.Pointer)
	}

	if target.kind == class && v.typ.record.derives(target.record) {
		return booleanValue(true).loc, ir.Value{}
	}

	if v.typ.kind != contract && !v.typ.record.subclassed {
		if table := v.typ.record.tables[target]; table.Valid() {
			return booleanValue(true).loc, table.Addr()
		}

		return booleanValue(false).loc, ir.Value{}
	}

	header := v.loc
	if v.typ.kind == contract {
		header = v.loc.At(8, ir.Pointer)
	}

	id := b.deref(header, ir.I64)
	if target.kind != contract && !target.record.subclassed {
		return b.op(ir.Eq, ir.Byte, id, ir.Int(target.record.id)), ir.Value{}
	}

	r := target.record
	if r.castIndex == "" {
		r.castIndex = fmt.Sprintf("%scasts%d", r.file.prefix, r.id)
	}

	index := ir.Global(r.castIndex, ir.I64)
	if target.kind == class {
		return b.call("atl_is_class", ir.Byte, index.Addr(), id), ir.Value{}
	}

	table := b.call("atl_find_table", ir.Pointer, index.Addr(), id)
	return b.op(ir.Ne, ir.Byte, table, ir.Imm(ir.Pointer, 0)), table
}

func (b *builder) castView(v value, target *typ, test bool) value {
	if !v.typ.canView() || !target.canView() {
		b.pos.Fail("checked casts require a class, struct or interface")
	}

	b.requireComplete(v)
	ok, table := b.compatibility(v, target)
	if test {
		return makeValue(boolType, ok)
	}

	if v.ephemeral || v.origin() == nil || v.mode == owned && v.binding == nil {
		b.pos.Fail("bind the receiver before borrowing it with as")
	}

	t := b.composite(nullable, spec{
		typ:  target,
		mode: borrow,
	}, 0)
	out := makeValue(t, b.temp(t.layout))
	out.source = v.binding
	if out.source == nil {
		out.source = v.source
	}
	out.readonly = v.readonly || v.mode == borrow || v.immutable
	if !out.readonly {
		out.mode = mutable
	}

	b.zero(out.loc)
	if ok.IsConst() && ok.Bits == 0 {
		return out
	}

	end := b.label()
	if !ok.IsConst() {
		b.branch(ir.Unless, ok, end)
	}

	data := v.loc.At(0, ir.Pointer)
	if v.typ.kind != class && v.typ.kind != contract {
		data = b.address(v.loc)
	}
	b.copy(out.loc.At(0, ir.Pointer), data)
	if target.kind == contract {
		b.copy(out.loc.At(8, ir.Pointer), table)
	}

	if !ok.IsConst() {
		b.mark(end)
	}

	return out
}
