package compiler

import (
	"maps"

	"github.com/ArtoriaLabs/artoria-lang/internal/compiler/numbers"
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) iterate(s *syntax.Stmt) bool {
	checkAttrs(s.Attrs, "borrow borrow_mut")
	if s.Name == "" && len(s.Attrs) != 0 {
		s.Fail("iteration mode requires an element")
	}

	l := &loopScope{
		parent: b.loop,
		depth:  b.level,
		start:  b.label(),
		next:   b.label(),
		end:    b.label(),
	}
	b.loop = l
	var bounds numbers.Interval
	var index, limit, data ir.Value
	var elem *typ
	var source *binding
	mode := borrow
	if s.Attrs.Has("borrow_mut") {
		mode = mutable
	}

	if s.Name != "" {
		if s.Right == nil {
			s.Fail("expected a collection")
		}

		if s.Right.Op == ".." {
			if mode == mutable || s.Index != "" {
				s.Fail("range iteration takes a single readonly index")
			}

			mode = plain
			start := b.eval(s.Right.Left, nil)
			elem = start.typ
			if elem.kind != integer {
				s.Fail("range endpoints must be integers")
			}
			index = b.snapshotToSlot(start.loc)
			stop := b.eval(s.Right.Right, elem)
			b.require(stop, elem)
			limit = b.snapshot(stop.loc)
			bounds = numbers.Induction(start.bounds, stop.bounds, elem.limits)
		} else {
			x := b.eval(s.Right, nil)
			if x.ephemeral {
				s.Fail("bind the collection before iterating")
			}

			if mode == mutable {
				b.writable(x)
				if x.typ == stringType || x.typ.elem.mode == borrow || x.typ.elem.typ == stringType ||
					x.typ.elem.immutable {
					s.Fail("cannot mutate readonly elements")
				}
			}
			data, limit, elem = b.contents(x)
			data = b.snapshot(data)
			limit = b.snapshot(limit)
			index = b.temp(ir.I64)
			b.zero(index)
			source = x.origin()
			if s.Index != "" {
				count := numbers.Size()
				if x.typ.kind == array {
					count = b.length(x).bounds
				}
				bounds = numbers.Induction(numbers.Size(), count, longType.limits)
			}
		}
		b.releaseTemps()
	}
	// Do not carry a proof about a mutable value across the loop back edge.
	for sym, f := range b.state {
		if !sym.readonly {
			f.bounds = sym.typ.limits
			if sym.typ.kind != result {
				f.tag = 0
			}
			b.state[sym] = f
		}
	}
	l.entry = maps.Clone(b.state)
	b.mark(l.start)
	if s.Name != "" {
		b.branch(ir.If, b.op(ir.Ge, ir.Byte, index, limit), l.end)
		b.level++
		if s.Index != "" {
			b.bind(&binding{
				name:     s.Index,
				pos:      s.Pos,
				spec:     valueSpec(longType),
				loc:      index,
				readonly: true,
			}, fact{
				bounds: bounds,
			})
		}

		loc := index
		if data.Valid() {
			loc = b.element(data, index, elem)
			bounds = elem.limits
		}

		item := &binding{
			spec: spec{
				typ:  elem,
				mode: mode,
			},
			name:      s.Name,
			pos:       s.Pos,
			loc:       loc,
			source:    source,
			iteration: true,
			readonly:  mode != mutable,
		}
		b.bind(item, fact{
			bounds: bounds,
		})
		b.level--
	} else if s.Right != nil {
		condition := b.truth(b.eval(s.Right, nil))
		b.releaseTemps()
		b.branch(ir.Unless, condition, l.end)
		l.entry = b.join(l.entry, maps.Clone(b.state))
		b.refine(s.Right, true)
	}

	open := b.block(s.Body)
	if open {
		b.join(l.entry, b.state)
	}
	b.mark(l.next)
	if index.Valid() {
		b.emit(ir.Inst{
			Op:  ir.Add,
			Dst: index,
			X:   index,
			Y:   ir.Imm(index.Type, 1),
		})
	}
	b.jump(l.start)
	b.mark(l.end)
	b.loop = l.parent
	b.state = nil
	if s.Right != nil {
		b.state = l.entry
		if s.Name == "" {
			b.refine(s.Right, false)
		}
	}
	for _, path := range l.breaks {
		b.state = b.join(b.state, path)
	}
	return b.state != nil
}

func (b *builder) loopExit(s *syntax.Stmt) {
	l := b.loop
	if l == nil {
		s.Fail("%s outside loop", s.Op)
	}

	path := make(flow)
	for sym, f := range b.state {
		if sym.level > l.depth {
			b.obligation(sym, f, false)
		} else {
			path[sym] = f
		}
	}
	if s.Op == "break" {
		l.breaks = append(l.breaks, path)
		b.jump(l.end)
	} else {
		b.join(l.entry, path)
		b.jump(l.next)
	}
}
