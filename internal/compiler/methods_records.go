package compiler

import (
	"maps"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) literal(e *syntax.Expr) value {
	t := b.literalType(e)
	loc := b.temp(t.layout)
	b.zero(loc)
	b.elements(e, t, func(expr *syntax.Expr, elem *typ, offset int) {
		v := b.coerce(b.eval(expr, elem), elem)
		if v.mode == owned || v.mode != plain && !v.typ.plainData() || v.ephemeral {
			expr.Fail("cannot store %s in a plain literal", v.spec)
		}
		b.copy(loc.At(offset, elem.layout), v.loc)
	})
	return makeValue(t, loc)
}

func (b *builder) literalType(e *syntax.Expr) *typ {
	s := b.resolve(b.file, e.Type, b.genericTypes())
	t := s.typ
	if t.kind != structure && t.kind != array {
		e.Fail("expected struct or array literal")
	}

	return t
}

func (b *builder) elements(e *syntax.Expr, t *typ, visit func(*syntax.Expr, *typ, int)) {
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

		visit(expr, elem, offset)
	}
}

func (b *builder) member(e *syntax.Expr) value {
	if e.Left.Op == "name" && b.locals[e.Left.Text] == nil {
		sym := b.file.symbols[e.Left.Text]
		if sym != nil && sym.record != nil {
			if sym.record.typ.kind == enumeration {
				item := sym.record.members[e.Text]
				if item == nil {
					e.Fail("unknown member %s.%s", sym.record.typ.name, e.Text)
				}

				return intValue(sym.record.typ, item)
			}

			g := sym.record.staticField(e.Text)
			if g == nil || g.decl.Attrs.Has("private") && g.file != b.file {
				e.Fail("no accessible static field %s", e.Text)
			}

			if !g.init {
				e.Fail("field %s is not initialized yet", e.Text)
			}

			return b.read(g.binding)
		}
	}

	return b.selectValue(e, b.present(b.eval(e.Left, nil)))
}

func (b *builder) selectValue(e *syntax.Expr, x value) value {
	if x.typ.kind == arena && e.Text == "used" {
		return b.sizeField(x, 8)
	}

	if (x.typ.kind == arena || x.typ.kind == list) && e.Text == "capacity" {
		return b.sizeField(x, 16)
	}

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
	if r == nil || r.typ.kind == enumeration || r.findField(name) == nil {
		b.pos.Fail("%s has no field %q", x.typ.name, name)
	}

	f := r.findField(name)
	if f.decl.Attrs.Has("private") && b.file != f.owner.file {
		b.pos.Fail("field %s is private", name)
	}

	if b.base != nil && x.binding == b.locals["this"] && f.owner != b.fn.receiver {
		b.requireBase()
	}

	if x.binding != nil && x.binding.name == "this" && b.fieldOwners[f] != nil {
		return b.read(b.fieldOwners[f])
	}

	base := x.loc
	if x.typ.kind == class {
		base = b.deref(base, r.storage)
	}

	init := b.fn != nil && f.owner == b.fn.receiver && b.fn.decl.Name == "new" && x.binding != nil &&
		x.binding.name == "this"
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

func (b *builder) optionalMember(e, call *syntax.Expr) value {
	x := b.eval(e.Left, nil)
	if x.typ.kind != nullable {
		e.Fail("?. requires a nullable receiver")
	}

	absent, end := b.label(), b.label()
	b.branch(ir.Unless, x.typ.flag(x.loc), absent)
	inner := b.unwrapped(x)
	base := len(b.temps)
	var v value
	if call != nil {
		skip := maps.Clone(b.state)
		v = b.method(call, inner)
		b.state = b.join(skip, b.state)
	} else {
		v = b.selectValue(e, inner)
	}

	if v.typ == voidType {
		b.releaseSince(base)
		b.mark(absent)
		return noValue()
	}

	if v.mode != plain || v.ephemeral || !v.typ.plainData() && v.typ.kind != text {
		e.Fail("conditional access cannot transfer ownership, borrow or hide a Result")
	}

	t := v.typ
	if t.kind != nullable {
		t = b.composite(nullable, valueSpec(t), 0)
	}

	out := b.temp(t.layout)
	b.copy(out, b.coerce(v, t).loc)
	b.releaseSince(base)
	b.jump(end)
	b.mark(absent)
	b.zero(out)
	b.mark(end)
	return makeValue(t, out)
}

func (b *builder) construct(r *record, args []*syntax.Expr, pool *binding) value {
	if r.typ.kind != class && r.typ.kind != resource {
		b.pos.Fail("use %s{...} for an inline struct", r.typ.name)
	}

	out := b.newResult(valueSpec(r.typ))
	storage := out.typ.payload(out.loc)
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
			loc: storage,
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

	out.depends = source
	end := b.label()
	var checkpoint ir.Value
	if r.typ.kind == class {
		var ptr ir.Value
		if pool == nil {
			ptr = b.call("atl_alloc_object", ir.Pointer, ir.Int(r.storage.Size))
		} else {
			if source != nil {
				b.pos.Fail("an arena object cannot retain a second source dependency")
			}
			out.depends = pool.root()
			out.pooled = true
			if ctor != nil && ctor.result.typ.kind == result {
				checkpoint = b.snapshotToSlot(pool.loc.At(8, ir.I64))
			}
			ptr = b.call("atl_arena_alloc", ir.Pointer, b.address(pool.loc), ir.Int(r.storage.Size))
		}

		allocated := b.label()
		b.branch(ir.If, ptr, allocated)
		b.setError(out, "out of memory", errMemory)
		b.jump(end)
		b.mark(allocated)
		b.copy(storage, ptr)
		if r.subclassed || r.parent != nil {
			b.copy(b.deref(ptr, ir.I64), ir.Int(r.id))
		}
	} else {
		b.zero(storage)
	}

	if ctor != nil {
		v := b.callATL(ctor, params)
		if v.typ.kind == result {
			ok := b.label()
			b.branch(ir.Unless, v.typ.flag(v.loc), ok)
			if pool != nil {
				b.copy(pool.loc.At(8, ir.I64), checkpoint)
			} else if r.typ.kind == class {
				b.invoke("atl_free", storage)
			}
			b.copy(out.loc.At(0, errorType.layout), v.loc.At(0, errorType.layout))
			b.copy(out.typ.flag(out.loc), ir.Imm(ir.Byte, 1))
			b.jump(end)
			b.mark(ok)
		}
	}
	b.zero(out.typ.flag(out.loc))
	b.mark(end)
	return out
}
