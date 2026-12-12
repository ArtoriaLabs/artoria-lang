package compiler

import (
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (p *program) checkTypeParams(d *syntax.Decl) {
	if len(d.Params) == 0 {
		return
	}

	seen := make(map[string]bool, len(d.Params))
	for _, name := range d.Params {
		checkName(d.Pos, name)
		if seen[name] || p.primitives[name] != nil || name == "Result" || name == "List" {
			d.Fail("duplicate or reserved type parameter %s", name)
		}
		seen[name] = true
	}
	for _, arg := range d.Args {
		if seen[arg.Name] {
			arg.Fail("parameter shadows type parameter %s", arg.Name)
		}
	}
	for _, field := range d.Fields {
		if field.Attrs.Has("static") {
			field.Fail("generic records cannot declare static fields")
		}
	}
}

func (b *builder) receiverRecord(sym *symbol, e *syntax.Expr) *record {
	ref := &syntax.Type{
		Pos:  e.Pos,
		Name: e.Text,
		Args: e.Types,
	}
	return b.recordInstance(sym, ref, b.file, b.genericTypes())
}

func (p *program) recordInstance(
	sym *symbol,
	ref *syntax.Type,
	file *file,
	vars map[string]*typ,
) *record {
	d := sym.decl
	if len(ref.Args) != len(d.Params) {
		ref.Fail("%s expects %d type arguments", d.Name, len(d.Params))
	}

	if len(ref.Args) == 0 {
		return sym.record
	}

	actual := make([]*typ, len(ref.Args))
	for i, arg := range ref.Args {
		s := p.resolve(file, arg, vars)
		if s.mode != plain || !s.typ.plainData() || s.immutable {
			arg.Fail("type arguments must be plain values")
		}
		actual[i] = s.typ
	}
	key := specialization(d, actual)
	if r := p.specializedRecords[key]; r != nil {
		return r
	}

	if len(p.specializedRecords) >= 4096 {
		ref.Fail("generic record specialization limit exceeded")
	}

	r := newRecord(p, sym.file, d)
	r.parent = sym.record.parent
	r.generics = make(map[string]*typ, len(actual))
	r.arguments = actual
	names := make([]string, len(actual))
	length := len(d.Name)
	for i, arg := range actual {
		r.generics[d.Params[i]] = arg
		names[i] = arg.name
		length += len(arg.name) + 2
	}
	r.typ.name = d.Name + "<...>"
	if length <= 2048 {
		r.typ.name = d.Name + "<" + strings.Join(names, ", ") + ">"
	}
	p.specializedRecords[key] = r
	p.records = append(p.records, r)
	p.prepareRecords()
	return r
}

// Resolving a field or method can create further specializations. Finish a
// layout before resolving methods so a signature may refer back to its owner.
func (p *program) prepareRecords() {
	if p.preparing || p.layoutDepth != 0 {
		return
	}
	p.preparing = true
	first := p.prepared
	for p.prepared < len(p.records) {
		r := p.records[p.prepared]
		p.prepared++
		r.id = p.prepared
		p.layout(r)
		for index, d := range r.decl.Methods {
			if r.methods[d.Name] != nil || r.fields[d.Name] != nil || r.members[d.Name] != nil ||
				r.statics[d.Name] != nil {
				d.Fail("duplicate member %q", d.Name)
			}

			method := p.signature(r.file, d, r, r.generics)
			r.methods[d.Name] = method
			if r.typ.kind == contract {
				p.declareSlot(method, index)
			}
		}
		for _, field := range r.ordered {
			if field.mode == borrow &&
				(r.methods["new"] == nil || r.methods["new"].dependency == "") {
				field.decl.Fail("a borrowed field requires a constructor with @depends(parameter)")
			}

			if field.mode == owned && (r.methods["new"] == nil || r.methods["destroy"] == nil) {
				field.decl.Fail("an owning class needs explicit new and destroy methods")
			}
		}
	}
	for _, r := range p.records[first:] {
		r.checkInheritance()
		p.implement(r)
	}
	p.preparing = false
}
