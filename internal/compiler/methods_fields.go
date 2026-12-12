package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

// Only constructors and destructors can change a field's ownership state.
// Other methods see non-consuming access to the storage inside the instance.
func (b *builder) bindFields() {
	receiver := b.fn.receiver
	name := b.fn.decl.Name
	if receiver == nil || name != "new" && name != "destroy" {
		return
	}

	self := b.locals["this"]
	b.fieldOwners = make(map[*field]*binding)
	if receiver.parent != nil {
		b.base = &binding{
			spec: spec{
				typ:  receiver.parent.typ,
				mode: owned,
			},
			loc:    self.loc,
			name:   "base",
			pos:    b.fn.decl.Pos,
			parent: self,
		}
		b.state[b.base] = fact{
			dead: name == "new",
		}
	}
	for _, f := range receiver.ordered {
		if f.mode != owned && !(name == "new" && f.mode == borrow) {
			continue
		}

		storage := self.loc
		if receiver.typ.kind == class {
			storage = b.deref(self.loc, receiver.storage)
		}

		loc := storage.At(f.offset, f.typ.layout)
		owner := &binding{
			spec:   f.spec,
			loc:    loc,
			name:   "this." + f.decl.Name,
			pos:    f.decl.Pos,
			parent: self,
			field:  f,
		}
		b.bind(owner, fact{
			dead: name == "new",
		})
		b.fieldOwners[f] = owner
	}
}

func (b *builder) initializeField(s *syntax.Stmt) bool {
	lhs := s.Left
	if b.fn.decl.Name != "new" || b.fn.receiver == nil || s.Op != "=" || lhs.Op != "." ||
		lhs.Left.Op != "name" ||
		lhs.Left.Text != "this" {
		return false
	}

	sym := b.fieldOwners[b.fn.receiver.fields[lhs.Text]]
	if sym == nil {
		return false
	}

	if !b.state[sym].dead {
		s.Fail("cannot overwrite live field %s", sym.name)
	}

	v := b.coerce(b.eval(s.Right, sym.typ), sym.typ)
	if v.immutable && !sym.immutable {
		s.Fail("cannot discard @immutable")
	}

	if sym.mode == borrow {
		root := v.origin()
		if v.ephemeral || root == nil || root != b.locals[b.fn.dependency] {
			s.Fail("%s must borrow from the declared @depends source", sym.name)
		}
	} else {
		if v.depends != nil {
			s.Fail("owned field cannot erase an allocator or source dependency")
		}
		b.transfer(v, false)
	}
	b.copy(sym.loc, v.loc)
	b.state[sym] = fact{}
	return true
}

func (b *builder) requireComplete(v value) {
	if b.fn == nil || v.binding == nil || v.binding != b.locals["this"] {
		return
	}
	b.requireBase()
	for _, f := range b.fieldOwners {
		if b.state[f].dead {
			b.pos.Fail("cannot use this while %s is uninitialized or destroyed", f.name)
		}
	}
}

func (b *builder) subobject(parent *binding, f *field) *binding {
	if b.subobjects == nil {
		b.subobjects = make(map[fieldKey]*binding)
	}

	key := fieldKey{
		parent,
		f,
	}
	if s := b.subobjects[key]; s != nil {
		return s
	}

	s := &binding{
		name:   parent.name + "." + f.decl.Name,
		parent: parent,
		spec:   f.spec,
	}
	b.subobjects[key] = s
	return s
}
