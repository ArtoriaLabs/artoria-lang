package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) schedule(s *syntax.Stmt) {
	checkAttrs(s.Attrs, "on_error")
	d := deferred{
		onError: s.Attrs.Has("on_error"),
	}
	if d.onError {
		b.returningResult()
	}

	repeated := b.loop != nil || len(b.repeated) > 0

	call := s.Right
	if call.Op != "call" {
		s.Fail("defer requires a call")
	}

	target := call.Left
	if target.Op == "." &&
		(target.Text == "destroy" || target.Text == "join_discard" || target.Text == "release") {
		b.arity(target.Text, call.Args, 0)
		var v value
		if b.base != nil && target.Left.Op == "name" && target.Left.Text == "base" {
			v = b.read(b.base)
		} else {
			v = b.eval(target.Left, nil)
		}

		if v.binding == nil || v.mode != owned || v.payload {
			s.Fail("deferred destruction requires a named owner")
		}

		sym := v.binding
		if (sym.typ.kind == shared) != (target.Text == "release") {
			s.Fail("use release() for a shared handle")
		}

		joining := sym.typ.kind == thread
		if joining != (target.Text == "join_discard") {
			s.Fail("use join_discard() for a thread and destroy() for other owners")
		}

		if joining {
			if d.onError && b.loop != nil {
				s.Fail("join the worker within the iteration before leaving the loop")
			}

			if !d.onError && sym.depends != nil && b.level > 1 {
				s.Fail("a deferred join cannot outlive a borrowed input's scope")
			}
		} else {
			b.checkJoinOrder(sym)
		}

		if !joining && sym.depends != nil && !sym.depends.global {
			root := sym.depends
			for root.parent != nil {
				root = root.parent
			}
			f := b.state[root]
			f.locked = true
			b.state[root] = f
		}

		f := b.state[sym]
		if f.locked {
			s.Fail("a previously deferred call still needs %s", sym.name)
		}

		if f.deferred || f.onError {
			s.Fail("cleanup already scheduled for %s", sym.name)
		}

		if b.loop != nil && sym.level <= b.loop.depth {
			s.Fail("cannot repeatedly destroy an owner from outside the loop")
		}

		if repeated && !(joining && d.onError) {
			v.loc = b.snapshotToSlot(v.loc)
			d.captures = append(d.captures, v.loc)
			f.locked = v.typ.kind == list || v.typ.kind == resource
		}
		f.deferred = !d.onError
		f.onError = d.onError
		b.state[sym] = f
		start := len(b.code.Code)
		if joining {
			b.discardThread(v)
		} else {
			b.destroy(v)
		}
		d.code = append(d.code, b.code.Code[start:]...)
		b.code.Code = b.code.Code[:start]
	} else {
		if target.Op != "name" {
			s.Fail("expected a named function or owner.destroy()")
		}

		sym := b.file.symbols[target.Text]
		if sym == nil || sym.decl.Kind != "func" {
			s.Fail("deferred call must name an ATL function")
		}

		fn := b.instantiate(sym, target, call.Args)
		if fn.decl.Attrs.Has("extern") {
			b.effect(fn.name)
		}

		if fn.result.typ != voidType {
			s.Fail("a deferred function cannot return a value")
		}
		b.arity(target.Text, call.Args, len(fn.params))
		var args []ir.Value
		for i, arg := range call.Args {
			param := fn.params[i]
			v := b.eval(arg, param.typ)
			b.require(v, param.typ)
			if v.ephemeral || param.mode == owned || param.mode == mutable {
				arg.Fail("deferred arguments require stable values or readonly borrows")
			}

			if param.mode == borrow && v.origin() != nil {
				root := v.origin()
				if !root.global {
					f := b.state[root]
					f.locked = true
					b.state[root] = f
				}
			}

			saved := b.snapshotToSlot(v.loc)
			d.captures = append(d.captures, saved)
			if saved.Type.Kind == ir.Block || param.mode == borrow && param.typ.kind != class {
				saved = b.address(saved)
			}
			args = append(args, saved)
		}
		d.code = []ir.Inst{
			{
				Op:   ir.Call,
				Func: fn.name,
				Args: args,
				Pos:  s.Pos,
			},
		}
	}

	if repeated {
		b.pushDefer(d)
		return
	}
	d.active = b.temp(ir.Byte)
	b.copy(d.active, ir.Imm(ir.Byte, 1))
	b.defers = append(b.defers, d)
}

func (b *builder) cleanup() {
	if len(b.defers) == 0 && len(b.repeated) == 0 {
		return
	}

	prologue := make([]ir.Inst, 0, len(b.defers)+len(b.code.Code))
	if b.deferStack.Valid() {
		prologue = append(prologue, ir.Inst{
			Op:  ir.Zero,
			Dst: b.deferStack,
			Pos: b.fn.decl.Pos,
		})
	}
	for _, d := range b.defers {
		prologue = append(prologue, ir.Inst{
			Op:  ir.Zero,
			Dst: d.active,
			Pos: b.fn.decl.Pos,
		})
	}
	b.code.Code = append(prologue, b.code.Code...)
	if b.deferStack.Valid() {
		b.popDefers()
	}
	for i := len(b.defers) - 1; i >= 0; i-- {
		d := b.defers[i]
		skip := b.label()
		b.branch(ir.Unless, d.active, skip)
		if d.onError {
			b.branch(ir.Unless, b.fn.result.typ.flag(b.ret), skip)
		}
		b.code.Code = append(b.code.Code, d.code...)
		b.mark(skip)
	}
}

// The first loop registration starts a dynamic suffix. Every later site
// uses the same stack, preserving LIFO order across branches and nested loops.
func (b *builder) pushDefer(d deferred) {
	if !b.deferStack.Valid() {
		b.deferStack = b.temp(ir.Aggregate(24, 8))
	}

	size := 8
	for _, v := range d.captures {
		size += ir.Align(v.Type.Size, 8)
	}
	base := b.call(
		"atl_defer_push",
		ir.Pointer,
		b.deferStack.Addr(),
		ir.Int(size),
		ir.Int(len(b.repeated)),
	)
	record := base.Deref(ir.Word)
	offset := 8
	for _, v := range d.captures {
		b.copy(record.At(offset, v.Type), v)
		offset += ir.Align(v.Type.Size, 8)
	}
	b.repeated = append(b.repeated, d)
}

func (b *builder) popDefers() {
	next, done := b.label(), b.label()
	b.mark(next)
	base := b.call("atl_defer_pop", ir.Pointer, b.deferStack.Addr())
	b.branch(ir.Unless, base, done)
	record := base.Deref(ir.Word)
	for id, d := range b.repeated {
		skip := b.label()
		b.branch(ir.Unless, b.op(ir.Eq, ir.Byte, record, ir.Int(id)), skip)
		if d.onError {
			b.branch(ir.Unless, b.fn.result.typ.flag(b.ret), next)
		}

		offset := 8
		for _, v := range d.captures {
			b.copy(v, record.At(offset, v.Type))
			offset += ir.Align(v.Type.Size, 8)
		}
		b.code.Code = append(b.code.Code, d.code...)
		b.jump(next)
		b.mark(skip)
	}
	b.mark(done)
	b.invoke("atl_list_drop", b.deferStack.Addr())
}
