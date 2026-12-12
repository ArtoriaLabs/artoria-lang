package compiler

import (
	"math/big"
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/compiler/numbers"
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) unary(e *syntax.Expr, want *typ) value {
	if e.Text == "-" && (e.Left.Op == "integer" || e.Left.Op == "float") {
		return literalNumber(e.Left, want, true)
	}

	x := b.eval(e.Left, want)
	if e.Text == "!" {
		return makeValue(boolType, b.op(ir.Eq, ir.Byte, b.truth(x), ir.Imm(ir.Byte, 0)))
	}

	if x.typ.kind != integer && x.typ.kind != floating {
		e.Fail("expected a number")
	}
	switch e.Text {
	case "+":
		return x
	case "-":
		if x.typ.kind == integer {
			return b.integerOp(ir.Sub, intValue(x.typ, big.NewInt(0)), x, false)
		}

		return makeValue(x.typ, b.op(ir.Neg, x.typ.layout, x.loc, ir.Value{}))
	case "~":
		if x.typ.kind != integer {
			e.Fail("expected an integer")
		}

		if x.loc.IsConst() {
			n := new(big.Int).Not(x.bounds.Lo)
			return intValue(x.typ, numbers.Wrap(n, x.typ.layout, x.typ.limits))
		}

		return makeValue(x.typ, b.op(ir.Not, x.typ.layout, x.loc, ir.Value{}))
	}
	panic("invalid unary operator")
}

func (b *builder) integerOp(op ir.Op, x, y value, wrap bool) value {
	t := x.typ
	bounds := t.limits
	switch op {
	case ir.Add, ir.Sub, ir.Mul:
		if !wrap {
			bounds = x.bounds.Compute(op, y.bounds)
			if !bounds.Fits(t.limits) {
				name := []string{"add", "sub", "mul"}[op-ir.Add]
				b.pos.Fail("%s overflow possible, use .try_%s() or .wrap_%s()", t.name, name, name)
			}
		}
	case ir.Div, ir.Mod:
		if !y.bounds.ExcludesZero() ||
			t.layout.Kind == ir.Signed && x.bounds.Contains(t.limits.Lo) &&
				y.bounds.Contains(big.NewInt(-1)) {
			name := "div"
			if op == ir.Mod {
				name = "mod"
			}
			b.pos.Fail("division may fail, use .try_%s()", name)
		}
	case ir.Shl, ir.Shr:
		if y.bounds.Lo.Sign() < 0 || y.bounds.Hi.Cmp(big.NewInt(int64(t.layout.Size*8))) >= 0 {
			b.pos.Fail("shift must be between 0 and %d", t.layout.Size*8-1)
		}
	}
	if op == ir.Div || op == ir.Mod || op == ir.Shr || op == ir.And {
		bounds = x.bounds.Reduce(op, y.bounds, t.limits)
	}

	if x.loc.IsConst() && y.loc.IsConst() {
		n := numbers.Fold(op, x.bounds.Lo, y.bounds.Lo)
		return intValue(t, numbers.Wrap(n, t.layout, t.limits))
	}

	v := makeValue(t, b.op(op, t.layout, x.loc, y.loc))
	v.bounds = bounds
	return v
}

func (b *builder) binaryOp(op ir.Op, x, y value) value {
	b.require(y, x.typ)
	t := x.typ
	if op >= ir.Eq {
		if t == stringType && (op == ir.Eq || op == ir.Ne) {
			equal := b.call("atl_text_equal", ir.Byte, b.address(x.loc), b.address(y.loc))
			if op == ir.Ne {
				equal = b.op(ir.Eq, ir.Byte, equal, ir.Imm(ir.Byte, 0))
			}

			return makeValue(boolType, equal)
		}

		if t == stringType || t == decimalType {
			name := "atl_text_cmp"
			if t == decimalType {
				name = "atl_decimal_cmp"
			}

			cmp := b.call(name, ir.I32, b.address(x.loc), b.address(y.loc))
			return makeValue(boolType, b.op(op, ir.Byte, cmp, ir.Imm(ir.I32, 0)))
		}

		if !t.scalar() || t == boolType && op > ir.Ne {
			b.pos.Fail("unsupported comparison of %s", t.name)
		}

		if x.loc.IsConst() && y.loc.IsConst() && t.kind == integer {
			return booleanValue(numbers.Comparison(op, x.bounds.Lo.Cmp(y.bounds.Lo)))
		}

		return makeValue(boolType, b.op(op, ir.Byte, x.loc, y.loc))
	}

	if t.kind == integer {
		return b.integerOp(op, x, y, false)
	}

	if t.kind == floating && op >= ir.Add && op <= ir.Div {
		return makeValue(t, b.op(op, t.layout, x.loc, y.loc))
	}
	b.pos.Fail("unsupported arithmetic for %s", t.name)
	return noValue()
}

