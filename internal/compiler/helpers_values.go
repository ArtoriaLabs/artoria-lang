package compiler

import (
	"math/big"

	"github.com/ArtoriaLabs/artoria-lang/internal/compiler/numbers"
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
)

func makeValue(t *typ, loc ir.Value) value {
	return value{
		spec:   valueSpec(t),
		loc:    loc,
		bounds: t.limits,
	}
}

func noValue() value {
	return makeValue(voidType, ir.Value{})
}

func booleanValue(v bool) value {
	n := uint64(0)
	if v {
		n = 1
	}

	return makeValue(boolType, ir.Imm(ir.Byte, n))
}

func intValue(t *typ, n *big.Int) value {
	v := makeValue(t, ir.Imm(t.layout, n.Uint64()))
	if n.Sign() < 0 {
		v.loc.Bits = uint64(n.Int64())
	}
	v.bounds = numbers.Interval{
		Lo: n,
		Hi: n,
	}
	return v
}

func expected(t *typ) *typ {
	if t != nil && t.kind == result {
		return t.elem.typ
	}

	return t
}

func functionAddress(fn *function) ir.Value {
	return ir.Value{
		Symbol:  fn.name,
		Address: true,
		Type:    ir.Pointer,
	}
}
