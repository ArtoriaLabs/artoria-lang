package numbers

import (
	"math"
	"math/big"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
)

func Limits(layout ir.Type) Interval {
	bits := layout.Size * 8
	if layout.Kind == ir.Signed {
		bits--
	}

	limit := new(big.Int).Lsh(big.NewInt(1), uint(bits))
	lo := new(big.Int)
	if layout.Kind == ir.Signed {
		lo.Neg(limit)
	}

	return Interval{
		Lo: lo,
		Hi: new(big.Int).Sub(limit, big.NewInt(1)),
	}
}

func smaller(x, y *big.Int) *big.Int {
	if x.Cmp(y) < 0 {
		return x
	}

	return y
}

func larger(x, y *big.Int) *big.Int {
	if x.Cmp(y) > 0 {
		return x
	}

	return y
}

func Fold(op ir.Op, a, b *big.Int) *big.Int {
	n := new(big.Int)
	switch op {
	case ir.Add:
		return n.Add(a, b)
	case ir.Sub:
		return n.Sub(a, b)
	case ir.Mul:
		return n.Mul(a, b)
	case ir.Div:
		return n.Quo(a, b)
	case ir.Mod:
		return n.Rem(a, b)
	case ir.And:
		return n.And(a, b)
	case ir.Or:
		return n.Or(a, b)
	case ir.Xor:
		return n.Xor(a, b)
	case ir.Shl:
		return n.Lsh(a, uint(b.Uint64()))
	case ir.Shr:
		return n.Rsh(a, uint(b.Uint64()))
	}
	panic("invalid fold operator")
}

func Wrap(n *big.Int, layout ir.Type, limits Interval) *big.Int {
	span := new(big.Int).Lsh(big.NewInt(1), uint(8*layout.Size))
	out := new(big.Int).Mod(n, span)
	if out.Cmp(limits.Hi) > 0 {
		out.Sub(out, span)
	}

	return out
}

func Comparison(op ir.Op, order int) bool {
	switch op {
	case ir.Eq:
		return order == 0
	case ir.Ne:
		return order != 0
	case ir.Lt:
		return order < 0
	case ir.Le:
		return order <= 0
	case ir.Gt:
		return order > 0
	case ir.Ge:
		return order >= 0
	}
	panic("invalid comparison")
}

// Sizes use the signed index type, but the descriptor cannot hold a
// negative length or capacity.
func Size() Interval {
	return Interval{
		Lo: new(big.Int),
		Hi: big.NewInt(math.MaxInt64),
	}
}

// The end is exclusive. Empty loops still typecheck their bodies using the
// declared type instead of manufacturing an inverted interval.
func Induction(first, end, fallback Interval) Interval {
	if first.Lo.Cmp(end.Hi) >= 0 {
		return fallback
	}

	return Interval{
		Lo: first.Lo,
		Hi: new(big.Int).Sub(end.Hi, big.NewInt(1)),
	}
}
