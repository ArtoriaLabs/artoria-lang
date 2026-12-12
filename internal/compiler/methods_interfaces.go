package compiler

import (
	"fmt"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (p *program) declareSlot(method *function, index int) {
	slot := &ir.Dispatch{
		Offset: 8 * (index + 1),
	}
	if method.result.typ.layout.Kind == ir.Block {
		slot.Receiver = 1
	}
	p.output.Dispatch[method.name] = slot
}

func (fn *function) dependencyIndex() int {
	for i, param := range fn.params {
		if param.name == fn.dependency {
			return i
		}
	}
	return -1
}

func (fn *function) implements(want *function) bool {
	if fn == nil || fn.decl.Attrs.Has("static") || fn.decl.Attrs.Has("private") ||
		len(fn.params) != len(want.params) || fn.result != want.result ||
		fn.pooled != want.pooled || fn.dependencyIndex() != want.dependencyIndex() ||
		fn.decl.Attrs.Has("depends") != want.decl.Attrs.Has("depends") {
		return false
	}

	if want.params[0].mode == borrow && fn.params[0].mode != borrow {
		return false
	}
	for i := 1; i < len(fn.params); i++ {
		if fn.params[i].spec != want.params[i].spec {
			return false
		}
	}
	return true
}

func (p *program) implement(r *record) {
	for current := r; current != nil; current = current.parent {
		bases := current.decl.Bases
		if current.parent != nil {
			bases = bases[1:]
		}
		p.implementInterfaces(r, current.file, bases)
	}
}

func (p *program) implementInterfaces(r *record, f *file, bases []*syntax.Type) {
	for _, base := range bases {
		sym := f.symbols[base.Name]
		if sym == nil || sym.record == nil || sym.record.typ.kind != contract || base.Nullable ||
			len(base.Args) != 0 || len(base.Attrs) != 0 {
			base.Fail("expected an interface name")
		}

		iface := sym.record
		if r.tables == nil {
			r.tables = make(map[*typ]ir.Value)
		}

		if _, exists := r.tables[iface.typ]; exists {
			base.Fail("duplicate implementation of %s", base.Name)
		}

		table := ir.Data{
			Name:     fmt.Sprintf("%stable%d_%d", r.file.prefix, r.id, iface.id),
			Type:     ir.Aggregate(8*(1+len(iface.decl.Methods)), 8),
			Header:   r.id,
			ReadOnly: true,
		}
		for _, d := range iface.decl.Methods {
			want := iface.methods[d.Name]
			method := r.method(d.Name)
			if !method.implements(want) {
				base.Fail(
					"%s needs a compatible public method %s for %s",
					r.typ.name,
					d.Name,
					base.Name,
				)
			}

			slot := p.output.Dispatch[want.name]
			slot.Targets = append(slot.Targets, method.name)
			table.References = append(table.References, method.name)
		}
		r.tables[iface.typ] = ir.Global(table.Name, table.Type)
		p.output.Globals = append(p.output.Globals, table)
	}
}

// Views borrow existing storage. A class already holds its object address,
// while inline structs need their address taken at the conversion site.
func (b *builder) interfaceView(v value, target *typ) value {
	if v.typ.record == nil || !v.typ.record.tables[target].Valid() {
		b.pos.Fail("%s does not implement %s", v.typ.name, target.name)
	}
	b.requireComplete(v)
	if v.ephemeral || v.origin() == nil || v.mode == owned && v.binding == nil {
		b.pos.Fail("bind the receiver before borrowing it as %s", target.name)
	}

	data := v.loc
	if v.typ.kind != class {
		data = b.address(v.loc)
	}

	view := makeValue(target, b.temp(target.layout))
	b.copy(view.loc.At(0, ir.Pointer), data)
	_, table := b.compatibility(v, target)
	b.copy(view.loc.At(8, ir.Pointer), table)
	view.source = v.binding
	if view.source == nil {
		view.source = v.source
	}
	view.readonly = v.readonly || v.mode == borrow || v.immutable
	if !view.readonly {
		view.mode = mutable
	}

	return view
}
