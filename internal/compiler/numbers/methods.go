package numbers

import (
	"math/big"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
)

func (r Interval) Contains(n *big.Int) bool {
	return !(r.Nonzero && n.Sign() == 0) && n.Cmp(r.Lo) >= 0 && n.Cmp(r.Hi) <= 0
}

func (r Interval) ExcludesZero() bool {
	return r.Nonzero || r.Lo.Sign() > 0 || r.Hi.Sign() < 0
}

func (r Interval) Fits(t Interval) bool {
	return r.Lo.Cmp(t.Lo) >= 0 && r.Hi.Cmp(t.Hi) <= 0
}

func (r Interval) Union(other Interval) Interval {
	return Interval{
		Lo:      smaller(r.Lo, other.Lo),
		Hi:      larger(r.Hi, other.Hi),
		Nonzero: r.ExcludesZero() && other.ExcludesZero(),
	}
}

func (r Interval) Compute(op ir.Op, y Interval) Interval {
	switch op {
	case ir.Add:
		return Interval{
			Lo: new(big.Int).Add(r.Lo, y.Lo),
			Hi: new(big.Int).Add(r.Hi, y.Hi),
		}
	case ir.Sub:
		return Interval{
			Lo: new(big.Int).Sub(r.Lo, y.Hi),
			Hi: new(big.Int).Sub(r.Hi, y.Lo),
		}
	case ir.Mul:
		a := new(big.Int).Mul(r.Lo, y.Lo)
		b := new(big.Int).Mul(r.Lo, y.Hi)
		c := new(big.Int).Mul(r.Hi, y.Lo)
		d := new(big.Int).Mul(r.Hi, y.Hi)
		return Interval{
			Lo: smaller(smaller(a, b), smaller(c, d)),
			Hi: larger(larger(a, b), larger(c, d)),
		}
	}
	panic("unsupported range operation")
}

// Reduce bounds a non-overflowing operation after its divisor or shift
// count has been checked. Work stays constant in the width of the input.
func (r Interval) Reduce(op ir.Op, y, limits Interval) Interval {
	switch op {
	case ir.Div:
		if r.Lo.Sign() >= 0 && y.Lo.Sign() >= 0 {
			return Interval{
				Lo: new(big.Int).Quo(r.Lo, y.Hi),
				Hi: new(big.Int).Quo(r.Hi, larger(big.NewInt(1), y.Lo)),
			}
		}
	case ir.Mod:
		if y.Lo.Sign() >= 0 {
			max := new(big.Int).Sub(y.Hi, big.NewInt(1))
			return Interval{
				Lo: larger(new(big.Int).Neg(max), smaller(r.Lo, new(big.Int))),
				Hi: smaller(max, larger(r.Hi, new(big.Int))),
			}
		}
	case ir.Shr:
		lo := uint(y.Lo.Uint64())
		hi := uint(y.Hi.Uint64())
		if r.Lo.Sign() >= 0 {
			lo = uint(y.Hi.Uint64())
		}

		if r.Hi.Sign() >= 0 {
			hi = uint(y.Lo.Uint64())
		}

		return Interval{
			Lo: new(big.Int).Rsh(r.Lo, lo),
			Hi: new(big.Int).Rsh(r.Hi, hi),
		}
	case ir.And:
		if r.Lo.Sign() >= 0 || y.Lo.Sign() >= 0 {
			max := limits.Hi
			if r.Lo.Sign() >= 0 {
				max = r.Hi
			}

			if y.Lo.Sign() >= 0 {
				max = smaller(max, y.Hi)
			}

			return Interval{
				Lo: new(big.Int),
				Hi: max,
			}
		}
	}

	return limits
}

func (r Interval) Constrain(op string, y Interval) Interval {
	if y.Lo.Cmp(y.Hi) == 0 {
		return r.Refine(op, y.Lo)
	}

	switch op {
	case "<", "<=":
		return r.Refine(op, y.Hi)
	case ">", ">=":
		return r.Refine(op, y.Lo)
	case "==":
		return r.Refine(">=", y.Lo).Refine("<=", y.Hi)
	}

	return r
}

func (r Interval) Refine(op string, n *big.Int) Interval {
	old := r
	switch op {
	case "<":
		r.Hi = smaller(r.Hi, new(big.Int).Sub(n, big.NewInt(1)))
	case "<=":
		r.Hi = smaller(r.Hi, n)
	case ">":
		r.Lo = larger(r.Lo, new(big.Int).Add(n, big.NewInt(1)))
	case ">=":
		r.Lo = larger(r.Lo, n)
	case "==":
		if r.Contains(n) {
			r.Lo = n
			r.Hi = n
		}
	case "!=":
		if n.Cmp(r.Lo) == 0 {
			r.Lo = new(big.Int).Add(n, big.NewInt(1))
		}

		if n.Cmp(r.Hi) == 0 {
			r.Hi = new(big.Int).Sub(n, big.NewInt(1))
		}

		if n.Sign() == 0 {
			r.Nonzero = true
		}
	}
	if r.Lo.Cmp(r.Hi) > 0 || r.Nonzero && r.Lo.Sign() == 0 && r.Hi.Sign() == 0 {
		return old
	}

	return r
}
