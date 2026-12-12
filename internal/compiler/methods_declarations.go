package compiler

import (
	"fmt"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/project"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (p *program) declare(g *project.Graph) {
	files := make(map[*syntax.File]*file)
	for i, src := range g.Files {
		f := &file{
			source:  src,
			symbols: make(map[string]*symbol),
			prefix:  fmt.Sprintf("atl_%d_", i),
		}
		files[src] = f
		p.files = append(p.files, f)
		for _, d := range src.Decls {
			checkName(d.Pos, d.Name)
			if f.symbols[d.Name] != nil || p.primitives[d.Name] != nil || d.Name == "Result" ||
				d.Name == "List" {
				d.Fail("duplicate or reserved declaration %q", d.Name)
			}

			sym := &symbol{
				file: f,
				decl: d,
			}
			f.symbols[d.Name] = sym
			switch d.Kind {
			case "func":
				checkAttrs(d.Attrs, "private inline cold test noheap depends")
				if d.Attrs.Has("test") && len(d.Params) > 0 {
					d.Fail("tests may not have type parameters")
				}
			case "var", "const":
				checkAttrs(d.Attrs, "private readonly")
				sym.global = p.addGlobal(f, d, "")
			default:
				sym.record = newRecord(p, f, d)
				p.records = append(p.records, sym.record)
			}
		}
	}
	for _, f := range p.files {
		for i, im := range f.source.Imports {
			source := files[g.Imports[f.source][i]]
			for _, name := range im.Names {
				sym := source.symbols[name.Name]
				if sym == nil || sym.file != source || sym.decl.Attrs.Has("private") {
					name.Fail("%s does not export %q", im.Module, name.Name)
				}
				checkName(name.Pos, name.Alias)
				if f.symbols[name.Alias] != nil || p.primitives[name.Alias] != nil ||
					name.Alias == "List" ||
					name.Alias == "Result" {
					name.Fail("duplicate imported name %q", name.Alias)
				}
				f.symbols[name.Alias] = sym
			}
		}
	}
}

