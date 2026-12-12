package compiler

import (
	"fmt"
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/project"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func Compile(g *project.Graph, options Options) (output *ir.Program, err error) {
	defer syntax.Catch(&err)
	p := &program{
		options: options,
		output: &ir.Program{
			Release: options.Release,
		},
		primitives: builtins(),
		composites: make(map[compositeKey]*typ),
		instances:  make(map[string]*function),
	}
	p.declare(g)
	for _, r := range p.records {
		p.layout(r)
	}
	for _, r := range p.records {
		for _, d := range r.decl.Methods {
			if r.methods[d.Name] != nil || r.fields[d.Name] != nil || r.statics[d.Name] != nil {
				d.Fail("duplicate member %q", d.Name)
			}
			r.methods[d.Name] = p.signature(r.file, d, r, nil)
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
	for _, file := range p.files {
		for _, d := range file.source.Decls {
			sym := file.symbols[d.Name]
			if d.Kind == "func" && len(d.Params) == 0 {
				sym.fn = p.signature(file, d, nil, nil)
			}
		}
	}
	p.entry()
	// Instantiations append concrete functions while callers are lowered.
	for i := 0; i < len(p.functions); i++ {
		p.lower(p.functions[i])
	}
	p.checkEffects()
	if !options.Library {
		p.output.Optimize()
	}

	return p.output, nil
}

func mergeMode(pos syntax.Pos, s spec, attrs syntax.Attrs) spec {
	m := access(attrs)
	if m != plain {
		if s.mode != plain && s.mode != m && s.typ.kind != class && s.typ.kind != slice &&
			s.typ.kind != list {
			pos.Fail("conflicting modes for %s", s)
		}
		s.mode = m
	}

	return s
}

func newRecord(f *file, d *syntax.Decl) *record {
	checkAttrs(d.Attrs, "private data_class")
	if len(d.Params) != 0 || len(d.Bases) != 0 || d.Kind == "interface" {
		d.Fail("generic records, inheritance and interfaces are not supported yet")
	}

	r := &record{
		file:    f,
		decl:    d,
		fields:  make(map[string]*field),
		methods: make(map[string]*function),
		statics: make(map[string]*global),
	}
	r.typ = &typ{
		name:   d.Name,
		kind:   structure,
		record: r,
	}
	if d.Kind == "class" {
		r.typ.kind = class
		r.typ.layout = ir.Pointer
	}

	if d.Kind == "enum" {
		r.typ.kind = enumeration
		r.typ.layout = ir.I32
		r.storage = ir.I32
		for i, item := range d.Fields {
			if r.fields[item.Name] != nil {
				item.Fail("duplicate enum member %s", item.Name)
			}
			r.fields[item.Name] = &field{
				decl:   item,
				offset: i,
			}
		}
	}

	return r
}

func specialization(d *syntax.Decl, args []*typ) string {
	var key strings.Builder
	fmt.Fprintf(&key, "%p", d)
	for _, arg := range args {
		fmt.Fprintf(&key, "/%p", arg)
	}
	return key.String()
}
