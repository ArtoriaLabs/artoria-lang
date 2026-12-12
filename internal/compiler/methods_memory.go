package compiler

import (
	"math/big"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

// The runtime alone may turn a native address into storage. These operations
// share the backend's normal typed loads, stores and Windows calling convention.
func (b *builder) rawMemory(callee *syntax.Expr, args []*syntax.Expr) value {
	name := callee.Text
	if name != "size" {
		b.effect("raw." + name)
	}

	word := b.primitives["uint64"]
	var target *typ
	if name == "load" || name == "size" {
		if len(callee.Types) != 1 {
			callee.Fail("raw.%s requires a value type", name)
		}

		s := b.resolve(b.file, callee.Types[0], b.genericTypes())
		if s.mode != plain || !s.typ.plainData() {
			callee.Fail("raw.%s requires a self-contained type", name)
		}
		target = s.typ
	} else if len(callee.Types) != 0 {
		callee.Fail("unexpected type argument for raw.%s", name)
	}
	switch name {
	case "callback":
		b.arity(name, args, 1)
		fn := b.callback(args[0], nil)
		return makeValue(word, functionAddress(fn))
	case "invoke_result":
		b.arity(name, args, 3)
		entry := b.rawWord(args[0])
		result := b.rawWord(args[1])
		input := b.rawWord(args[2])
		b.emit(ir.Inst{
			Op:   ir.Call,
			X:    entry,
			Args: []ir.Value{result, input},
		})
		return noValue()
	case "size":
		b.arity(name, args, 0)
		return intValue(longType, big.NewInt(int64(target.layout.Size)))
	case "address", "data":
		b.arity(name, args, 1)
		v := b.eval(args[0], nil)
		if name == "data" {
			b.require(v, stringType)
			return makeValue(word, b.snapshot(v.loc.At(0, ir.Pointer)))
		}

		if v.typ == voidType || v.mode == owned && v.binding == nil {
			callee.Fail("address requires stable storage")
		}

		return makeValue(word, b.address(v.loc))
	case "load":
		b.arity(name, args, 1)
		ptr := b.eval(args[0], word)
		b.require(ptr, word)
		return makeValue(target, b.snapshotToSlot(b.deref(ptr.loc, target.layout)))
	case "store", "view":
		b.arity(name, args, 2)
		ptr := b.eval(args[0], word)
		b.require(ptr, word)
		address := b.snapshot(ptr.loc)
		if name == "view" {
			length := b.eval(args[1], longType)
			b.require(length, longType)
			text := b.temp(ir.Text)
			b.copy(text.At(0, ir.Pointer), address)
			b.copy(text.At(8, ir.I64), length.loc)
			return makeValue(stringType, text)
		}

		item := b.eval(args[1], nil)
		if !item.typ.plainData() || item.mode == owned {
			callee.Fail("raw.store requires a self-contained value")
		}
		b.copy(b.deref(address, item.typ.layout), item.loc)
		return noValue()
	}
	callee.Fail("unknown raw memory operation %s", name)
	return noValue()
}

func (b *builder) rawWord(e *syntax.Expr) ir.Value {
	word := b.primitives["uint64"]
	x := b.eval(e, word)
	b.require(x, word)
	return b.snapshot(x.loc)
}

func (b *builder) callback(target *syntax.Expr, args []*syntax.Expr) *function {
	sym := b.file.symbols[target.Text]
	if target.Op != "name" || sym == nil || sym.decl.Kind != "func" || sym.decl.Attrs.Has("extern") ||
		b.locals[target.Text] != nil {
		target.Fail("expected a named ATL function")
	}

	return b.instantiate(sym, target, args)
}
