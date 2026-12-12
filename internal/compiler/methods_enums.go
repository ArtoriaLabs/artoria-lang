package compiler

import (
	"math/big"
)

func (p *program) enumeration(r *record) {
	backing := intType
	if ref := r.decl.Type; ref != nil {
		backing = p.primitives[ref.Name]
		if backing == nil || backing.kind != integer || len(ref.Args) != 0 || len(ref.Attrs) != 0 ||
			ref.Nullable {
			ref.Fail("enum backing type must be an integer")
		}
	}

	t := r.typ
	t.kind = enumeration
	t.elem = valueSpec(backing)
	t.layout = backing.layout
	t.limits = backing.limits
	r.storage = backing.layout
	r.members = make(map[string]*big.Int, len(r.decl.Fields))

	// Keep the next value unbounded until an implicit member actually uses it.
	// In particular a final member may be the largest uint64.
	next := new(big.Int)
	for _, item := range r.decl.Fields {
		checkName(item.Pos, item.Name)
		if r.members[item.Name] != nil {
			item.Fail("duplicate enum member %s", item.Name)
		}

		if item.Init != nil {
			next = enumLiteral(item.Init, backing)
		} else if !backing.limits.contains(next) {
			item.Fail("enum member %s exceeds %s", item.Name, backing.name)
		}
		r.members[item.Name] = next
		next = new(big.Int).Add(next, big.NewInt(1))
	}
}
