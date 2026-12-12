package compiler

import "github.com/ArtoriaLabs/artoria-lang/internal/syntax"

// Allocation applies only to the outer constructor. Argument evaluation is
// ordinary ATL and must not consume or reset the selected arena.
func (b *builder) allocate(s *syntax.Stmt, attr *syntax.Attr) value {
	if len(attr.Args) != 1 || s.Right == nil {
		attr.Fail("expected @allocator(pool) on a direct class initializer")
	}

	pool := b.locals[attr.Args[0]]
	if pool == nil || pool.typ != arenaType {
		attr.Fail("@allocator must name a local Arena")
	}

	storage := b.read(pool)
	if storage.readonly || storage.immutable {
		attr.Fail("@allocator requires a mutable Arena")
	}
	b.accessStorage(pool, true, true)
	defer b.protect(storage)()

	call := s.Right
	var context []*syntax.Expr
	if call.Op == "propagate" {
		call = call.Left
	} else if call.Op == "call" && call.Left.Op == "." && call.Left.Text == "return_err" {
		context = call.Args
		call = call.Left.Left
	}

	if call.Op != "call" || call.Left.Op != "." || call.Left.Text != "new" ||
		call.Left.Left.Op != "name" {
		attr.Fail("@allocator requires a direct Class.new(...) initializer")
	}

	target := call.Left.Left
	sym := b.file.symbols[target.Text]
	if sym == nil || sym.record == nil || sym.record.typ.kind != class ||
		b.locals[target.Text] != nil {
		attr.Fail("@allocator requires a class constructor")
	}

	out := b.construct(b.receiverRecord(sym, target), call.Args, pool)
	if call != s.Right {
		return b.resultMethod(out, "return_err", context)
	}

	return out
}
