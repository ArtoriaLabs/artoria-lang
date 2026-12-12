package compiler

import (
	"fmt"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (s spec) String() string {
	prefix := ""
	if s.mode == owned && s.typ.kind != result && s.typ.kind != list {
		prefix = "@owned "
	} else if s.mode == borrow && s.typ.kind != slice && s.typ.kind != contract {
		prefix = "@borrow "
	} else if s.mode == mutable {
		prefix = "@borrow_mut "
	}

	if s.immutable {
		prefix += "@immutable "
	}

	return prefix + s.typ.name
}

func (t *typ) scalar() bool {
	return t.kind == integer || t.kind == floating || t.kind == boolean || t.kind == enumeration
}

func (t *typ) resource() bool {
	return t.kind == resource || t.kind == class || t.kind == list || t.kind == arena ||
		t.kind == shared ||
		t.kind == text
}

func (t *typ) plainData() bool {
	return t.scalar() || t.kind == decimal || t.kind == structure || t.kind == array ||
		t.kind == nullable && !t.optionalRef()
}

func (t *typ) optionalRef() bool {
	return t.kind == nullable && t.elem.mode == borrow
}

func (t *typ) canView() bool {
	return t.kind == structure || t.kind == resource || t.kind == class || t.kind == contract
}

func (t *typ) tag() int {
	if t.kind == result {
		return max(t.elem.typ.layout.Size, errorType.layout.Size)
	}

	return t.elem.typ.layout.Size
}

func (t *typ) payload(v ir.Value) ir.Value {
	return v.At(0, t.elem.typ.layout)
}

func (t *typ) flag(v ir.Value) ir.Value {
	if t.optionalRef() {
		return v.At(0, ir.Pointer)
	}

	return v.At(t.tag(), ir.Byte)
}

func (p *program) composite(k kind, elem spec, n int) *typ {
	key := compositeKey{
		k,
		elem,
		n,
	}
	if t := p.composites[key]; t != nil {
		return t
	}

	t := &typ{
		kind:   k,
		elem:   elem,
		length: n,
	}
	layout := elem.typ.layout
	switch k {
	case result:
		t.name = "Result"
		if elem.typ != voidType {
			t.name += "<" + elem.String() + ">"
		}
		t.layout = ir.Aggregate(t.tag()+1, 8)
	case array:
		t.name = fmt.Sprintf("[%d]%s", n, elem)
		t.layout = ir.Aggregate(layout.Size*n, layout.Align)
	case slice:
		t.name = "[]" + elem.String()
		t.layout = ir.Text
	case shared:
		t.name = "Shared<" + elem.String() + ">"
		t.layout = ir.Aggregate(8, 8)
	case thread:
		t.name = "Thread<" + elem.typ.name + ">"
		t.layout = ir.Aggregate(16, 8)
	case list:
		t.name = "List<" + elem.String() + ">"
		t.layout = ir.Aggregate(24, 8)
	case nullable:
		t.name = elem.typ.name + "?"
		if t.optionalRef() {
			t.layout = ir.Aggregate(8, 8)
			if elem.typ.kind == contract {
				t.layout = ir.Aggregate(16, 8)
			}
		} else {
			t.layout = ir.Aggregate(t.tag()+1, layout.Align)
		}
	}
	p.composites[key] = t
	return t
}

func (p *program) resultType(s spec) *typ {
	return p.composite(result, s, 0)
}

func (p *program) resolve(f *file, ref *syntax.Type, vars map[string]*typ) spec {
	if ref == nil {
		return spec{
			typ: voidType,
		}
	}
	checkAttrs(ref.Attrs, "borrow borrow_mut owned immutable")
	t := p.primitives[ref.Name]
	if vars[ref.Name] != nil {
		t = vars[ref.Name]
	}

	if t != nil && len(ref.Args) != 0 {
		ref.Fail("%s does not accept type arguments", ref.Name)
	}

	if t == nil {
		switch ref.Name {
		case "Result":
			if len(ref.Args) > 1 {
				ref.Fail("Result accepts at most one success type")
			}

			elem := spec{
				typ: voidType,
			}
			if len(ref.Args) != 0 {
				elem = p.resolve(f, ref.Args[0], vars)
				if elem.mode == mutable {
					ref.Fail("mutable result borrows are not supported")
				}
			}
			t = p.resultType(elem)
		case "Shared":
			if len(ref.Args) != 1 {
				ref.Fail("Shared expects one class type")
			}

			elem := p.resolve(f, ref.Args[0], vars)
			if elem.typ.kind != class || elem.mode != owned {
				ref.Fail("Shared requires an owning class type")
			}
			t = p.composite(shared, elem, 0)
		case "array", "[]", "List":
			if len(ref.Args) != 1 {
				ref.Fail("expected one element type")
			}

			elem := p.resolve(f, ref.Args[0], vars)
			k := map[string]kind{
				"array": array,
				"[]":    slice,
				"List":  list,
			}[ref.Name]
			owns := elem.typ.resource()
			if !(elem.typ.plainData() && elem.mode == plain ||
				owns && (k == list && elem.mode == owned || k == slice && elem.mode == borrow)) {
				ref.Fail(
					"expected plain elements, owning List elements or borrowed slice elements, got %s",
					elem,
				)
			}

			if k == array && (ref.Length == 0 || ref.Length > 1<<20/elem.typ.layout.Size) {
				ref.Fail("fixed array size must be between 1 byte and 1 MiB")
			}
			t = p.composite(k, elem, ref.Length)
		case "int", "uint":
			ref.Fail("specify an integer width, for example %s32", ref.Name)
		default:
			sym := f.symbols[ref.Name]
			if sym == nil || sym.record == nil {
				ref.Fail("unknown type %q", ref.Name)
			}

			r := p.recordInstance(sym, ref, f, vars)
			t = r.typ
			if t.kind == structure || t.kind == resource {
				p.layout(r)
			}
		}
	}

	if ref.Nullable {
		elem := spec{
			typ: t,
		}
		if t.canView() && (t.kind != structure || access(ref.Attrs) != plain) {
			elem.mode = borrow
		} else if !t.plainData() && t.kind != text {
			ref.Fail("unsupported nullable type %s", t.name)
		}
		t = p.composite(nullable, elem, 0)
	}

	s := valueSpec(t)
	if a := access(ref.Attrs); a != plain {
		s.mode = a
	}
	s.immutable = ref.Attrs.Has("immutable")
	if s.mode == owned && !t.resource() && t.kind != result {
		ref.Fail("%s is not an owning type", t.name)
	}

	return s
}

func (p *program) layout(r *record) {
	if r.storage.Size > 0 {
		return
	}

	if r.resolving {
		r.decl.Fail("recursive inline layout of %s", r.typ.name)
	}
	r.resolving = true
	p.layoutDepth++
	if p.layoutDepth > 256 {
		r.decl.Fail("record nesting limit exceeded")
	}

	size, align := 0, 1
	if r.parent != nil {
		p.layout(r.parent)
		size, align = r.parent.storage.Size, r.parent.storage.Align
		r.needsInit = r.parent.needsInit
		r.needsDrop = r.parent.needsDrop
	} else if r.subclassed {
		// One dynamic type ID in the root. Unrelated classes have no header.
		size, align = 8, 8
	}

	for _, v := range r.decl.Fields {
		checkName(v.Pos, v.Name)
		checkAttrs(v.Attrs, "readonly private static owned borrow")
		if r.fields[v.Name] != nil || r.statics[v.Name] != nil {
			v.Fail("duplicate field %s", v.Name)
		}

		if v.Attrs.Has("static") {
			d := &syntax.Decl{
				Pos:   v.Pos,
				Name:  v.Name,
				Kind:  "var",
				Attrs: v.Attrs,
				Type:  v.Type,
				Init:  v.Init,
			}
			r.statics[v.Name] = p.addGlobal(r.file, d, r.decl.Name+"_")
			continue
		}

		if v.Type == nil || v.Init != nil {
			v.Fail("declare a field type and initialize it in a literal or constructor")
		}

		s := p.resolve(r.file, v.Type, r.generics)
		s = mergeMode(v.Pos, s, v.Attrs)

		if s.mode == owned {
			r.needsInit = true
			r.needsDrop = true
			if !r.typ.resource() || !s.typ.resource() {
				v.Fail("owning fields need a class or a struct with new and destroy")
			}
		} else if s.mode == borrow {
			r.needsInit = true
			if !r.typ.resource() || !v.Attrs.Has("readonly") ||
				s.typ.kind != class && s.typ != stringType {
				v.Fail("borrowed fields require a readonly string or class field in an owner")
			}
		} else if s.mode != plain || !s.typ.plainData() && s.typ != stringType {
			v.Fail("field %s must be a value, an owner or static string", v.Name)
		}
		size = ir.Align(size, s.typ.layout.Align)
		field := &field{
			owner:  r,
			spec:   s,
			decl:   v,
			offset: size,
		}
		r.fields[v.Name] = field
		r.ordered = append(r.ordered, field)
		size += s.typ.layout.Size
		align = max(align, s.typ.layout.Align)
		if size > 1<<20 {
			v.Fail("record exceeds 1 MiB")
		}
	}
	r.storage = ir.Aggregate(size, align)
	if r.typ.kind == structure || r.typ.kind == resource {
		r.typ.layout = r.storage
	}
	r.resolving = false
	p.layoutDepth--
}
