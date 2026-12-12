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
	if !ok || !t.limits.Contains(n) {
		e.Fail("literal %s does not fit %s", s, t.name)
	}

	return intValue(t, n)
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

	return literalNumber(expr, backing, negative).bounds.Lo
}