func (b *builder) numberMethod(name string, x value, args []*syntax.Expr) value {
	prefix, operation, _ := strings.Cut(name, "_")
	op := arithmetic[operation]
	if op == ir.Nop || prefix != "try" && prefix != "wrap" || len(args) != 1 {
		b.pos.Fail("unknown numeric operation %s.%s", x.typ.name, name)
	}
	x = b.freeze(x)
	y := b.eval(args[0], x.typ)
	b.require(y, x.typ)
	if x.typ == decimalType {
		if prefix != "try" || op == ir.Mod {
			b.pos.Fail("unsupported Decimal operation")
		}

		return b.runtimeResult(
			valueSpec(x.typ),
			"atl_decimal_"+operation,
			b.address(x.loc),
			b.address(y.loc),
		)
	}

	if x.typ.kind != integer {
		b.pos.Fail("checked arithmetic requires integers or Decimal")
	}

	if prefix == "wrap" {
		if op == ir.Div || op == ir.Mod {
			b.pos.Fail("division cannot wrap")
		}

		return b.integerOp(op, x, y, true)
	}

	v := b.newResult(valueSpec(x.typ))
	dst := v.typ.payload(v.loc)
	fail, end := b.label(), b.label()
	if op == ir.Div || op == ir.Mod {
		nonzero := b.label()
		b.branch(ir.If, y.loc, nonzero)
		b.setError(v, "division by zero", errDivision)
		b.jump(end)
		b.mark(nonzero)
		if x.typ.layout.Kind == ir.Signed {
			safe := b.label()
			b.branch(
				ir.Unless,
				b.op(ir.Eq, ir.Byte, x.loc, intValue(x.typ, x.typ.limits.Lo).loc),
				safe,
			)
			b.branch(ir.If, b.op(ir.Eq, ir.Byte, y.loc, intValue(y.typ, big.NewInt(-1)).loc), fail)
			b.mark(safe)
		}
		b.emit(ir.Inst{
			Op:  op,
			Dst: dst,
			X:   x.loc,
			Y:   y.loc,
		})
	} else {
		b.emit(ir.Inst{
			Op:     op,
			Dst:    dst,
			X:      x.loc,
			Y:      y.loc,
			Target: fail,
		})
	}
	b.zero(v.typ.flag(v.loc))
	b.jump(end)
	b.mark(fail)
	b.setError(v, "integer overflow", errOverflow)
	b.mark(end)
	return v
}

func (b *builder) convert(t *typ, name string, args []*syntax.Expr) value {
	if len(args) != 1 {
		b.pos.Fail("%s conversion expects one argument", t.name)
	}

	var want *typ
	if name == "" &&
		(args[0].Op == "integer" || args[0].Op == "unary" && args[0].Left.Op == "integer") {
		want = t
	}

	x := b.eval(args[0], want)
	if x.typ.kind == enumeration && t.kind == integer {
		x.typ = x.typ.elem.typ
	}

	if t == decimalType {
		b.require(x, stringType)
		return b.runtimeResult(valueSpec(t), "atl_decimal_parse", b.address(x.loc))
	}

	if t.kind == floating && (x.typ.kind == integer || x.typ.kind == floating) && name == "" {
		return makeValue(t, b.cast(x.loc, t.layout))
	}

	if name == "try_from" && t.kind == integer && x.typ.kind == floating {
		return b.checkedTruncate(x, t)
	}

	if t.kind != integer || x.typ.kind != integer {
		b.pos.Fail("cannot convert %s to %s", x.typ.name, t.name)
	}

	if name == "try_from" {
		v := b.newResult(valueSpec(t))
		fail, end := b.label(), b.label()
		limits := t.limits
		if x.bounds.Lo.Cmp(limits.Lo) < 0 {
			b.branch(ir.If, b.op(ir.Lt, ir.Byte, x.loc, intValue(x.typ, limits.Lo).loc), fail)
		}

		if x.bounds.Hi.Cmp(limits.Hi) > 0 {
			b.branch(ir.If, b.op(ir.Gt, ir.Byte, x.loc, intValue(x.typ, limits.Hi).loc), fail)
		}
		b.copy(v.typ.payload(v.loc), b.cast(x.loc, t.layout))
		b.zero(v.typ.flag(v.loc))
		b.jump(end)
		b.mark(fail)
		b.setError(v, "integer conversion out of range", errOverflow)
		b.mark(end)
		return v
	}

	if name != "wrap" && !x.bounds.Fits(t.limits) {
		b.pos.Fail("conversion may lose data, use %s.try_from() or %s.wrap()", t.name, t.name)
	}

	if x.loc.IsConst() {
		return intValue(t, numbers.Wrap(x.bounds.Lo, t.layout, t.limits))
	}

	v := makeValue(t, b.cast(x.loc, t.layout))
	if name != "wrap" {
		v.bounds = x.bounds
	}

	return v
}

func (b *builder) floatWord(t *typ) *typ {
	if t.layout.Size == 4 {
		return b.primitives["uint32"]
	}

	return b.primitives["uint64"]
}
