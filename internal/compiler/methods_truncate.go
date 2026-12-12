package compiler

import (
	"math"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
)

// Check the source against exact powers of two. float64(MaxInt64) rounds
// to 2^63, so testing against a converted integer maximum would be unsound.
func (b *builder) checkedTruncate(x value, t *typ) value {
	out := b.newResult(valueSpec(t))
	dst := out.typ.payload(out.loc)
	invalid, overflow, success, end := b.label(), b.label(), b.label(), b.label()
	n := b.cast(x.loc, doubleType.layout)
	b.branch(ir.If, b.op(ir.Ne, ir.Byte, n, n), invalid)

	bits := 8 * t.layout.Size
	if t.layout.Kind == ir.Signed {
		bits--
	}

	limit := math.Ldexp(1, bits)
	lower := -1.0
	op := ir.Le
	if t.layout.Kind == ir.Signed {
		if bits == 63 {
			// There are no representable fractions between min - 1 and min.
			lower = -limit
			op = ir.Lt
		} else {
			lower = -limit - 1
		}
	}

	minimum := ir.Imm(n.Type, math.Float64bits(lower))
	maximum := ir.Imm(n.Type, math.Float64bits(limit))
	b.branch(ir.If, b.op(op, ir.Byte, n, minimum), overflow)
	b.branch(ir.If, b.op(ir.Ge, ir.Byte, n, maximum), overflow)
	if bits == 64 {
		low := b.label()
		half := ir.Imm(n.Type, math.Float64bits(1<<63))
		b.branch(ir.If, b.op(ir.Lt, ir.Byte, n, half), low)
		diff := b.op(ir.Sub, n.Type, n, half)
		word := b.cast(diff, ir.Word)
		b.copy(dst, b.op(ir.Xor, ir.Word, word, ir.Imm(ir.Word, 1<<63)))
		b.jump(success)
		b.mark(low)
	}
	b.copy(dst, b.cast(n, t.layout))
	b.mark(success)
	b.zero(out.typ.flag(out.loc))
	b.jump(end)
	b.mark(invalid)
	b.setError(out, "cannot convert NaN to integer", errInvalid)
	b.jump(end)
	b.mark(overflow)
	b.setError(out, "integer conversion out of range", errOverflow)
	b.mark(end)
	return out
}
