package compiler

import (
	"maps"

	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

// Last uses are statement-granular. A use inside a loop may repeat, so a
// borrow defined outside it remains live through the back edge.
func (b *builder) scan(body []*syntax.Stmt) {
	for _, s := range body {
		b.step++
		b.last[s] = b.step
		b.scanExpr(s.Left)
		b.scanExpr(s.Right)
		b.scan(s.Body)
		b.scan(s.Else)
		for _, arm := range s.Arms {
			for _, e := range arm.Targets {
				b.scanExpr(e)
			}
			b.scan(arm.Body)
		}
		if s.Op == "for" || s.Op == "while" {
			b.repeats = append(b.repeats, repetition{
				b.last[s],
				b.step,
			})
		}
	}
}

func (b *builder) scanExpr(e *syntax.Expr) {
	if e == nil {
		return
	}

	if e.Op == "name" {
		b.uses[e.Text] = b.step
	}
	b.scanExpr(e.Left)
	b.scanExpr(e.Right)
	b.scanExpr(e.Other)
	for _, arg := range e.Args {
		b.scanExpr(arg)
	}
}

func (b *builder) block(body []*syntax.Stmt) bool {
	b.level++
	open := true
	for _, s := range body {
		if !open {
			s.Fail("unreachable statement")
		}
		b.step = b.last[s]
		b.pos = s.Pos
		open = b.statement(s)
		b.checkPending()
		b.releaseTemps()
	}
	for name, sym := range b.locals {
		if sym.level == b.level {
			if open {
				b.obligation(sym, b.state[sym], false)
			}
			delete(b.state, sym)
			delete(b.locals, name)
		}
	}
	b.level--
	return open
}

func (b *builder) obligation(s *binding, f fact, errorPath bool) {
	if s == b.base {
		parent := s.typ.record
		if b.fn.decl.Name == "new" && !errorPath {
			if f.dead && parent.needsInit || f.deferred {
				b.pos.Fail("constructor must initialize and retain base with base.new")
			}

			return
		}

		if !parent.needsDrop {
			return
		}
	}

	if s.field != nil && b.fn.decl.Name == "new" && !errorPath {
		if f.dead || f.deferred {
			b.pos.Fail("constructor must initialize and retain %s", s.name)
		}

		return
	}

	if s.mode != owned || f.dead || f.deferred || f.onError && errorPath {
		return
	}

	if s.typ.kind == thread {
		b.pos.Fail("thread %q from %s needs .join() on this path", s.name, s.pos)
	}

	if s.typ.kind == result {
		if f.tag == 1 && s.typ.elem.mode != owned {
			return
		}
		b.pos.Fail("unhandled Result %q from %s", s.name, s.pos)
	}
	b.pos.Fail("owner %q from %s needs destroy(), defer or transfer on this path", s.name, s.pos)
}

func (b *builder) checkExit(errorPath bool) {
	b.checkPending()
	for s, f := range b.state {
		b.obligation(s, f, errorPath)
	}
}

func (b *builder) checkPending() {
	for _, pos := range b.pending {
		pos.Fail(
			"temporary owner can escape cleanup, bind it and schedule cleanup before continuing",
		)
	}
}

func (b *builder) join(left, right flow) flow {
	if left == nil {
		return right
	}

	if right == nil {
		return left
	}

	out := maps.Clone(left)
	for s, a := range left {
		c := right[s]
		if s.typ.kind == result && s.typ.elem.mode != owned && a.dead != c.dead {
			// A known plain success has no remaining cleanup obligation.
			if a.tag == 1 && c.dead || c.tag == 1 && a.dead {
				a.dead = true
				c.dead = true
			}
		}

		if s.mode == owned &&
			(a.dead != c.dead || a.deferred != c.deferred || a.onError != c.onError) {
			b.pos.Fail("ownership of %q differs between paths", s.name)
		}

		if a.tag != c.tag {
			a.tag = 0
		}

		if s.typ.kind == integer {
			a.bounds = a.bounds.Union(c.bounds)
		}
		a.locked = a.locked || c.locked
		out[s] = a
	}
	return out
}

func (s *binding) root() *binding {
	for s != nil && s.source != nil {
		s = s.source
	}
	return s
}

func (s *binding) overlaps(other *binding) bool {
	for parent := s; parent != nil; parent = parent.parent {
		if parent == other {
			return true
		}
	}
	for parent := other; parent != nil; parent = parent.parent {
		if parent == s {
			return true
		}
	}
	return false
}

func (v value) origin() *binding {
	if v.source != nil {
		return v.source.root()
	}

	return v.binding.root()
}

// Hold the backing storage while evaluating later operands. A copy of a
// string or list descriptor alone cannot keep its allocation alive.
func (b *builder) protect(v value) func() {
	start := len(b.loans)
	if root := v.origin(); root != nil {
		b.loans = append(b.loans, loan{
			source: root,
		})
	}

	return func() {
		b.loans = b.loans[:start]
	}
}

func (b *builder) accessSource(s *binding, write bool) {
	b.accessStorage(s, write, false)
}

func (b *builder) accessStorage(s *binding, write, allocate bool) {
	if s == nil {
		return
	}

	root := s.root()
	if write {
		for parent := root.parent; parent != nil; parent = parent.parent {
			if b.state[parent].locked {
				b.pos.Fail("%q is still used by defer", parent.name)
			}
		}
	}
	for _, l := range b.loans {
		if write && l.source.overlaps(root) {
			b.pos.Fail("conflicting access to %q during borrow", root.name)
		}
	}
	for alias, f := range b.state {
		if alias.depends != nil && !f.dead && alias.depends.overlaps(root) &&
			(write && !allocate || alias.typ.exclusiveThread()) {
			if alias.typ.hasThread() {
				b.pos.Fail("cannot access %s until %s has joined", root.name, alias.name)
			}
			b.pos.Fail("%s must remain valid while %s depends on it", root.name, alias.name)
		}

		if alias == s || alias.source == nil || !alias.root().overlaps(root) || f.dead ||
			alias.lastUse < b.step && !f.locked && !alias.iteration {
			continue
		}

		if write || alias.mode == mutable {
			b.pos.Fail("%q is borrowed by %q", root.name, alias.name)
		}
	}
}

func (b *builder) read(s *binding) value {
	if s.global && !s.readonly {
		b.effect("global " + s.name)
	}

	if s.constant != nil {
		return *s.constant
	}

	f := b.state[s]
	if f.dead {
		b.pos.Fail("%q has already been moved, handled or destroyed", s.name)
	}
	b.accessSource(s, false)
	v := value{
		spec:     s.spec,
		loc:      s.loc,
		binding:  s,
		depends:  s.depends,
		pooled:   s.pooled,
		bounds:   f.bounds,
		readonly: s.readonly || s.immutable || s.mode == borrow,
	}
	if s.typ.kind == result {
		v.source = s.source
	}

	if s.typ.kind == class && s.mode == owned && !s.immutable {
		v.readonly = false
	}

	if s.global || s.mode == mutable {
		v.bounds = s.typ.limits
	}

	return v
}

func (b *builder) writable(v value) {
	if v.readonly || v.immutable || v.mode == borrow {
		b.pos.Fail("cannot mutate a readonly value")
	}

	if v.binding == nil && v.source == nil {
		b.pos.Fail("expected writable storage")
	}

	s := v.binding
	if s == nil {
		s = v.source
	}
	b.accessSource(s, true)
	f := b.state[s]
	if f.locked {
		b.pos.Fail("%q is still borrowed", s.name)
	}
}

func (b *builder) consume(v value) {
	if v.mode != owned {
		b.pos.Fail("expected an owner, got %s", v.spec)
	}

	s := v.binding
	if s == nil {
		if v.source != nil && v.typ.kind != result {
			b.pos.Fail("cannot move a borrowed value")
		}
		delete(b.pending, v.pending)
		return
	}
	b.accessSource(s, true)
	f := b.state[s]
	if s.global || s.mode != owned || f.dead || f.deferred || f.locked || f.onError {
		b.pos.Fail(
			"cannot consume %q while borrowed, unavailable or reserved for deferred cleanup",
			s.name,
		)
	}
	f.dead = true
	b.state[s] = f
}

func (b *builder) transfer(v value, implicit bool) value {
	if v.binding != nil && !implicit {
		b.pos.Fail("use move(%s) to transfer ownership", v.binding.name)
	}
	b.consume(v)
	if v.ephemeral {
		for i, loc := range b.temps {
			if loc == v.loc {
				b.temps = append(b.temps[:i], b.temps[i+1:]...)
				break
			}
		}
	}
	v.binding = nil
	if v.typ.kind != result {
		v.source = nil
	}
	v.pending = 0
	v.ephemeral = false
	return v
}
