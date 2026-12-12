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
			Release:  options.Release,
			Dispatch: make(map[string]*ir.Dispatch),
		},
		primitives:         builtins(),
		composites:         make(map[compositeKey]*typ),
		instances:          make(map[string]*function),
		specializedRecords: make(map[string]*record),
	}
	p.declare(g)
	p.linkParents()
	p.prepareRecords()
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
		fn := p.functions[i]
		if p.output.Dispatch[fn.name] == nil {
			p.lower(fn)
		}
	}
	p.checkEffects()
	if !options.Library {
		p.castIndexes()
		p.output.Optimize()
	}

	return p.output, nil
}

func mergeMode(pos syntax.Pos, s spec, attrs syntax.Attrs) spec {
	m := access(attrs)
	if m != plain {
		if s.mode != plain && s.mode != m && !s.typ.resource() && s.typ.kind != slice &&
			s.typ.kind != contract && s.typ.kind != reprWriter && !s.typ.optionalRef() {
			pos.Fail("conflicting modes for %s", s)
		}
		s.mode = m
	}

	return s
}

func newRecord(p *program, f *file, d *syntax.Decl) *record {
	checkAttrs(d.Attrs, "private")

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
	if d.Kind == "interface" {
		if len(d.Fields) != 0 || len(d.Bases) != 0 || len(d.Params) != 0 || len(d.Methods) == 0 {
			d.Fail("an interface must declare one or more method signatures only")
		}
		r.typ.kind = contract
		r.typ.layout = ir.Aggregate(16, 8)
	}

	if d.Kind == "class" {
		r.typ.kind = class
		r.typ.layout = ir.Pointer
	}

	if d.Kind == "struct" {
		var constructor, destructor bool
		for _, method := range d.Methods {
			constructor = constructor || method.Name == "new"
			destructor = destructor || method.Name == "destroy"
		}
		if constructor != destructor {
			d.Fail("owning structs require both new and destroy")
		}

		if destructor {
			r.typ.kind = resource
		}
	}

	if d.Kind == "enum" {
		p.enumeration(r)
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
