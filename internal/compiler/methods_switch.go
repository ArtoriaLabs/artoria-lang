package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
	"maps"
)

func (b *builder) dispatch(s *syntax.Stmt) bool {
	failures := s.Op == "switch_err"
	x := b.eval(s.Right, nil)
	if failures {
		if x.typ.kind != result || x.binding == nil {
			s.Fail("switch_err requires a named Result")
		}
	} else {
		if x.ephemeral {
			s.Fail("bind the switch value before matching")
		}

		if !x.typ.scalar() && x.typ != stringType {
			s.Fail("switch expects a scalar or string")
		}
		x = b.freeze(x)
	}

	end := b.label()
	labels := make([]ir.Label, len(s.Arms))
	var otherwise ir.Label
	for i, arm := range s.Arms {
		labels[i] = b.label()
		if arm.Targets == nil {
			if otherwise != 0 {
				arm.Fail("duplicate default arm")
			}
			otherwise = labels[i]
		}
		for _, target := range arm.Targets {
			if failures {
				b.branch(ir.If, b.errorMatch(x, target), labels[i])
			} else {
				item := b.eval(target, x.typ)
				if !item.loc.IsConst() && !item.literal {
					target.Fail("case needs a constant")
				}
				b.branch(ir.If, b.binaryOp(ir.Eq, x, item).loc, labels[i])
			}
		}
	}
	before, outer := b.state, b.handler
	var after flow
	if otherwise == 0 {
		if failures {
			s.Fail("switch_err needs a default arm")
		}
		after = before
		otherwise = end
	}
	b.jump(otherwise)
	b.releaseTemps()
	for i, arm := range s.Arms {
		b.mark(labels[i])
		b.state = maps.Clone(before)
		depth := len(b.replaced)
		if failures {
			b.handler = x.binding
			if arm.Targets != nil {
				f := b.state[x.binding]
				f.tag = -1
				b.state[x.binding] = f
				b.replaced = append(b.replaced, x.binding)
			}
		}

		if b.block(arm.Body) {
			if failures {
				b.obligation(x.binding, b.state[x.binding], false)
			}
			after = b.join(after, b.state)
			b.jump(end)
		}
		b.replaced = b.replaced[:depth]
	}
	b.mark(end)
	b.handler = outer
	b.state = after
	return after != nil
}

func (b *builder) conditionalReturn(e *syntax.Expr) {
	test := b.truth(b.eval(e.Left, nil))
	b.releaseTemps()
	no := b.label()
	b.branch(ir.Unless, test, no)
	before := maps.Clone(b.state)
	b.refine(e.Left, true)
	depth := len(b.replaced)
	condition := e.Left
	if condition.Op == "call" && condition.Left.Op == "." && condition.Left.Text == "is_err_of" &&
		condition.Left.Left.Op == "name" && e.Other.Op == "name" &&
		condition.Left.Left.Text == e.Other.Text {
		if sym := b.locals[e.Other.Text]; sym != nil && sym.typ.kind == result {
			b.replaced = append(b.replaced, sym)
		}
	}
	b.returnValue(e.Right)
	b.replaced = b.replaced[:depth]
	b.mark(no)
	b.state = before
	b.refine(e.Left, false)
	b.returnValue(e.Other)
}
