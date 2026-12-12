package compiler

import (
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func literalNumber(e *syntax.Expr, t *typ, negative bool) value {
	s := e.Text
	if negative {
		s = "-" + s
	}

	if e.Op == "float" || t != nil && t.kind == floating {
		if t == nil || t.kind != floating {
			t = doubleType
		}

		f, err := strconv.ParseFloat(s, t.layout.Size*8)
		if err != nil {
			e.Fail("invalid %s literal %q", t.name, s)
		}

		bits := math.Float64bits(f)
		if t.layout.Size == 4 {
			bits = uint64(math.Float32bits(float32(f)))
		}

		return makeValue(t, ir.Imm(t.layout, bits))
	}

	if t == nil || t.kind != integer {
		t = intType
	}

	if len(s) > 160 {
		e.Fail("integer literal is too long")
	}

	if len(e.Text) > 1 && e.Text[0] == '0' && !strings.ContainsRune("xXoObB", rune(e.Text[1])) {
		e.Fail("use 0o for octal or remove leading zeroes")
	}

	n, ok := new(big.Int).SetString(s, 0)
	if !ok || !t.limits.contains(n) {
		e.Fail("literal %s does not fit %s", s, t.name)
	}

	return intValue(t, n)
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

func foldInt(op ir.Op, a, b *big.Int) *big.Int {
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

func wrapped(n *big.Int, t *typ) *big.Int {
	span := new(big.Int).Lsh(big.NewInt(1), uint(8*t.layout.Size))
	out := new(big.Int).Mod(n, span)
	if out.Cmp(t.limits.hi) > 0 {
		out.Sub(out, span)
	}

	return out
}

func comparison(op ir.Op, order int) bool {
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

func enumLiteral(expr *syntax.Expr, backing *typ) *big.Int {
	negative := false
	if expr.Op == "unary" && (expr.Text == "-" || expr.Text == "+") {
		negative = expr.Text == "-"
		expr = expr.Left
	}

	if expr.Op != "integer" {
		expr.Fail("expected an integer literal for an enum member")
	}

	return literalNumber(expr, backing, negative).bounds.lo
}
