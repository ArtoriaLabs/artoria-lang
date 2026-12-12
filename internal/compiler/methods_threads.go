package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

// A pending Result already owns a running worker on its success path.
func (t *typ) exclusiveThread() bool {
	if t.kind == result {
		t = t.elem.typ
	}

	return t.kind == thread && t.elem.mode == mutable
}

func (b *builder) startThread(args []*syntax.Expr) value {
	b.arity("Thread.start", args, 2)
	fn := b.callback(args[0], args[1:])
	t := fn.result.typ
	if len(fn.params) != 1 || t.kind != result || !t.elem.transferable() || fn.dependency != "" {
		args[0].Fail("expected a worker with one argument returning a self-contained Result")
	}

	param := fn.params[0]
	input := param.typ
	collection := (input.kind == slice || input.kind == list) && input.elem.mode == plain
	sharedView := input.kind == shared && input.elem.immutable && param.mode == borrow
	if param.mode == owned || !input.plainData() && input.kind != text && !collection && !sharedView {
		args[0].Fail(
			"worker input must be plain data, a string, plain elements or a readonly Shared<@immutable T>",
		)
	}
	fn.worker = true
	b.code.ExternalInput = true

	arg := b.coerce(b.eval(args[1], input), input)
	var depends *binding
	var size int
	data := arg.loc
	if param.mode == plain {
		if data.Type.Kind == ir.Block {
			size = data.Type.Size
			data = b.address(data)
		} else if data.Type.Kind == ir.Float {
			data = b.op(ir.Bitcast, b.floatWord(input).layout, data, ir.Value{})
		}
	} else {
		b.requireComplete(arg)
		depends = arg.origin()
		if arg.ephemeral || arg.mode == owned && arg.binding == nil ||
			(depends == nil || depends.global) && !arg.literal {
			args[1].Fail("worker borrows require a stable local or literal")
		}

		if param.mode == mutable {
			b.writable(arg)
			b.invalidate(arg)
		}
		data = b.address(data)
	}

	task := b.composite(thread, spec{
		typ:  t,
		mode: param.mode,
	}, 0)
	out := b.runtimeResult(
		valueSpec(task),
		"atl_thread_start",
		functionAddress(fn),
		data,
		ir.Int(t.layout.Size),
		ir.Int(size),
	)
	out.depends = depends
	return out
}

func (b *builder) joinThread(x value, name string, args []*syntax.Expr) value {
	if name != "join" && name != "join_discard" {
		b.pos.Fail("a thread must be joined with .join()")
	}
	b.arity(name, args, 0)
	if x.binding != nil {
		f := b.state[x.binding]
		f.onError = false
		b.state[x.binding] = f
	}
	b.consume(x)
	if name == "join_discard" {
		b.discardThread(x)
		return noValue()
	}

	return b.waitThread(x)
}

func (s spec) transferable() bool {
	for s.mode == owned && s.typ.kind == list {
		s = s.typ.elem
	}
	if s.mode == owned {
		return s.typ.kind == text
	}

	return s.mode == plain && (s.typ == voidType || s.typ.plainData())
}

func (b *builder) waitThread(x value) value {
	out := b.newResult(x.typ.elem.typ.elem)
	b.invoke("atl_thread_join", b.address(out.loc), b.address(x.loc), ir.Int(out.typ.layout.Size))
	return out
}

func (b *builder) discardThread(x value) {
	done := b.label()
	b.branch(ir.Unless, x.loc.At(0, ir.Pointer), done)
	out := b.waitThread(x)
	clean := b.label()
	b.branch(ir.Unless, out.typ.flag(out.loc), clean)
	b.invoke("atl_error_drop", b.address(out.loc))
	if out.typ.elem.mode == owned {
		b.jump(done)
		b.mark(clean)
		b.destroy(makeValue(out.typ.elem.typ, out.typ.payload(out.loc)))
	} else {
		b.mark(clean)
	}
	b.mark(done)
}

func (t *typ) hasThread() bool {
	return t.kind == thread || t.kind == result && t.elem.typ.kind == thread
}

// Destruction runs in reverse registration order. It must not invalidate a
// worker's input before the corresponding deferred join has run.
func (b *builder) checkJoinOrder(owner *binding) {
	for local, f := range b.state {
		if !f.dead && (f.deferred || f.onError) && local.typ.kind == thread &&
			local.depends.overlaps(owner.root()) {
			b.pos.Fail(
				"defer destruction of %s before deferring the join of %s",
				owner.name,
				local.name,
			)
		}
	}
}
