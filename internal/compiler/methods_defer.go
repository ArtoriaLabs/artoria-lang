package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) schedule(s *syntax.Stmt) {
	checkAttrs(s.Attrs, "on_error")
	d := deferred{
		active:  b.temp(ir.Byte),
		onError: s.Attrs.Has("on_error"),
	}
	if d.onError {
		b.returningResult()
	}

	if b.loop != nil {
		s.Fail("defer in a loop needs dynamic registration")
	}

	call := s.Right
	if call.Op != "call" {
		s.Fail("defer requires a call")
	}

	target := call.Left
	if target.Op == "." && target.Text == "destroy" {
		b.arity("destroy", call.Args, 0)
		v := b.eval(target.Left, nil)
		if v.binding == nil || v.mode != owned || v.payload {
			s.Fail("deferred destruction requires a named owner")
		}

		sym := v.binding
		f := b.state[sym]
		if f.deferred || f.onError {
			s.Fail("cleanup already scheduled for %s", sym.name)
		}
		f.deferred = !d.onError
		f.onError = d.onError
		b.state[sym] = f
		start := len(b.code.Code)
		b.destroy(v)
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

		fn := b.instantiate(sym, target.Types)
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
	b.copy(d.active, ir.Imm(ir.Byte, 1))
	b.defers = append(b.defers, d)
}

func (b *builder) cleanup() {
	if len(b.defers) == 0 {
		return
	}

	prologue := make([]ir.Inst, 0, len(b.defers)+len(b.code.Code))
	for _, d := range b.defers {
		prologue = append(prologue, ir.Inst{
			Op:  ir.Zero,
			Dst: d.active,
			Pos: b.fn.decl.Pos,
		})
	}
	b.code.Code = append(prologue, b.code.Code...)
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
