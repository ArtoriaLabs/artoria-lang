package compiler

import (
	"encoding/binary"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

// Global array and record literals live in the image. The same layout code
// validates fields and element offsets for static data and local literals.
func (b *builder) staticAggregate(g *global, s spec) {
	d := g.decl
	t := b.literalType(d.Init)
	if d.Type != nil && (s.typ != t || s.mode != plain) {
		d.Fail("expected %s initializer, got %s", s, t.name)
	}

	data := make([]byte, t.layout.Size)
	b.staticElements(d.Init, t, data)
	g.binding.spec = valueSpec(t)
	g.binding.loc.Type = t.layout
	b.output.Globals = append(b.output.Globals, ir.Data{
		Name:     g.binding.loc.Symbol,
		Type:     t.layout,
		Bytes:    string(data),
		ReadOnly: g.binding.readonly,
	})
	g.init = true
}

func (b *builder) staticElements(e *syntax.Expr, t *typ, data []byte) {
	b.elements(e, t, func(expr *syntax.Expr, elem *typ, offset int) {
		dst := data[offset : offset+elem.layout.Size]
		if expr.Op == "literal" {
			if b.literalType(expr) != elem {
				expr.Fail("expected %s initializer", elem.name)
			}
			b.staticElements(expr, elem, dst)
			return
		}

		item := b.eval(expr, elem)
		if item.typ != elem || !item.loc.IsConst() || !elem.scalar() {
			expr.Fail("expected a constant value of type %s", elem.name)
		}

		var buf [8]byte
		binary.LittleEndian.PutUint64(buf[:], item.loc.Bits)
		copy(dst, buf[:])
	})
}
