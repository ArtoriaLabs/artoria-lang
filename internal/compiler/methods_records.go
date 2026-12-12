package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) literal(e *syntax.Expr) value {
	s := b.resolve(b.file, e.Type, b.genericTypes())
	t := s.typ
	if t.kind != structure && t.kind != array {
		e.Fail("expected struct or array literal")
	}

	loc := b.temp(t.layout)
	b.zero(loc)
	seen := make(map[string]bool)
	for i, expr := range e.Args {
		var offset int
		var elem *typ
		name := e.Names[i]
		if t.kind == structure {
			f := t.record.fields[name]
			if f == nil || seen[name] {
				expr.Fail("unknown or duplicate field %q in %s", name, t.name)
			}

			if f.decl.Attrs.Has("private") && b.file != t.record.file {
				expr.Fail("field %s is private", name)
			}
			seen[name] = true
			offset = f.offset
			elem = f.typ
		} else {
			if i >= t.length || name != "" {
				expr.Fail("unexpected element in %s literal", t.name)
			}
			elem = t.elem.typ
			offset = i * elem.layout.Size
		}

		v := b.coerce(b.eval(expr, elem), elem)
		if v.mode == owned || v.mode != plain && !v.typ.plainData() || v.ephemeral {
			expr.Fail("cannot store %s in a plain literal", v.spec)
		}
		b.copy(loc.At(offset, elem.layout), v.loc)
	}
	return makeValue(t, loc)
}

func (b *builder) member(e *syntax.Expr) value {
	if e.Left.Op == "name" && b.locals[e.Left.Text] == nil {
		sym := b.file.symbols[e.Left.Text]
		if sym != nil && sym.record != nil {
			if sym.record.typ.kind == enumeration {
				item := sym.record.fields[e.Text]
				if item == nil {
					e.Fail("unknown member %s.%s", sym.record.typ.name, e.Text)
				}

				return makeValue(sym.record.typ, ir.Imm(ir.I32, uint64(item.offset)))
			}

			g := sym.record.statics[e.Text]
			if g == nil || g.decl.Attrs.Has("private") && g.file != b.file {
				e.Fail("no accessible static field %s", e.Text)
			}

			if !g.init {
				e.Fail("field %s is not initialized yet", e.Text)
			}

			return b.read(g.binding)
		}
	}

	x := b.present(b.eval(e.Left, nil))
	if x.typ.kind == result {
		return b.resultMember(x, e.Text)
	}

	if x.typ.record == nil && e.Text == "len" {
		return b.length(x)
	}

	return b.fieldValue(x, e.Text)
}

func (b *builder) fieldValue(x value, name string) value {
	r := x.typ.record
	if r == nil || r.typ.kind == enumeration || r.fields[name] == nil {
		b.pos.Fail("%s has no field %q", x.typ.name, name)
	}

	f := r.fields[name]
	if f.decl.Attrs.Has("private") && b.file != r.file {
		b.pos.Fail("field %s is private", name)
	}

	if x.binding != nil && x.binding.name == "this" && b.fieldOwners[f] != nil {
		return b.read(b.fieldOwners[f])
	}

	base := x.loc
	if x.typ.kind == class {
		base = b.deref(base, r.storage)
	}

	init := b.fn != nil && b.fn.decl.Name == "new" && x.binding != nil && x.binding.name == "this"
	source := x.binding
	if source == nil {
		source = x.source
	}

	if source != nil && f.mode == owned {
		source = b.subobject(source.root(), f)
	}

	s := f.spec
	readonly := x.readonly || x.immutable || f.decl.Attrs.Has("readonly") && !init
	if f.mode == owned {
		s.mode = mutable
		if readonly || s.typ == stringType || s.immutable {
			s.mode = borrow
		}
	}

	return value{
		spec:     s,
		loc:      base.At(f.offset, f.typ.layout),
		bounds:   f.typ.limits,
		source:   source,
		readonly: readonly,
	}
}

func (b *builder) optionalMember(e *syntax.Expr) value {
	x := b.eval(e.Left, nil)
	if x.typ.kind != nullable {
		e.Fail("?. requires a nullable receiver")
	}

	absent, end := b.label(), b.label()
	b.branch(ir.Unless, x.typ.flag(x.loc), absent)
	field := b.fieldValue(makeValue(x.typ.elem.typ, x.typ.payload(x.loc)), e.Text)
	t := field.typ
	if t.kind != nullable {
		t = b.composite(nullable, field.spec, 0)
	}

	out := b.temp(t.layout)
	b.copy(out, b.coerce(field, t).loc)
	b.jump(end)
	b.mark(absent)
	b.zero(out)
	b.mark(end)
	return makeValue(t, out)
}

func (b *builder) newClass(r *record, args []*syntax.Expr) value {
	if r.typ.kind != class {
		b.pos.Fail("use %s{...} for an inline struct", r.typ.name)
	}

	ctor := r.methods["new"]
	var params []ir.Value
	var source *binding
	var ephemeral bool
	if ctor != nil {
		this := value{
			spec: spec{
				typ:  r.typ,
				mode: mutable,
			},
			loc: b.temp(ir.Pointer),
			binding: &binding{
				name:   "this",
				global: true,
			},
		}
		params, source, ephemeral = b.arguments(ctor, &this, args)
		if ephemeral {
			b.pos.Fail("constructor would retain a temporary")
		}
	} else {
		b.arity("new", args, 0)
	}

	out := b.newResult(valueSpec(r.typ))
	out.depends = source
	ptr := b.call("calloc", ir.Pointer, ir.Int(1), ir.Int(r.storage.Size))
	allocated, end := b.label(), b.label()
	b.branch(ir.If, ptr, allocated)
	b.setError(out, "out of memory", errMemory)
	b.jump(end)
	b.mark(allocated)
	if ctor != nil {
		params[0] = ptr
		v := b.callATL(ctor, params)
		if v.typ.kind == result {
			ok := b.label()
			b.branch(ir.Unless, v.typ.flag(v.loc), ok)
			b.invoke("free", ptr)
			b.copy(out.loc, v.loc)
			b.jump(end)
			b.mark(ok)
		}
	}
	b.copy(out.typ.payload(out.loc), ptr)
	b.zero(out.typ.flag(out.loc))
	b.mark(end)
	return out
}
