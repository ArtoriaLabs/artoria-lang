package compiler

// Resolve parents before laying out any classes. Whether a class has
// subclasses affects its layout, even if the subclass is declared later.
func (p *program) linkParents() {
	for _, f := range p.files {
		for _, d := range f.source.Decls {
			if d.Kind != "class" || len(d.Bases) == 0 {
				continue
			}

			first := d.Bases[0]
			base := f.symbols[first.Name]
			if base == nil || base.record == nil || base.record.typ.kind != class {
				continue
			}

			if first.Nullable || len(first.Attrs) != 0 || len(first.Args) != 0 ||
				len(base.decl.Params) != 0 {
				first.Fail("expected a non-generic parent class")
			}

			f.symbols[d.Name].record.parent = base.record
			base.record.subclassed = true
		}
	}
}

func (r *record) derives(target *record) bool {
	for current := r; current != nil; current = current.parent {
		if current == target {
			return true
		}
	}
	return false
}

func (r *record) method(name string) *function {
	if name == "new" || name == "destroy" {
		return r.methods[name]
	}

	for current := r; current != nil; current = current.parent {
		if fn := current.methods[name]; fn != nil {
			return fn
		}
	}
	return nil
}

func (r *record) findField(name string) *field {
	for current := r; current != nil; current = current.parent {
		if f := current.fields[name]; f != nil {
			return f
		}
	}
	return nil
}

func (r *record) staticField(name string) *global {
	for current := r; current != nil; current = current.parent {
		if g := current.statics[name]; g != nil {
			return g
		}
	}
	return nil
}

func (r *record) hasMember(name string) bool {
	return r.findField(name) != nil || r.method(name) != nil || r.staticField(name) != nil
}

func (r *record) checkInheritance() {
	parent := r.parent
	if parent == nil {
		return
	}

	if parent.needsInit && r.methods["new"] == nil {
		r.decl.Fail("constructor must initialize %s with base.new", parent.typ.name)
	}

	if parent.needsDrop && r.methods["destroy"] == nil {
		r.decl.Fail("destructor must release %s with base.destroy", parent.typ.name)
	}

	for _, field := range r.decl.Fields {
		if parent.hasMember(field.Name) {
			field.Fail("field %s hides an inherited member", field.Name)
		}
	}

	for _, method := range r.decl.Methods {
		if method.Name != "new" && method.Name != "destroy" && parent.hasMember(method.Name) {
			method.Fail("method %s hides an inherited member", method.Name)
		}
	}
}