func (p *program) signature(f *file, d *syntax.Decl, r *record, types map[string]*typ) *function {
	fn := &function{
		file:     f,
		decl:     d,
		receiver: r,
		generics: types,
	}
	if d.Attrs.Has("inline") && d.Attrs.Has("cold") {
		d.Fail("choose either @inline or @cold")
	}
	fn.name = fmt.Sprintf("%sf%d_%s", f.prefix, len(p.functions), d.Name)
	fn.result = p.resolve(f, d.Type, types)
	seen := make(map[string]bool)
	if r != nil {
		checkAttrs(d.Attrs, "private static readonly inline cold noheap depends")
		if len(d.Params) > 0 {
			d.Fail("generic methods are not supported yet")
		}

		if !d.Attrs.Has("static") {
			s := spec{
				typ:  r.typ,
				mode: mutable,
			}
			if d.Attrs.Has("readonly") {
				s.mode = borrow
			}

			if r.typ.kind == enumeration {
				s.mode = plain
			}
			fn.params = append(fn.params, parameter{
				spec:     s,
				readonly: r.typ.kind == enumeration,
				name:     "this",
				pos:      d.Pos,
			})
			seen["this"] = true
		}
		switch d.Name {
		case "new", "destroy":
			if r.typ.kind != class || d.Attrs.Has("static") || d.Attrs.Has("readonly") {
				d.Fail("%s must be a mutable class method", d.Name)
			}

			if d.Name == "destroy" && (len(d.Args) != 0 || d.Type != nil) {
				d.Fail("destroy takes no parameters and cannot fail")
			}

			if d.Type != nil && fn.result.typ != p.resultType(spec{
				typ: voidType,
			}) {
				d.Fail("new must return nothing or plain Result")
			}
		}
	}
	for _, arg := range d.Args {
		checkName(arg.Pos, arg.Name)
		checkAttrs(arg.Attrs, "borrow borrow_mut owned readonly")
		if seen[arg.Name] {
			arg.Fail("duplicate parameter %s", arg.Name)
		}
		seen[arg.Name] = true
		s := p.resolve(f, arg.Type, types)
		if (s.typ.kind == text || s.typ.kind == class || s.typ.kind == list || s.typ.kind == slice) &&
			access(arg.Type.Attrs) == plain &&
			access(arg.Attrs) == plain {
			s.mode = borrow
		}
		s = mergeMode(arg.Pos, s, arg.Attrs)
		if r != nil && d.Name == "new" && s.mode == owned {
			arg.Fail("constructors cannot take owners before allocation succeeds")
		}

		if s.typ.kind == result && s.mode != owned || s.typ.kind == failure {
			arg.Fail("pass an owned Result or its checked payload")
		}

		if s.mode == owned && s.typ.kind != text && s.typ.kind != class && s.typ.kind != list &&
			s.typ.kind != result {
			arg.Fail("%s is not an owning type", s.typ.name)
		}

		if s.mode == mutable && (s.typ.kind == text || s.immutable) {
			arg.Fail("cannot mutably borrow %s", s)
		}
		fn.params = append(fn.params, parameter{
			spec:     s,
			name:     arg.Name,
			pos:      arg.Pos,
			readonly: arg.Attrs.Has("readonly"),
		})
	}
	ret := d.Type
	payload := fn.result
	if payload.typ.kind == result {
		payload = payload.typ.elem
		if len(ret.Args) > 0 {
			ret = ret.Args[0]
		}
	}

	if payload.mode == mutable ||
		payload.mode == borrow && payload.typ.kind != text && payload.typ.kind != slice &&
			payload.typ.kind != class {
		d.Fail("only readonly string, slice and class borrows may be returned")
	}

	if ret != nil {
		if a := ret.Attrs.Get("borrow"); a != nil && len(a.Args) != 0 {
			if len(a.Args) != 1 || !seen[a.Args[0]] {
				a.Fail("borrow must name one parameter or this")
			}
			fn.dependency = a.Args[0]
		}
	}

	if a := d.Attrs.Get("depends"); a != nil {
		if len(a.Args) != 1 || !seen[a.Args[0]] || fn.dependency != "" || a.Args[0] == "this" {
			a.Fail("@depends requires one parameter and cannot be combined with a borrowed return")
		}

		if !(r != nil && d.Name == "new") && (payload.mode != owned || payload.typ.kind != class) {
			a.Fail("@depends requires a constructor or a returned owner")
		}
		fn.dependency = a.Args[0]
	}

	if fn.dependency != "" {
		for _, param := range fn.params {
			if param.name == fn.dependency && param.mode != borrow && param.mode != mutable {
				d.Fail("dependency %s must be a borrowed parameter", param.name)
			}
		}
	}

	if d.Attrs.Has("test") {
		if len(fn.params) != 0 || fn.result.typ != voidType && fn.result.typ != p.resultType(spec{
			typ: voidType,
		}) {
			d.Fail("test must take no parameters and return nothing or Result")
		}
		p.tests = append(p.tests, fn)
	}

	if r == nil && f == p.files[0] && d.Name == "main" {
		p.main = fn
	}
	fn.code = &ir.Func{
		Name:   fn.name,
		Pos:    d.Pos,
		Inline: d.Attrs.Has("inline"),
		Cold:   d.Attrs.Has("cold"),
	}
	p.functions = append(p.functions, fn)
	return fn
}

func (p *program) addGlobal(f *file, d *syntax.Decl, prefix string) *global {
	g := &global{
		file: f,
		decl: d,
	}
	name := fmt.Sprintf("%sg%d_%s%s", f.prefix, len(p.globals), prefix, d.Name)
	g.binding = &binding{
		pos:      d.Pos,
		name:     d.Name,
		global:   true,
		readonly: d.Attrs.Has("readonly") || d.Kind == "const",
	}
	g.binding.loc = ir.Global(name, ir.Type{})
	p.globals = append(p.globals, g)
	return g
}
